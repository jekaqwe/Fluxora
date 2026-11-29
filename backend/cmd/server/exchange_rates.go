package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math/big"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

var cbrDailyRatesURL = "https://www.cbr.ru/scripts/XML_daily.asp"

type cbrDailyRates struct {
	XMLName xml.Name       `xml:"ValCurs"`
	Date    string         `xml:"Date,attr"`
	Valutes []cbrDailyRate `xml:"Valute"`
}

type cbrDailyRate struct {
	CharCode string `xml:"CharCode"`
	Nominal  string `xml:"Nominal"`
	Value    string `xml:"Value"`
}

type exchangeRateResponse struct {
	Currency string `json:"currency"`
	Rate     string `json:"rate"`
	RateDate string `json:"rateDate"`
	Source   string `json:"source"`
}

func normalizeDecimal(value string) string {
	return strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
}

func supportedExchangeCurrency(currency string) bool {
	switch currency {
	case "USD", "EUR", "JPY", "CNY":
		return true
	default:
		return false
	}
}

func getCBRExchangeRate(ctx context.Context, currency string) (exchangeRateResponse, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !supportedExchangeCurrency(currency) {
		return exchangeRateResponse{}, fmt.Errorf("неподдерживаемая валюта")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, cbrDailyRatesURL, nil)
	if err != nil {
		return exchangeRateResponse{}, err
	}
	request.Header.Set("Accept", "application/xml, text/xml")
	client := &http.Client{Timeout: 8 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return exchangeRateResponse{}, fmt.Errorf("не удалось получить курс Банка России: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return exchangeRateResponse{}, fmt.Errorf("Банк России вернул HTTP %d", response.StatusCode)
	}

	var document cbrDailyRates
	if err := xml.NewDecoder(response.Body).Decode(&document); err != nil {
		return exchangeRateResponse{}, fmt.Errorf("не удалось прочитать курс Банка России: %w", err)
	}
	rateDate, err := time.Parse("02.01.2006", document.Date)
	if err != nil {
		return exchangeRateResponse{}, fmt.Errorf("Банк России вернул некорректную дату курса")
	}

	for _, item := range document.Valutes {
		if item.CharCode != currency {
			continue
		}
		value, ok := new(big.Rat).SetString(normalizeDecimal(item.Value))
		if !ok {
			return exchangeRateResponse{}, fmt.Errorf("некорректное значение курса")
		}
		nominal, ok := new(big.Rat).SetString(normalizeDecimal(item.Nominal))
		if !ok || nominal.Sign() <= 0 {
			return exchangeRateResponse{}, fmt.Errorf("некорректный номинал валюты")
		}
		value.Quo(value, nominal)
		return exchangeRateResponse{
			Currency: currency,
			Rate:     value.FloatString(10),
			RateDate: rateDate.Format("2006-01-02"),
			Source:   "Банк России",
		}, nil
	}
	return exchangeRateResponse{}, fmt.Errorf("курс %s отсутствует в публикации Банка России", currency)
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

func calculateExchangeDestination(sourceAmount, bankFee, rate, sourceCurrency, destinationCurrency string) (string, error) {
	amount, ok := new(big.Rat).SetString(normalizeDecimal(sourceAmount))
	if !ok || amount.Sign() <= 0 {
		return "", fmt.Errorf("некорректная сумма обмена")
	}
	fee, ok := new(big.Rat).SetString(normalizeDecimal(bankFee))
	if !ok || fee.Sign() < 0 {
		return "", fmt.Errorf("некорректная комиссия")
	}
	exchangeRate, ok := new(big.Rat).SetString(normalizeDecimal(rate))
	if !ok || exchangeRate.Sign() <= 0 {
		return "", fmt.Errorf("некорректный курс")
	}

	var destination *big.Rat
	places := 2
	if destinationCurrency == "JPY" { places = 0 }
	if sourceCurrency == "RUB" {
		netRUB := new(big.Rat).Sub(amount, fee)
		if netRUB.Sign() <= 0 {
			return "", fmt.Errorf("комиссия должна быть меньше суммы обмена")
		}
		destination = new(big.Rat).Quo(netRUB, exchangeRate)
	} else {
		grossRUB := new(big.Rat).Mul(amount, exchangeRate)
		destination = new(big.Rat).Sub(grossRUB, fee)
		if destination.Sign() <= 0 {
			return "", fmt.Errorf("после вычета комиссии сумма зачисления должна быть положительной")
		}
	}
	return roundRatToDecimal(destination, places), nil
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
	currency := r.URL.Query().Get("currency")
	rate, err := getCBRExchangeRate(r.Context(), currency)
	if err != nil {
		http.Error(w, `{"error":"Не удалось получить актуальный курс валюты"}`, http.StatusBadGateway)
		return
	}
	_ = json.NewEncoder(w).Encode(rate)
}
