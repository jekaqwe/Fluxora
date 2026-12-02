package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var cbrDailyRatesURL = "https://www.cbr-xml-daily.ru/daily_json.js"

var cbrRatesCacheMu sync.Mutex
var cbrRatesCache = struct {
	url string
	fetchedAt time.Time
	rates map[string]string
	date string
}{}

type cbrDailyJSON struct {
	Date   string                    `json:"Date"`
	Valute map[string]cbrJSONRate    `json:"Valute"`
}

type cbrJSONRate struct {
	Nominal json.Number `json:"Nominal"`
	Value   json.Number `json:"Value"`
}

type exchangeRateResponse struct {
	Currency              string `json:"currency,omitempty"`
	Rate                  string `json:"rate"`
	RateDate              string `json:"rateDate"`
	Source                string `json:"source"`
	SourceCurrency        string `json:"sourceCurrency,omitempty"`
	DestinationCurrency   string `json:"destinationCurrency,omitempty"`
	SourceRateRUB         string `json:"sourceRateRUB"`
	DestinationRateRUB    string `json:"destinationRateRUB"`
}

func normalizeDecimal(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
}

func supportedExchangeCurrency(currency string) bool {
	switch currency {
	case "USD", "EUR", "CNY":
		return true
	default:
		return false
	}
}

func supportedExchangeUnit(currency string) bool {
	return currency == "RUB" || supportedExchangeCurrency(currency)
}

func getCBRExchangeRates(ctx context.Context, currencies ...string) (map[string]string, string, error) {
	wanted := make(map[string]bool, len(currencies))
	for _, currency := range currencies {
		currency = strings.ToUpper(strings.TrimSpace(currency))
		if !supportedExchangeCurrency(currency) {
			return nil, "", fmt.Errorf("неподдерживаемая валюта %s", currency)
		}
		wanted[currency] = true
	}

	// Daily official rates change once per business day. Cache the complete
	// published snapshot for one hour and reuse it for all currency pairs.
	cbrRatesCacheMu.Lock()
	defer cbrRatesCacheMu.Unlock()
	if cbrRatesCache.url == cbrDailyRatesURL &&
		time.Since(cbrRatesCache.fetchedAt) < time.Hour &&
		len(cbrRatesCache.rates) > 0 {
		return selectCBRRates(cbrRatesCache.rates, cbrRatesCache.date, wanted)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, cbrDailyRatesURL, nil)
	if err != nil {
		return nil, "", err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Fluxora/1.0")
	client := &http.Client{Timeout: 12 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("не удалось получить курсы валютного сервиса: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("сервис курсов валют вернул HTTP %d", response.StatusCode)
	}

	decoder := json.NewDecoder(response.Body)
	decoder.UseNumber()
	var document cbrDailyJSON
	if err := decoder.Decode(&document); err != nil {
		return nil, "", fmt.Errorf("не удалось прочитать JSON курсов валют: %w", err)
	}
	publishedAt, err := time.Parse(time.RFC3339, document.Date)
	if err != nil {
		return nil, "", fmt.Errorf("сервис курсов вернул некорректную дату публикации")
	}

	allRates := make(map[string]string, len(document.Valute))
	for code, item := range document.Valute {
		value, ok := new(big.Rat).SetString(normalizeDecimal(item.Value.String()))
		if !ok {
			continue
		}
		nominal, ok := new(big.Rat).SetString(normalizeDecimal(item.Nominal.String()))
		if !ok || nominal.Sign() <= 0 {
			continue
		}
		value.Quo(value, nominal)
		allRates[code] = value.FloatString(10)
	}
	if len(allRates) == 0 {
		return nil, "", fmt.Errorf("сервис курсов вернул пустой набор валют")
	}
	rateDate := publishedAt.Format("2006-01-02")
	cbrRatesCache.url = cbrDailyRatesURL
	cbrRatesCache.fetchedAt = time.Now()
	cbrRatesCache.rates = allRates
	cbrRatesCache.date = rateDate
	return selectCBRRates(allRates, rateDate, wanted)
}

func selectCBRRates(allRates map[string]string, rateDate string, wanted map[string]bool) (map[string]string, string, error) {
	rates := make(map[string]string, len(wanted))
	for currency := range wanted {
		rate, ok := allRates[currency]
		if !ok {
			return nil, "", fmt.Errorf("курс %s отсутствует в опубликованном наборе", currency)
		}
		rates[currency] = rate
	}
	return rates, rateDate, nil
}

func getCBRExchangeRate(ctx context.Context, currency string) (exchangeRateResponse, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !supportedExchangeCurrency(currency) {
		return exchangeRateResponse{}, fmt.Errorf("неподдерживаемая валюта")
	}
	rates, rateDate, err := getCBRExchangeRates(ctx, currency)
	if err != nil {
		return exchangeRateResponse{}, err
	}
	return exchangeRateResponse{
		Currency: currency, Rate: rates[currency], RateDate: rateDate, Source: "Официальные курсы Банка России · cbr-xml-daily.ru",
		SourceCurrency: currency, DestinationCurrency: "RUB",
		SourceRateRUB: rates[currency], DestinationRateRUB: "1.0000000000",
	}, nil
}

func getCBRExchangeSnapshot(ctx context.Context, sourceCurrency, destinationCurrency string) (exchangeRateResponse, error) {
	sourceCurrency = strings.ToUpper(strings.TrimSpace(sourceCurrency))
	destinationCurrency = strings.ToUpper(strings.TrimSpace(destinationCurrency))
	if !supportedExchangeUnit(sourceCurrency) || !supportedExchangeUnit(destinationCurrency) || sourceCurrency == destinationCurrency {
		return exchangeRateResponse{}, fmt.Errorf("неподдерживаемая пара валют")
	}

	requested := make([]string, 0, 2)
	if sourceCurrency != "RUB" {
		requested = append(requested, sourceCurrency)
	}
	if destinationCurrency != "RUB" {
		requested = append(requested, destinationCurrency)
	}
	rates := map[string]string{"RUB": "1.0000000000"}
	rateDate := time.Now().Format("2006-01-02")
	if len(requested) > 0 {
		fetched, fetchedDate, err := getCBRExchangeRates(ctx, requested...)
		if err != nil {
			return exchangeRateResponse{}, err
		}
		for currency, rate := range fetched {
			rates[currency] = rate
		}
		rateDate = fetchedDate
	}
	sourceRate := rates[sourceCurrency]
	destinationRate := rates[destinationCurrency]
	sourceRateRat, ok := new(big.Rat).SetString(sourceRate)
	if !ok || sourceRateRat.Sign() <= 0 {
		return exchangeRateResponse{}, fmt.Errorf("некорректный курс исходной валюты")
	}
	destinationRateRat, ok := new(big.Rat).SetString(destinationRate)
	if !ok || destinationRateRat.Sign() <= 0 {
		return exchangeRateResponse{}, fmt.Errorf("некорректный курс валюты получения")
	}
	crossRate := new(big.Rat).Quo(sourceRateRat, destinationRateRat)
	return exchangeRateResponse{
		Rate: crossRate.FloatString(10), RateDate: rateDate, Source: "Банк России",
		SourceCurrency: sourceCurrency, DestinationCurrency: destinationCurrency,
		SourceRateRUB: sourceRate, DestinationRateRUB: destinationRate,
	}, nil
}

func roundRatToDecimal(value *big.Rat, places int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt(scale))
	numerator := new(big.Int).Set(scaled.Num())
	denominator := new(big.Int).Set(scaled.Denom())
	quotient, remainder := new(big.Int).QuoRem(numerator, denominator, new(big.Int))
	if new(big.Int).Abs(remainder).Mul(new(big.Int).Abs(remainder), big.NewInt(2)).Cmp(denominator) >= 0 {
		if numerator.Sign() >= 0 {
			quotient.Add(quotient, big.NewInt(1))
		} else {
			quotient.Sub(quotient, big.NewInt(1))
		}
	}
	negative := quotient.Sign() < 0
	absolute := new(big.Int).Abs(quotient)
	digits := absolute.String()
	for len(digits) <= places {
		digits = "0" + digits
	}
	if places > 0 {
		digits = digits[:len(digits)-places] + "." + digits[len(digits)-places:]
	}
	if negative {
		return "-" + digits
	}
	return digits
}

func calculateEffectiveExchangeRate(sourceRateRUB, destinationRateRUB string) (string, error) {
	sourceRate, ok := new(big.Rat).SetString(normalizeDecimal(sourceRateRUB))
	if !ok || sourceRate.Sign() <= 0 {
		return "", fmt.Errorf("некорректный курс исходной валюты")
	}
	destinationRate, ok := new(big.Rat).SetString(normalizeDecimal(destinationRateRUB))
	if !ok || destinationRate.Sign() <= 0 {
		return "", fmt.Errorf("некорректный курс валюты получения")
	}
	return new(big.Rat).Quo(sourceRate, destinationRate).FloatString(10), nil
}

func calculateExchangeDestinationWithRates(sourceAmount, bankFee, sourceRateRUB, destinationRateRUB, sourceCurrency, destinationCurrency string) (string, error) {
	amount, ok := new(big.Rat).SetString(normalizeDecimal(sourceAmount))
	if !ok || amount.Sign() <= 0 {
		return "", fmt.Errorf("некорректная сумма обмена")
	}
	fee, ok := new(big.Rat).SetString(normalizeDecimal(bankFee))
	if !ok || fee.Sign() < 0 {
		return "", fmt.Errorf("некорректная комиссия")
	}
	sourceRate, ok := new(big.Rat).SetString(normalizeDecimal(sourceRateRUB))
	if !ok || sourceRate.Sign() <= 0 {
		return "", fmt.Errorf("некорректный курс исходной валюты")
	}
	destinationRate, ok := new(big.Rat).SetString(normalizeDecimal(destinationRateRUB))
	if !ok || destinationRate.Sign() <= 0 {
		return "", fmt.Errorf("некорректный курс валюты получения")
	}
	grossRUB := new(big.Rat).Mul(amount, sourceRate)
	netRUB := new(big.Rat).Sub(grossRUB, fee)
	if netRUB.Sign() <= 0 {
		return "", fmt.Errorf("после вычета комиссии сумма обмена должна быть положительной")
	}
	destination := new(big.Rat).Quo(netRUB, destinationRate)
	places := 2
	if destinationCurrency == "JPY" {
		places = 0
	}
	return roundRatToDecimal(destination, places), nil
}

func calculateExchangeDestination(sourceAmount, bankFee, rate, sourceCurrency, destinationCurrency string) (string, error) {
	sourceRateRUB, destinationRateRUB := "1", "1"
	switch {
	case sourceCurrency == "RUB":
		destinationRateRUB = rate
	case destinationCurrency == "RUB":
		sourceRateRUB = rate
	default:
		return "", fmt.Errorf("для обмена двух иностранных валют нужны оба курса Банка России")
	}
	return calculateExchangeDestinationWithRates(sourceAmount, bankFee, sourceRateRUB, destinationRateRUB, sourceCurrency, destinationCurrency)
}

func exchangeRateHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
		return
	}
	if _, err := authenticatedUserID(r, database); err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized)
		return
	}
	sourceCurrency := r.URL.Query().Get("sourceCurrency")
	destinationCurrency := r.URL.Query().Get("destinationCurrency")
	if sourceCurrency != "" || destinationCurrency != "" {
		rate, err := getCBRExchangeSnapshot(r.Context(), sourceCurrency, destinationCurrency)
		if err != nil {
			http.Error(w, `{"error":"Не удалось получить актуальный курс валютной пары"}`, http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(rate)
		return
	}
	currency := r.URL.Query().Get("currency")
	rate, err := getCBRExchangeRate(r.Context(), currency)
	if err != nil {
		http.Error(w, `{"error":"Не удалось получить актуальный курс валюты"}`, http.StatusBadGateway)
		return
	}
	_ = json.NewEncoder(w).Encode(rate)
}
