package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var csvExchangeRatePattern = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,17})(?:\.[0-9]{1,10})?$`)

const (
	csvTinkoffTypeMapping      = "__tinkoff_type_from_amount__"
	csvAmountTypeMapping       = "__csv_type_from_signed_amount__"
	csvDefaultCategoryValue    = "__csv_default_category__"
	csvTinkoffAccountAuto      = "__tinkoff_account_auto__"
	csvTinkoffAccountPrefix    = "__tinkoff_account_id__:"
	csvTinkoffProductPrefix    = "__tinkoff_product_id__:"
	csvProductPrefix           = "__fluxora_product_id__:"
	csvTransferProductPrefix   = "__fluxora_transfer_product_id__:"
	csvTinkoffBankValue        = "__tinkoff_bank__"
	csvTinkoffStructureValue   = "__tinkoff_structure__"
	csvTinkoffExternalKeyValue = "__tinkoff_external_key__"
	csvDefaultProductNameValue = "__default_product_name__"
	csvDefaultDebitTypeValue   = "__default_debit_type__"
	csvAutoBankPrefix          = "__csv_auto_bank__:"
	csvDefaultAccountNameValue = "__csv_default_account_name__"
	csvDefaultCurrencyValue    = "__csv_default_currency__"
	csvDefaultStructureValue   = "__csv_default_structure__"
	csvDefaultExternalKeyValue = "__csv_default_external_key__"
)

type importCSVRow struct {
	Date                          string   `json:"date"`
	Title                         string   `json:"title"`
	Type                          string   `json:"type"`
	Amount                        string   `json:"amount"`
	BankFee                       string   `json:"bankFee"`
	SourceAmount                  string   `json:"sourceAmount"`
	DestinationAmount             string   `json:"destinationAmount"`
	ExchangeRate                  string   `json:"exchangeRate"`
	ExchangeSourceRateRUB         string   `json:"exchangeSourceRateRUB"`
	ExchangeDestinationRateRUB    string   `json:"exchangeDestinationRateRUB"`
	SourceCurrency                string   `json:"sourceCurrency"`
	DestinationCurrency           string   `json:"destinationCurrency"`
	ExchangeRateDate              string   `json:"exchangeRateDate"`
	Category                      string   `json:"category"`
	AccountID                     int64    `json:"accountId"`
	TransferAccountID             int64    `json:"transferAccountId"`
	ProductID                     int64    `json:"productId"`
	TransferProductID             int64    `json:"transferProductId"`
	BankName                      string   `json:"bankName"`
	ExternalAccountKey            string   `json:"externalAccountKey"`
	AccountName                   string   `json:"accountName"`
	AccountStructure              string   `json:"accountStructure"`
	Currency                      string   `json:"currency"`
	InitialBalance                string   `json:"initialBalance"`
	ProductName                   string   `json:"productName"`
	ProductType                   string   `json:"productType"`
	ProductInitialBalance         string   `json:"productInitialBalance"`
	CreditLimit                   string   `json:"creditLimit"`
	CreditDebt                    string   `json:"creditDebt"`
	CashInitialBalance            string   `json:"cashInitialBalance"`
	TransferBankName              string   `json:"transferBankName"`
	TransferExternalAccountKey    string   `json:"transferExternalAccountKey"`
	TransferAccountName           string   `json:"transferAccountName"`
	TransferAccountStructure      string   `json:"transferAccountStructure"`
	TransferCurrency              string   `json:"transferCurrency"`
	TransferInitialBalance        string   `json:"transferInitialBalance"`
	TransferProductName           string   `json:"transferProductName"`
	TransferProductType           string   `json:"transferProductType"`
	TransferProductInitialBalance string   `json:"transferProductInitialBalance"`
	TransferCreditLimit           string   `json:"transferCreditLimit"`
	TransferCreditDebt            string   `json:"transferCreditDebt"`
	Comment                       string   `json:"comment"`
	Errors                        []string `json:"errors"`
}

func removeDuplicateCSVRows(rows []importCSVRow) ([]importCSVRow, int) {
	seen := make(map[string]struct{}, len(rows))
	result := make([]importCSVRow, 0, len(rows))
	skipped := 0
	for _, row := range rows {
		fingerprint := csvRowFingerprint(row)
		if _, exists := seen[fingerprint]; exists {
			skipped++
			continue
		}
		seen[fingerprint] = struct{}{}
		result = append(result, row)
	}
	return result, skipped
}

func csvRowFingerprint(row importCSVRow) string {
	row.Errors = nil
	for _, field := range []*string{
		&row.Title, &row.Category, &row.BankName, &row.AccountName, &row.AccountStructure,
		&row.ProductName, &row.ProductType, &row.TransferBankName, &row.TransferAccountName,
		&row.TransferAccountStructure, &row.TransferProductName, &row.TransferProductType,
		&row.Comment,
	} {
		*field = strings.ToLower(strings.TrimSpace(*field))
	}
	for _, field := range []*string{
		&row.Amount, &row.BankFee, &row.SourceAmount, &row.DestinationAmount, &row.ExchangeRate,
		&row.ExchangeSourceRateRUB, &row.ExchangeDestinationRateRUB, &row.InitialBalance,
		&row.ProductInitialBalance, &row.CreditLimit, &row.CreditDebt, &row.CashInitialBalance,
		&row.TransferInitialBalance, &row.TransferProductInitialBalance, &row.TransferCreditLimit,
		&row.TransferCreditDebt,
	} {
		if *field != "" {
			*field = normalizeCSVAmount(*field)
		}
	}
	if parsed, err := parseImportDate(row.Date); err == nil {
		row.Date = parsed.Format("2006-01-02")
	}
	row.Currency = strings.ToUpper(strings.TrimSpace(row.Currency))
	row.TransferCurrency = strings.ToUpper(strings.TrimSpace(row.TransferCurrency))
	row.SourceCurrency = strings.ToUpper(strings.TrimSpace(row.SourceCurrency))
	row.DestinationCurrency = strings.ToUpper(strings.TrimSpace(row.DestinationCurrency))
	encoded, _ := json.Marshal(row)
	return string(encoded)
}

func csvHeaderKey(value string) string {
	value = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "ё", "е")
	replacer := strings.NewReplacer(" ", "", "_", "", "-", "", ".", "")
	return replacer.Replace(value)
}

func isTinkoffCSV(headers []string) bool {
	found := make(map[string]bool, len(headers))
	for _, header := range headers {
		found[csvHeaderKey(header)] = true
	}
	return found["датаоперации"] &&
		found["суммаоперации"] &&
		found["валютаоперации"] &&
		found["суммаввалютесчета"] &&
		found["категорияпоумолчанию"] &&
		found["статус"] &&
		found["описание"]
}

func detectCSVBank(headers []string, filename string) string {
	identity := csvHeaderKey(filename)
	for _, header := range headers {
		identity += " " + csvHeaderKey(header)
	}
	banks := []struct {
		name    string
		markers []string
	}{
		{"СберБанк", []string{"сбербанк", "сбер", "sberbank"}},
		{"Почта Банк", []string{"почтабанк", "почта", "postbank"}},
		{"Т-Банк", []string{"тбанк", "тинькофф", "tbank", "tinkoff"}},
		{"ВТБ", []string{"втб", "vtb"}},
		{"Альфа-Банк", []string{"альфабанк", "альфа", "alfabank", "alfa"}},
		{"ПСБ", []string{"псб", "промсвязьбанк", "промсвязь", "psb", "promsvyazbank", "promsvyaz"}},
		{"Газпромбанк", []string{"газпромбанк", "газпром", "gazprombank", "gazprom"}},
		{"Россельхозбанк", []string{"россельхозбанк", "россельхоз", "rshb"}},
		{"Совкомбанк", []string{"совкомбанк", "совком", "sovcombank"}},
		{"ОТП Банк", []string{"отпбанк", "отп", "otpbank"}},
		{"Уралсиб", []string{"уралсиб", "uralsib"}},
		{"Райффайзенбанк", []string{"райффайзенбанк", "райффайзен", "raiffeisen"}},
		{"Ренессанс Банк", []string{"ренессансбанк", "ренессанс", "renaissance"}},
		{"OZON Банк", []string{"ozonбанк", "ozon", "озонбанк", "озон"}},
		{"Яндекс Банк", []string{"яндексбанк", "яндекс", "yandexbank"}},
	}
	for _, bank := range banks {
		for _, marker := range bank.markers {
			if strings.Contains(identity, csvHeaderKey(marker)) {
				return bank.name
			}
		}
	}
	return ""
}

func csvFormat(headers []string, filename ...string) string {
	if isTinkoffCSV(headers) {
		return "tinkoff"
	}
	name := ""
	if len(filename) > 0 {
		name = filename[0]
	}
	if bank := detectCSVBank(headers, name); bank != "" {
		return "bank"
	}
	return "generic"
}

func csvSuggestedMapping(headers []string, filename ...string) map[string]string {
	if isTinkoffCSV(headers) {
		return map[string]string{
			"date":               "Дата операции",
			"title":              "Описание",
			"type":               csvTinkoffTypeMapping,
			"amount":             "Сумма в валюте счёта",
			"category":           "Категория по-умолчанию",
			"comment":            "Сообщение",
			"accountId":          csvTinkoffAccountAuto,
			"accountName":        "Имя счёта",
			"bankName":           csvTinkoffBankValue,
			"externalAccountKey": csvTinkoffExternalKeyValue,
			"accountStructure":   csvTinkoffStructureValue,
			"currency":           "Валюта счёта",
			"productName":        csvDefaultProductNameValue,
			"productType":        csvDefaultDebitTypeValue,
		}
	}

	aliases := map[string][]string{
		"date":                          {"date", "operationdate", "transactiondate", "postingdate", "valuedate", "дата", "датаоперации", "датапроводки", "дататранзакции", "датасовершенияоперации", "датаоперации"},
		"title":                         {"title", "name", "description", "details", "operationdescription", "paymentpurpose", "назначениеплатежа", "назначение", "деталиоперации", "описаниеоперации", "название", "наименование", "описание", "получатель", "отправитель"},
		"type":                          {"type", "kind", "operationtype", "transactiontype", "тип", "видоперации", "типоперации", "операция", "приходрасход"},
		"amount":                        {"amountinaccountcurrency", "суммаввалютесчета", "суммаввалютекарты", "суммаоперацииввалютесчета", "amount", "sum", "value", "operationamount", "transactionamount", "сумма", "значение", "суммаоперации", "сумматранзакции", "суммапроводки", "сумма(руб.)", "сумма(руб)", "сумма,руб."},
		"category":                      {"category", "категория", "категорияоперации", "категорияпоумолчанию"},
		"accountId":                     {"accountid", "account_id", "account", "счет", "счёт", "счетid", "счётid", "идентификаторсчета", "основнойсчет"},
		"productId":                     {"productid", "product", "продукт", "продуктid", "карта", "картаid"},
		"transferAccountId":             {"transferaccountid", "transferaccount", "счетперевода", "счётперевода", "счетполучения", "счётполучения"},
		"transferProductId":             {"transferproductid", "transferproduct", "продуктполучения", "картаполучения"},
		"comment":                       {"comment", "note", "memo", "message", "комментарий", "примечание", "сообщение", "назначениеплатежа"},
		"bankName":                      {"bank", "bankname", "банк", "названиебанка"},
		"externalAccountKey":            {"externalaccountkey", "accountnumber", "cardnumber", "счетномер", "счётномер", "номерсчета", "номерсчета", "номеркарты", "маскированнаякарта", "карта"},
		"accountName":                   {"accountname", "счетназвание", "счётназвание", "имясчета", "названиесчета", "названиесчёта", "имякарты", "названиекарты", "продукт"},
		"accountStructure":              {"accountstructure", "accounttype", "structuretype", "типсчета", "типсчёта", "структурасчета", "структурасчёта"},
		"currency":                      {"currency", "accountcurrency", "валюта", "валюта счета", "валюта счёта", "валютасчета", "валютасчёта", "валютакарты", "кодвалюты"},
		"initialBalance":                {"initialbalance", "openingbalance", "начальныйбаланс", "остатокначало"},
		"productName":                   {"productname", "cardname", "названиепродукта", "названиекарты"},
		"productType":                   {"producttype", "cardtype", "типпродукта", "типкарты"},
		"productInitialBalance":         {"productinitialbalance", "начальныйбаланспродукта"},
		"creditLimit":                   {"creditlimit", "кредитныйлимит"},
		"creditDebt":                    {"creditdebt", "кредитнаязадолженность", "долгпокредитке"},
		"cashInitialBalance":            {"cashinitialbalance", "начальныйостатокналичных"},
		"transferBankName":              {"transferbankname", "банкполучателя"},
		"transferExternalAccountKey":    {"transferexternalaccountkey", "внешнийidсчетаполучателя"},
		"transferAccountName":           {"transferaccountname", "названиесчетаполучателя"},
		"transferAccountStructure":      {"transferaccountstructure", "типсчетаполучателя"},
		"transferCurrency":              {"transfercurrency", "валютаполучателя"},
		"transferInitialBalance":        {"transferinitialbalance", "начальныйбаланссчетаполучателя"},
		"transferProductName":           {"transferproductname", "названиепродуктаполучателя"},
		"transferProductType":           {"transferproducttype", "типпродуктаполучателя"},
		"transferProductInitialBalance": {"transferproductinitialbalance", "начальныйбалансапродуктаполучателя"},
		"transferCreditLimit":           {"transfercreditlimit", "кредитныйлимитполучателя"},
		"transferCreditDebt":            {"transfercreditdebt", "кредитнаязадолженностьполучателя"},
		"bankFee":                       {"bankfee", "fee", "комиссия", "комиссиябанка"},
		"sourceAmount":                  {"sourceamount", "исходнаясумма", "суммаобмена"},
		"destinationAmount":             {"destinationamount", "creditedamount", "суммазачисления"},
		"exchangeRate":                  {"exchangerate", "rate", "курс", "курсобмена"},
		"exchangeSourceRateRUB":         {"exchangesourceraterub", "исходныйкурсруб"},
		"exchangeDestinationRateRUB":    {"exchangedestinationraterub", "курсзачисленияруб"},
		"sourceCurrency":                {"sourcecurrency", "исходнаявалюта"},
		"destinationCurrency":           {"destinationcurrency", "валютазачисления"},
		"exchangeRateDate":              {"exchangeratedate", "датакурса"},
	}
	normalized := make(map[string]string, len(headers))
	for _, header := range headers {
		normalized[csvHeaderKey(header)] = header
	}
	result := make(map[string]string)
	for field, choices := range aliases {
		for _, alias := range choices {
			if header, ok := normalized[csvHeaderKey(alias)]; ok {
				result[field] = header
				break
			}
		}
	}
	// Bank statements often encode the direction in the sign and omit a
	// dedicated category. Resolve those common cases without asking the user.
	if result["type"] == "" && result["amount"] != "" {
		result["type"] = csvAmountTypeMapping
	}
	if result["category"] == "" && result["amount"] != "" {
		result["category"] = csvDefaultCategoryValue
	}
	filenameValue := ""
	if len(filename) > 0 {
		filenameValue = filename[0]
	}
	if bank := detectCSVBank(headers, filenameValue); bank != "" {
		if result["bankName"] == "" {
			result["bankName"] = csvAutoBankPrefix + bank
		}
		if result["accountName"] == "" {
			result["accountName"] = csvDefaultAccountNameValue
		}
		if result["accountStructure"] == "" {
			result["accountStructure"] = csvDefaultStructureValue
		}
		if result["currency"] == "" {
			result["currency"] = csvDefaultCurrencyValue
		}
		if result["externalAccountKey"] == "" {
			result["externalAccountKey"] = csvDefaultExternalKeyValue
		}
		if result["productName"] == "" {
			result["productName"] = csvDefaultProductNameValue
		}
		if result["productType"] == "" {
			result["productType"] = csvDefaultDebitTypeValue
		}
	}
	return result
}

func detectCSVDelimiter(data []byte) rune {
	line := strings.SplitN(strings.TrimPrefix(string(data), "\uFEFF"), "\n", 2)[0]
	commas, semicolons := 0, 0
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			if inQuotes && i+1 < len(line) && line[i+1] == '"' {
				i++
				continue
			}
			inQuotes = !inQuotes
		case ',':
			if !inQuotes {
				commas++
			}
		case ';':
			if !inQuotes {
				semicolons++
			}
		}
	}
	if semicolons > commas {
		return ';'
	}
	return ','
}

func parseCSVHeaders(data []byte) ([]string, error) {
	data = []byte(strings.TrimPrefix(string(data), "\uFEFF"))
	reader := csv.NewReader(strings.NewReader(string(data)))
	reader.Comma = detectCSVDelimiter(data)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, err
	}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}
	return header, nil
}

func parseImportCSV(data []byte) ([]importCSVRow, error) {
	return parseImportCSVWithMapping(data, nil)
}

func parseImportCSVWithMapping(data []byte, mapping map[string]string) ([]importCSVRow, error) {
	rows, _, err := parseImportCSVWithMappingStats(data, mapping)
	return rows, err
}

func applyCSVRowEdits(items []importCSVRow, raw string) ([]importCSVRow, error) {
	if strings.TrimSpace(raw) == "" {
		return items, nil
	}
	var editedRows []importCSVRow
	if err := json.Unmarshal([]byte(raw), &editedRows); err != nil {
		return nil, fmt.Errorf("Некорректный список изменённых строк CSV")
	}
	if len(editedRows) != len(items) {
		return nil, fmt.Errorf("Количество изменённых строк не совпадает с исходным файлом")
	}
	for i := range editedRows {
		editedRows[i].Errors = nil
	}
	return editedRows, nil
}

func parseImportCSVWithMappingStats(data []byte, mapping map[string]string) ([]importCSVRow, int, error) {
	headers, err := parseCSVHeaders(data)
	if err != nil {
		return nil, 0, err
	}
	tinkoff := isTinkoffCSV(headers)
	suggested := csvSuggestedMapping(headers)
	if mapping == nil {
		mapping = suggested
	}

	indexes := make(map[string]int, len(headers))
	for i, header := range headers {
		indexes[header] = i
	}

	fields := []string{"date", "title", "type", "amount", "category", "accountId", "productId", "transferAccountId", "transferProductId", "comment", "bankName", "externalAccountKey", "accountName", "accountStructure", "currency", "initialBalance", "productName", "productType", "productInitialBalance", "creditLimit", "creditDebt", "cashInitialBalance", "transferBankName", "transferExternalAccountKey", "transferAccountName", "transferAccountStructure", "transferCurrency", "transferInitialBalance", "transferProductName", "transferProductType", "transferProductInitialBalance", "transferCreditLimit", "transferCreditDebt", "bankFee", "sourceAmount", "destinationAmount", "exchangeRate", "sourceCurrency", "destinationCurrency", "exchangeRateDate", "exchangeSourceRateRUB", "exchangeDestinationRateRUB"}
	required := map[string]bool{"date": true, "title": true, "type": true, "amount": true, "category": true}
	resolved := make(map[string]int, len(fields))
	special := make(map[string]string)
	for _, field := range fields {
		source := strings.TrimSpace(mapping[field])
		if source == "" {
			if required[field] {
				return nil, 0, fmt.Errorf("Не выбрана колонка для поля %s", field)
			}
			continue
		}
		if field == "type" && ((tinkoff && source == csvTinkoffTypeMapping) || source == csvAmountTypeMapping) {
			special[field] = source
			continue
		}
		if field == "category" && source == csvDefaultCategoryValue {
			special[field] = source
			continue
		}
		if field == "accountId" && tinkoff && (source == csvTinkoffAccountAuto || strings.HasPrefix(source, csvTinkoffAccountPrefix)) {
			special[field] = source
			continue
		}
		if field == "bankName" && ((tinkoff && source == csvTinkoffBankValue) || strings.HasPrefix(source, csvAutoBankPrefix)) {
			special[field] = source
			continue
		}
		if field == "accountName" && source == csvDefaultAccountNameValue {
			special[field] = source
			continue
		}
		if field == "currency" && source == csvDefaultCurrencyValue {
			special[field] = source
			continue
		}
		if field == "accountStructure" && ((tinkoff && source == csvTinkoffStructureValue) || source == csvDefaultStructureValue) {
			special[field] = source
			continue
		}
		if field == "externalAccountKey" && ((tinkoff && source == csvTinkoffExternalKeyValue) || source == csvDefaultExternalKeyValue) {
			special[field] = source
			continue
		}
		if field == "productName" && source == csvDefaultProductNameValue {
			special[field] = source
			continue
		}
		if field == "productType" && source == csvDefaultDebitTypeValue {
			special[field] = source
			continue
		}
		if field == "accountId" && tinkoff && strings.HasPrefix(source, csvTinkoffAccountPrefix) {
			special[field] = source
			continue
		}
		if field == "productId" && (strings.HasPrefix(source, csvTinkoffProductPrefix) || strings.HasPrefix(source, csvProductPrefix)) {
			special[field] = source
			continue
		}
		if field == "transferProductId" && strings.HasPrefix(source, csvTransferProductPrefix) {
			special[field] = source
			continue
		}
		index, ok := indexes[source]
		if !ok {
			return nil, 0, fmt.Errorf("Колонка %q для поля %s не найдена", source, field)
		}
		resolved[field] = index
	}

	if tinkoff {
		if special["type"] != csvTinkoffTypeMapping {
			return nil, 0, fmt.Errorf("Для Tinkoff тип операции должен определяться по знаку суммы")
		}
		if special["accountId"] == "" {
			return nil, 0, fmt.Errorf("Выберите автоматическое создание счёта или существующий счёт Fluxora")
		}
	}

	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\uFEFF")))
	reader.Comma = detectCSVDelimiter(data)
	reader.FieldsPerRecord = -1
	if _, err := reader.Read(); err != nil {
		return nil, 0, err
	}

	statusIndex := -1
	analyticsIndex := -1
	if tinkoff {
		for i, header := range headers {
			switch csvHeaderKey(header) {
			case "статус":
				statusIndex = i
			case "учётваналитике", "учетваналитике":
				analyticsIndex = i
			}
		}
	}
	rows := make([]importCSVRow, 0)
	skipped := 0
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, skipped, fmt.Errorf("Строка %d: %v", line, err)
		}
		if line > 5001 {
			return nil, skipped, fmt.Errorf("Файл содержит больше 5000 строк")
		}
		if tinkoff {
			if statusIndex >= 0 && statusIndex < len(record) && strings.TrimSpace(record[statusIndex]) != "Ок" {
				skipped++
				continue
			}
			if analyticsIndex >= 0 && analyticsIndex < len(record) && strings.TrimSpace(record[analyticsIndex]) == "Нет" {
				skipped++
				continue
			}
		}

		value := func(key string) string {
			idx, ok := resolved[key]
			if !ok || idx >= len(record) {
				return ""
			}
			v := strings.TrimSpace(record[idx])
			if len(v) > 1 && v[0] == 39 && strings.ContainsRune("=+-@", rune(v[1])) {
				v = v[1:]
			}
			return strings.ReplaceAll(v, "\u00a0", " ")
		}

		amountRaw := value("amount")
		amount := normalizeImportAmount(amountRaw, true)
		dateValue := value("date")
		kind := value("type")
		if special["type"] == csvAmountTypeMapping {
			if strings.HasPrefix(strings.TrimSpace(amountRaw), "-") {
				kind = "expense"
			} else {
				kind = "income"
			}
		}
		if tinkoff || special["type"] == csvAmountTypeMapping {
			if strings.HasPrefix(strings.TrimSpace(amountRaw), "-") {
				kind = "expense"
			} else {
				kind = "income"
			}
		} else {
			kind = normalizeCSVOperationType(kind, amountRaw)
		}

		accountID := int64(0)
		if source := special["accountId"]; source != "" && source != csvTinkoffAccountAuto {
			accountID, _ = strconv.ParseInt(strings.TrimPrefix(source, csvTinkoffAccountPrefix), 10, 64)
		} else {
			accountID, _ = strconv.ParseInt(value("accountId"), 10, 64)
			if value("accountName") != "" && value("currency") != "" {
				accountID = 0
			}
		}
		transferID, _ := strconv.ParseInt(value("transferAccountId"), 10, 64)
		if value("transferAccountName") != "" && value("transferCurrency") != "" {
			transferID = 0
		}
		productID := int64(0)
		if source := special["productId"]; source != "" {
			productID, _ = strconv.ParseInt(strings.TrimPrefix(strings.TrimPrefix(source, csvTinkoffProductPrefix), csvProductPrefix), 10, 64)
		} else {
			productID, _ = strconv.ParseInt(value("productId"), 10, 64)
			if value("productName") != "" && value("accountName") != "" {
				productID = 0
			}
		}
		transferProductID := int64(0)
		if source := special["transferProductId"]; source != "" {
			transferProductID, _ = strconv.ParseInt(strings.TrimPrefix(source, csvTransferProductPrefix), 10, 64)
		} else {
			transferProductID, _ = strconv.ParseInt(value("transferProductId"), 10, 64)
			if value("transferProductName") != "" && value("transferAccountName") != "" {
				transferProductID = 0
			}
		}

		bankName := value("bankName")
		if special["bankName"] == csvTinkoffBankValue {
			bankName = "Т-Банк"
		}
		if strings.HasPrefix(special["bankName"], csvAutoBankPrefix) {
			bankName = strings.TrimPrefix(special["bankName"], csvAutoBankPrefix)
		}
		if canonical := canonicalRussianBankName(bankName); canonical != "" {
			bankName = canonical
		}
		transferBankName := value("transferBankName")
		if canonical := canonicalRussianBankName(transferBankName); canonical != "" {
			transferBankName = canonical
		}
		accountName := value("accountName")
		if special["accountName"] == csvDefaultAccountNameValue {
			accountName = "Основной счёт"
		}
		currency := strings.ToUpper(strings.TrimSpace(value("currency")))
		if special["currency"] == csvDefaultCurrencyValue {
			currency = "RUB"
		}
		accountStructure := value("accountStructure")
		if special["accountStructure"] == csvTinkoffStructureValue {
			accountStructure = inferTinkoffAccountStructure(accountName, currency)
		} else if special["accountStructure"] == csvDefaultStructureValue {
			accountStructure = "ordinary"
			if currency != "" && currency != "RUB" {
				accountStructure = "foreign"
			}
		} else if accountStructure != "" || currency != "" {
			accountStructure = normalizeImportedAccountStructure(accountStructure, currency)
		}
		externalAccountKey := value("externalAccountKey")
		if special["externalAccountKey"] == csvTinkoffExternalKeyValue {
			externalAccountKey = strings.TrimSpace(accountName) + "|" + currency
		} else if special["externalAccountKey"] == csvDefaultExternalKeyValue {
			externalAccountKey = strings.TrimSpace(bankName) + "|" + strings.TrimSpace(accountName) + "|" + currency
		}
		productName := value("productName")
		if special["productName"] == csvDefaultProductNameValue {
			productName = "Основная карта"
		}
		productType := value("productType")
		if special["productType"] == csvDefaultDebitTypeValue {
			productType = "debit_card"
		}
		if productType == "" {
			productType = "debit_card"
		}

		if len(rows) >= 5000 {
			return nil, skipped, fmt.Errorf("Файл содержит больше 5000 строк")
		}
		categoryValue := value("category")
		if special["category"] == csvDefaultCategoryValue || strings.TrimSpace(categoryValue) == "" {
			categoryValue = "Без категории"
		}
		rows = append(rows, importCSVRow{
			Date: dateValue, Title: value("title"), Type: kind, Amount: amount,
			Category: categoryValue, AccountID: accountID, TransferAccountID: transferID,
			ProductID: productID, TransferProductID: transferProductID, Comment: value("comment"),
			BankFee: func() string {
				v := normalizeImportAmount(value("bankFee"), false)
				if v == "" {
					return "0"
				}
				return v
			}(), SourceAmount: normalizeImportAmount(value("sourceAmount"), false), DestinationAmount: normalizeImportAmount(value("destinationAmount"), false), ExchangeRate: normalizeImportAmount(value("exchangeRate"), false), ExchangeSourceRateRUB: normalizeImportAmount(value("exchangeSourceRateRUB"), false), ExchangeDestinationRateRUB: normalizeImportAmount(value("exchangeDestinationRateRUB"), false), SourceCurrency: strings.ToUpper(value("sourceCurrency")), DestinationCurrency: strings.ToUpper(value("destinationCurrency")), ExchangeRateDate: value("exchangeRateDate"),
			BankName: bankName, ExternalAccountKey: externalAccountKey, AccountName: accountName,
			AccountStructure: accountStructure, Currency: currency,
			InitialBalance: normalizeImportAmount(value("initialBalance"), false),
			ProductName:    productName, ProductType: normalizeImportedProductType(productType),
			ProductInitialBalance: normalizeImportAmount(value("productInitialBalance"), false),
			CreditLimit:           normalizeImportAmount(value("creditLimit"), false),
			CreditDebt:            normalizeImportAmount(value("creditDebt"), false), CashInitialBalance: normalizeImportAmount(value("cashInitialBalance"), false),
			TransferBankName: transferBankName, TransferExternalAccountKey: value("transferExternalAccountKey"),
			TransferAccountName: value("transferAccountName"),
			TransferAccountStructure: func() string {
				structure, transferCurrency := value("transferAccountStructure"), strings.ToUpper(strings.TrimSpace(value("transferCurrency")))
				if structure != "" || transferCurrency != "" {
					return normalizeImportedAccountStructure(structure, transferCurrency)
				}
				return ""
			}(),
			TransferCurrency: strings.ToUpper(strings.TrimSpace(value("transferCurrency"))), TransferInitialBalance: normalizeImportAmount(value("transferInitialBalance"), false),
			TransferProductName: value("transferProductName"), TransferProductType: normalizeImportedProductType(value("transferProductType")),
			TransferProductInitialBalance: normalizeImportAmount(value("transferProductInitialBalance"), false),
			TransferCreditLimit:           normalizeImportAmount(value("transferCreditLimit"), false), TransferCreditDebt: normalizeImportAmount(value("transferCreditDebt"), false),
			Errors: []string{},
		})
	}
	return rows, skipped, nil
}

func inferTinkoffAccountStructure(accountName, currency string) string {
	if currency != "RUB" {
		return "foreign"
	}
	name := strings.ToLower(strings.TrimSpace(accountName))
	if strings.Contains(name, "накоп") || strings.Contains(name, "кубыш") || strings.Contains(name, "сберег") {
		return "savings"
	}
	return "ordinary"
}

func normalizeImportedAccountStructure(value, currency string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "ordinary", "bank", "обычный", "обычный счет", "обычный счёт", "текущий", "расчетный", "расчётный":
		return "ordinary"
	case "savings", "накопительный", "накопительный счет", "накопительный счёт", "сберегательный":
		return "savings"
	case "foreign", "иностранный", "валютный", "валютный счет", "валютный счёт":
		return "foreign"
	case "":
		if currency != "" && currency != "RUB" {
			return "foreign"
		}
		return "ordinary"
	default:
		return ""
	}
}

func normalizeImportedProductType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "credit_card", "credit", "кредитная", "кредитная карта", "кредитка":
		return "credit_card"
	case "debit_card", "debit", "дебетовая", "дебетовая карта":
		return "debit_card"
	case "":
		return "debit_card"
	default:
		return ""
	}
}

func csvHasNonZeroFraction(value string) bool {
	parts := strings.SplitN(strings.TrimSpace(value), ".", 2)
	return len(parts) == 2 && strings.Trim(parts[1], "0") != ""
}

func normalizeImportAmount(value string, absolute bool) string {
	value = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ",", ".").Replace(strings.TrimSpace(value))
	if absolute {
		value = strings.TrimPrefix(value, "-")
		value = strings.TrimPrefix(value, "+")
	}
	return value
}

func normalizeCSVOperationType(value, amountRaw string) string {
	normalized := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(value, "ё", "е")))
	switch normalized {
	case "income", "приход", "поступление", "зачисление", "пополнение", "доход", "возврат", "возврат покупки":
		return "income"
	case "expense", "расход", "списание", "покупка", "оплата", "платеж", "платёж":
		return "expense"
	case "transfer", "debt_payment", "exchange", "cash_withdrawal", "cash_deposit", "account_snapshot", "cash_snapshot":
		return normalized
	case "перевод", "перевод между счетами":
		if strings.HasPrefix(strings.TrimSpace(amountRaw), "-") {
			return "expense"
		}
		return "income"
	case "debit":
		return "expense"
	case "credit":
		return "income"
	default:
		if strings.HasPrefix(strings.TrimSpace(amountRaw), "-") {
			return "expense"
		}
		return "income"
	}
}

func parseImportDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02",
		"02.01.2006 15:04:05",
		"02.01.2006",
		"2006-01-02 15:04:05",
		"02.01.2006 15:04",
		"02/01/2006",
		"01/02/2006",
		"2006/01/02",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("неподдерживаемый формат даты")
}

func validateImportRow(row *importCSVRow) {
	if _, err := parseImportDate(row.Date); err != nil {
		row.Errors = append(row.Errors, "Некорректная дата")
	}
	if row.Title == "" || len([]rune(row.Title)) > 160 {
		row.Errors = append(row.Errors, "Некорректное название")
	}
	if row.Type != "income" && row.Type != "expense" && row.Type != "transfer" && row.Type != "debt_payment" && row.Type != "exchange" && row.Type != "cash_withdrawal" && row.Type != "cash_deposit" && row.Type != "cash_snapshot" && row.Type != "account_snapshot" {
		row.Errors = append(row.Errors, "Неизвестный тип")
	}
	if !accountAmountPattern.MatchString(row.Amount) || strings.HasPrefix(row.Amount, "-") || (strings.Trim(row.Amount, "0.") == "" && row.Type != "cash_snapshot" && row.Type != "account_snapshot") {
		row.Errors = append(row.Errors, "Некорректная сумма")
	}
	if row.Category == "" || len([]rune(row.Category)) > 80 {
		row.Errors = append(row.Errors, "Некорректная категория")
	}
	if row.Type != "cash_snapshot" && row.AccountID <= 0 && (strings.TrimSpace(row.AccountName) == "" || strings.TrimSpace(row.Currency) == "") {
		row.Errors = append(row.Errors, "Не указан счёт и нет данных для его создания")
	}
	if row.AccountID <= 0 && row.AccountName != "" {
		if row.AccountStructure != "ordinary" && row.AccountStructure != "savings" && row.AccountStructure != "foreign" {
			row.Errors = append(row.Errors, "Не удалось определить тип банковского счёта")
		}
		if row.AccountStructure == "foreign" && !supportedExchangeCurrency(row.Currency) {
			row.Errors = append(row.Errors, "Неподдерживаемая валюта иностранного счёта")
		}
		if row.AccountStructure != "foreign" && row.Currency != "RUB" {
			row.Errors = append(row.Errors, "Обычные и накопительные счета должны быть в RUB")
		}
		if row.AccountStructure == "ordinary" && row.ProductID <= 0 {
			if row.ProductName == "" {
				row.Errors = append(row.Errors, "Не указано название банковского продукта")
			}
			if row.ProductType != "debit_card" && row.ProductType != "credit_card" {
				row.Errors = append(row.Errors, "Неизвестный тип банковского продукта")
			}
			if row.ProductType == "credit_card" && row.ProductInitialBalance != "" && strings.Trim(row.ProductInitialBalance, "0.") != "" {
				row.Errors = append(row.Errors, "У кредитной карты начальный баланс должен быть равен нулю")
			}
			if row.ProductType == "credit_card" && row.CreditLimit == "" {
				row.Errors = append(row.Errors, "Для кредитной карты укажите кредитный лимит")
			}
		}
	}
	for _, amount := range []string{row.InitialBalance, row.ProductInitialBalance, row.CreditLimit, row.CreditDebt, row.CashInitialBalance} {
		if amount != "" && (!accountAmountPattern.MatchString(amount) || strings.HasPrefix(amount, "-")) {
			row.Errors = append(row.Errors, "Некорректные данные начального баланса или кредитного лимита")
			break
		}
	}
	if (row.Type == "transfer" || row.Type == "exchange") && row.TransferAccountID <= 0 && (strings.TrimSpace(row.TransferAccountName) == "" || row.TransferCurrency == "") {
		row.Errors = append(row.Errors, "Некорректный счёт получения")
	}
	if row.Type == "debt_payment" && (row.TransferAccountID <= 0 && row.TransferAccountName == "" || row.TransferProductID <= 0 && row.TransferProductName == "") {
		row.Errors = append(row.Errors, "Для погашения долга выберите оба продукта")
	}
	if row.Type == "transfer" || row.Type == "debt_payment" || row.Type == "exchange" {
		if row.TransferAccountID <= 0 {
			if row.TransferAccountName == "" || row.TransferCurrency == "" {
				row.Errors = append(row.Errors, "Не указаны данные счёта получения")
			} else if row.TransferAccountStructure != "ordinary" && row.TransferAccountStructure != "savings" && row.TransferAccountStructure != "foreign" {
				row.Errors = append(row.Errors, "Не удалось определить тип счёта получения")
			} else if row.TransferAccountStructure == "foreign" && !supportedExchangeCurrency(row.TransferCurrency) {
				row.Errors = append(row.Errors, "Неподдерживаемая валюта счёта получения")
			} else if row.TransferAccountStructure != "foreign" && row.TransferCurrency != "RUB" {
				row.Errors = append(row.Errors, "Обычный и накопительный счёт получения должны быть в RUB")
			}
			if row.TransferAccountStructure == "ordinary" && row.TransferProductID <= 0 && row.TransferProductName == "" {
				row.Errors = append(row.Errors, "Не указан продукт счёта получения")
			}
			if row.TransferAccountStructure != "ordinary" && (row.TransferProductID > 0 || row.TransferProductName != "") {
				row.Errors = append(row.Errors, "У счёта получения нет банковских продуктов")
			}
		}
	}
	if row.Type != "transfer" && row.Type != "debt_payment" && row.Type != "exchange" && row.TransferAccountID != 0 {
		row.Errors = append(row.Errors, "Второй счёт допустим только для перевода")
	}
	if row.BankFee != "" && (!accountAmountPattern.MatchString(row.BankFee) || strings.HasPrefix(row.BankFee, "-")) {
		row.Errors = append(row.Errors, "Некорректная комиссия")
	}
	if row.Type != "transfer" && row.Type != "exchange" && row.BankFee != "" && strings.Trim(row.BankFee, "0.") != "" {
		row.Errors = append(row.Errors, "Комиссия допустима только для перевода или обмена")
	}
	if row.Type == "exchange" {
		if !accountAmountPattern.MatchString(row.SourceAmount) || strings.HasPrefix(row.SourceAmount, "-") ||
			!accountAmountPattern.MatchString(row.DestinationAmount) || strings.HasPrefix(row.DestinationAmount, "-") ||
			!csvExchangeRatePattern.MatchString(row.ExchangeRate) {
			row.Errors = append(row.Errors, "Некорректные данные валютного обмена")
		}
		if !supportedExchangeUnit(row.SourceCurrency) {
			row.Errors = append(row.Errors, "Неподдерживаемая исходная валюта обмена")
		}
		if !supportedExchangeUnit(row.DestinationCurrency) {
			row.Errors = append(row.Errors, "Неподдерживаемая валюта зачисления")
		}
		if row.SourceCurrency == row.DestinationCurrency {
			row.Errors = append(row.Errors, "Для обмена нужны две разные валюты")
		}
		legacyRate := row.ExchangeSourceRateRUB == "" && row.ExchangeDestinationRateRUB == ""
		if legacyRate {
			switch {
			case row.SourceCurrency == "RUB" && supportedExchangeCurrency(row.DestinationCurrency):
				row.ExchangeSourceRateRUB, row.ExchangeDestinationRateRUB = "1", row.ExchangeRate
			case row.DestinationCurrency == "RUB" && supportedExchangeCurrency(row.SourceCurrency):
				row.ExchangeSourceRateRUB, row.ExchangeDestinationRateRUB = row.ExchangeRate, "1"
			default:
				row.Errors = append(row.Errors, "Для обмена двух иностранных валют нужны оба курса ЦБ")
			}
		}
		if !csvExchangeRatePattern.MatchString(row.ExchangeSourceRateRUB) ||
			!csvExchangeRatePattern.MatchString(row.ExchangeDestinationRateRUB) {
			row.Errors = append(row.Errors, "Некорректные курсы валют относительно рубля")
		}
		if len(row.Errors) == 0 {
			effectiveRate, err := calculateEffectiveExchangeRate(row.ExchangeSourceRateRUB, row.ExchangeDestinationRateRUB)
			if err != nil {
				row.Errors = append(row.Errors, "Некорректные курсы валют")
			} else if !legacyRate && normalizeCSVAmount(effectiveRate) != normalizeCSVAmount(row.ExchangeRate) {
				row.Errors = append(row.Errors, "Эффективный курс не соответствует курсам ЦБ")
			} else {
				row.ExchangeRate = effectiveRate
			}
		}
		if row.SourceAmount != "" && normalizeCSVAmount(row.SourceAmount) != normalizeCSVAmount(row.Amount) {
			row.Errors = append(row.Errors, "Сумма операции не совпадает с исходной суммой обмена")
		}
		if _, err := parseImportDate(row.ExchangeRateDate); err != nil {
			row.Errors = append(row.Errors, "Некорректная дата курса")
		}
		if len(row.Errors) == 0 {
			expected, err := calculateExchangeDestinationWithRates(row.SourceAmount, row.BankFee, row.ExchangeSourceRateRUB, row.ExchangeDestinationRateRUB, row.SourceCurrency, row.DestinationCurrency)
			if err != nil || normalizeCSVAmount(expected) != normalizeCSVAmount(row.DestinationAmount) {
				row.Errors = append(row.Errors, "Сумма зачисления не соответствует сохранённому курсу и комиссии")
			}
		}
	}
	if len([]rune(row.Comment)) > 1000 {
		row.Errors = append(row.Errors, "Слишком длинный комментарий")
	}
}

type csvImportDB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func resolveCSVAccountAndProduct(ctx context.Context, database csvImportDB, userID int64, row *importCSVRow, create bool) error {
	if strings.EqualFold(strings.TrimSpace(row.Currency), "JPY") {
		return fmt.Errorf("Валюта JPY больше не поддерживается")
	}
	var structure, currency string
	if row.AccountID > 0 {
		err := database.QueryRow(ctx, "SELECT structure_type,currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL", row.AccountID, userID).Scan(&structure, &currency)
		if err != nil {
			return fmt.Errorf("Счёт не найден")
		}
		if row.Currency != "" && row.Currency != currency {
			return fmt.Errorf("Валюта выписки не совпадает с выбранным счётом")
		}
		if row.AccountStructure != "" && row.AccountStructure != structure {
			return fmt.Errorf("Тип выписки не совпадает с выбранным счётом")
		}
	} else {
		if strings.TrimSpace(row.AccountName) == "" || row.Currency == "" {
			return fmt.Errorf("Не хватает данных для создания банковского счёта")
		}
		structure = row.AccountStructure
		currency = row.Currency
		lookupAccount := func() (int64, error) {
			var foundID int64
			var lookupErr error
			if row.BankName != "" && row.ExternalAccountKey != "" {
				lookupErr = database.QueryRow(ctx, `
					SELECT id FROM accounts
					WHERE user_id=$1 AND status='active' AND deleted_at IS NULL AND lower(bank_name)=lower($2) AND external_account_key=$3
				`, userID, row.BankName, row.ExternalAccountKey).Scan(&foundID)
			} else {
				lookupErr = database.QueryRow(ctx, `
					SELECT id FROM accounts
					WHERE user_id=$1 AND status='active' AND deleted_at IS NULL AND lower(name)=lower($2) AND currency=$3 AND structure_type=$4
					  AND COALESCE(lower(bank_name),'')=lower($5)
					ORDER BY id LIMIT 1
				`, userID, row.AccountName, currency, structure, row.BankName).Scan(&foundID)
			}
			return foundID, lookupErr
		}
		foundID, lookupErr := lookupAccount()
		if lookupErr == pgx.ErrNoRows && create {
			// Serialize account creation for this user, then repeat the lookup.
			// Another import may have created the same account while this one
			// was waiting for the user row lock.
			var lockedUserID int64
			if err := database.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", userID).Scan(&lockedUserID); err != nil {
				return fmt.Errorf("Не удалось заблокировать профиль для создания счёта")
			}
			foundID, lookupErr = lookupAccount()
		}
		if lookupErr == nil {
			row.AccountID = foundID
			if err := database.QueryRow(ctx, "SELECT structure_type,currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL", foundID, userID).Scan(&structure, &currency); err != nil {
				return fmt.Errorf("Не удалось прочитать найденный счёт")
			}
			if structure != row.AccountStructure || currency != row.Currency {
				return fmt.Errorf("Данные счёта в CSV не совпадают с найденным банковским счётом")
			}
		} else if lookupErr != pgx.ErrNoRows {
			return fmt.Errorf("Не удалось найти банковский счёт")
		} else if create {
			if structure == "credit" {
				return fmt.Errorf("Кредитный счёт %q не найден по названию и банку. Сначала создайте кредитный продукт в разделе «Счета», затем повторите импорт", row.AccountName)
			}
			var subscriptionTier string
			if err := database.QueryRow(ctx, "SELECT subscription_tier FROM users WHERE id=$1 FOR UPDATE", userID).Scan(&subscriptionTier); err != nil {
				return fmt.Errorf("Не удалось определить тариф для импорта счетов")
			}
			limits := accountLimitsForTier(subscriptionTier)
			var totalCount, ordinaryCount, savingsCount, foreignCount int
			if err := database.QueryRow(ctx, `
				SELECT COUNT(*), COUNT(*) FILTER (WHERE structure_type='ordinary'),
				       COUNT(*) FILTER (WHERE structure_type='savings'), COUNT(*) FILTER (WHERE structure_type='foreign')
				FROM accounts WHERE user_id=$1 AND status='active' AND deleted_at IS NULL
			`, userID).Scan(&totalCount, &ordinaryCount, &savingsCount, &foreignCount); err != nil {
				return fmt.Errorf("Не удалось проверить лимиты банковских счетов")
			}
			if totalCount >= limits.Total || (structure == "ordinary" && ordinaryCount >= limits.Ordinary) ||
				(structure == "savings" && savingsCount >= limits.Savings) || (structure == "foreign" && foreignCount >= limits.Foreign) {
				return fmt.Errorf("Достигнут лимит счетов Fluxora для тарифа %s: нельзя создать счёт %q (%d из %d всего)", subscriptionTier, row.AccountName, totalCount, limits.Total)
			}
			if structure == "foreign" {
				var currencyExists bool
				if err := database.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=$1 AND status='active' AND deleted_at IS NULL AND structure_type='foreign' AND currency=$2)", userID, currency).Scan(&currencyExists); err != nil {
					return fmt.Errorf("Не удалось проверить валюту иностранного счёта")
				}
				if currencyExists {
					return fmt.Errorf("Иностранный счёт в валюте %s уже существует", currency)
				}
			}
			initialBalance := row.InitialBalance
			if structure == "ordinary" {
				if row.ProductInitialBalance == "" {
					row.ProductInitialBalance = initialBalance
				}
				initialBalance = "0"
			}
			if initialBalance == "" {
				initialBalance = "0"
			}
			accountType := "bank"
			if structure == "savings" {
				accountType = "savings"
			}
			if err := database.QueryRow(ctx, `
				INSERT INTO accounts(user_id,name,account_type,initial_balance,currency,structure_type,icon,color,bank_name,external_account_key)
				VALUES($1,$2,$3,$4::numeric,$5,$6,'wallet','#64748b',NULLIF($7,''),NULLIF($8,''))
				RETURNING id
			`, userID, row.AccountName, accountType, initialBalance, currency, structure, row.BankName, row.ExternalAccountKey).Scan(&row.AccountID); err != nil {
				return fmt.Errorf("Не удалось создать банковский счёт из CSV")
			}
		}
	}
	if currency == "JPY" {
		return fmt.Errorf("Валюта JPY больше не поддерживается")
	}
	row.AccountStructure = structure
	row.Currency = currency
	if create {
		var lockedAccountID int64
		if err := database.QueryRow(ctx, "SELECT id FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", row.AccountID, userID).Scan(&lockedAccountID); err != nil {
			return fmt.Errorf("Не удалось заблокировать активный счёт для импорта")
		}
	}
	if structure != "ordinary" {
		if row.ProductID > 0 {
			return fmt.Errorf("У накопительного и иностранного счёта не должно быть банковского продукта")
		}
		return nil
	}
	if row.ProductID > 0 {
		var exists bool
		if err := database.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3)", row.ProductID, row.AccountID, userID).Scan(&exists); err != nil || !exists {
			return fmt.Errorf("Продукт не найден в выбранном счёте")
		}
		return nil
	}
	if strings.TrimSpace(row.ProductName) == "" {
		return fmt.Errorf("Для обычного счёта укажите банковский продукт")
	}
	productType := row.ProductType
	if productType == "" {
		productType = "debit_card"
	}
	var productID int64
	err := database.QueryRow(ctx, `
		SELECT id FROM account_products
		WHERE user_id=$1 AND account_id=$2 AND lower(name)=lower($3) AND product_type=$4
		ORDER BY id LIMIT 1
	`, userID, row.AccountID, row.ProductName, productType).Scan(&productID)
	if err == nil {
		row.ProductID = productID
		return nil
	}
	if err != pgx.ErrNoRows {
		return fmt.Errorf("Не удалось найти банковский продукт")
	}
	if !create {
		return nil
	}

	var count int
	if err := database.QueryRow(ctx, "SELECT COUNT(*) FROM account_products WHERE account_id=$1 AND user_id=$2", row.AccountID, userID).Scan(&count); err != nil {
		return fmt.Errorf("Не удалось проверить количество банковских продуктов")
	}
	if count >= 5 {
		return fmt.Errorf("В одном счёте может быть не более 5 продуктов")
	}
	product := productPayload{
		AccountID: row.AccountID, Name: row.ProductName, Type: productType,
		InitialBalance: row.ProductInitialBalance, CreditLimit: row.CreditLimit, CreditDebt: row.CreditDebt,
	}
	if message := validateProduct(&product); message != "" {
		return fmt.Errorf("%s", message)
	}
	err = database.QueryRow(ctx, `
		INSERT INTO account_products(user_id,account_id,name,product_type,initial_balance,credit_limit,credit_debt,icon,color)
		VALUES($1,$2,$3,$4,$5::numeric,$6::numeric,$7::numeric,$8,$9) RETURNING id
	`, userID, row.AccountID, product.Name, product.Type, product.InitialBalance, product.CreditLimit, product.CreditDebt, product.Icon, product.Color).Scan(&row.ProductID)
	if err != nil {
		return fmt.Errorf("Не удалось создать банковский продукт из CSV")
	}
	return nil
}

func validateCSVCashMovementAccount(ctx context.Context, database csvImportDB, userID int64, row *importCSVRow) error {
	structure, currency := row.AccountStructure, row.Currency
	if row.AccountID > 0 {
		if err := database.QueryRow(ctx, `
			SELECT structure_type,currency FROM accounts
			WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL
		`, row.AccountID, userID).Scan(&structure, &currency); err != nil {
			return fmt.Errorf("Для движения наличных нужен активный счёт")
		}
	}
	if currency != "RUB" {
		return fmt.Errorf("Движения наличных доступны только для рублёвых счетов")
	}
	switch structure {
	case "ordinary":
		productType := row.ProductType
		if row.ProductID > 0 && row.AccountID > 0 {
			if err := database.QueryRow(ctx, `
				SELECT product_type FROM account_products
				WHERE id=$1 AND account_id=$2 AND user_id=$3
			`, row.ProductID, row.AccountID, userID).Scan(&productType); err != nil {
				return fmt.Errorf("Дебетовая карта не найдена в выбранном счёте")
			}
		}
		if productType != "debit_card" {
			return fmt.Errorf("Для движения наличных выберите дебетовую карту")
		}
	case "savings":
		return fmt.Errorf("Накопительный счёт можно пополнять и снимать только переводами между собственными счетами")
	default:
		return fmt.Errorf("Для движения наличных выберите рублёвый счёт или дебетовую карту")
	}
	return nil
}

func resolveCSVTransferEndpoint(ctx context.Context, database csvImportDB, userID int64, row *importCSVRow, create bool) error {
	if row.Type != "transfer" && row.Type != "debt_payment" && row.Type != "exchange" {
		return nil
	}
	destination := importCSVRow{
		AccountID: row.TransferAccountID, BankName: row.TransferBankName,
		ExternalAccountKey: row.TransferExternalAccountKey, AccountName: row.TransferAccountName,
		AccountStructure: row.TransferAccountStructure, Currency: row.TransferCurrency,
		InitialBalance: row.TransferInitialBalance, ProductID: row.TransferProductID,
		ProductName: row.TransferProductName, ProductType: row.TransferProductType,
		ProductInitialBalance: row.TransferProductInitialBalance, CreditLimit: row.TransferCreditLimit,
		CreditDebt: row.TransferCreditDebt,
	}
	if err := resolveCSVAccountAndProduct(ctx, database, userID, &destination, create); err != nil {
		return fmt.Errorf("Счёт получения: %w", err)
	}
	row.TransferAccountID, row.TransferProductID = destination.AccountID, destination.ProductID
	row.TransferBankName, row.TransferExternalAccountKey = destination.BankName, destination.ExternalAccountKey
	row.TransferAccountName, row.TransferAccountStructure, row.TransferCurrency = destination.AccountName, destination.AccountStructure, destination.Currency
	row.TransferInitialBalance, row.TransferProductName, row.TransferProductType = destination.InitialBalance, destination.ProductName, destination.ProductType
	row.TransferProductInitialBalance, row.TransferCreditLimit, row.TransferCreditDebt = destination.ProductInitialBalance, destination.CreditLimit, destination.CreditDebt
	return nil
}

func csvHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	switch r.URL.Path {
	case "/api/export.csv":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
			return
		}
		fromValue, errFrom := parseOptionalDate(r.URL.Query().Get("from"))
		toValue, errTo := parseOptionalDate(r.URL.Query().Get("to"))
		if errFrom != nil || errTo != nil {
			http.Error(w, `{"error":"Некорректный период экспорта"}`, 400)
			return
		}
		if fromValue != nil && toValue != nil && fromValue.(time.Time).After(toValue.(time.Time)) {
			http.Error(w, `{"error":"Начало периода позже его окончания"}`, 400)
			return
		}
		accountFilter := int64(0)
		if raw := r.URL.Query().Get("accountId"); raw != "" {
			parsed, parseErr := strconv.ParseInt(raw, 10, 64)
			if parseErr != nil || parsed <= 0 {
				http.Error(w, `{"error":"Некорректный счёт экспорта"}`, 400)
				return
			}
			accountFilter = parsed
		}
		rows, err := database.Query(r.Context(),
			"SELECT t.operation_date::text,t.title,t.operation_type,t.amount::text,t.bank_fee::text,t.category,"+
				"COALESCE(t.source_amount::text,''),COALESCE(t.destination_amount::text,''),COALESCE(t.exchange_rate::text,''),"+
				"COALESCE(t.source_currency,''),COALESCE(t.destination_currency,''),COALESCE(t.exchange_rate_date::text,''),"+
				"COALESCE(t.exchange_source_rate_rub::text,''),COALESCE(t.exchange_destination_rate_rub::text,''),"+
				"t.account_id,COALESCE(t.transfer_account_id,0),COALESCE(t.product_id,0),COALESCE(t.transfer_product_id,0),t.comment,"+
				"COALESCE(a.bank_name,''),COALESCE(a.external_account_key,''),a.name,a.structure_type,a.currency,a.initial_balance::text,"+
				"COALESCE(p.name,''),COALESCE(p.product_type,''),COALESCE(p.initial_balance::text,'0'),"+
				"COALESCE(p.credit_limit::text,'0'),COALESCE(p.credit_debt::text,'0'),"+
				"COALESCE(ta.bank_name,''),COALESCE(ta.external_account_key,''),COALESCE(ta.name,''),COALESCE(ta.structure_type,''),COALESCE(ta.currency,''),COALESCE(ta.initial_balance::text,'0'),"+
				"COALESCE(tp.name,''),COALESCE(tp.product_type,''),COALESCE(tp.initial_balance::text,'0'),COALESCE(tp.credit_limit::text,'0'),COALESCE(tp.credit_debt::text,'0') "+
				"FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.user_id=t.user_id "+
				"LEFT JOIN account_products p ON p.id=t.product_id AND p.user_id=t.user_id "+
				"LEFT JOIN accounts ta ON ta.id=t.transfer_account_id AND ta.user_id=t.user_id "+
				"LEFT JOIN account_products tp ON tp.id=t.transfer_product_id AND tp.user_id=t.user_id "+
				"WHERE t.user_id=$1 AND ($2::date IS NULL OR t.operation_date >= $2::date) "+
				"AND ($3::date IS NULL OR t.operation_date <= $3::date) "+
				"AND ($4::bigint=0 OR t.account_id=$4 OR t.transfer_account_id=$4) "+
				"AND ($5='' OR t.category=$5) ORDER BY t.operation_date,t.id",
			userID, fromValue, toValue, accountFilter, r.URL.Query().Get("category"))
		if err != nil {
			http.Error(w, `Не удалось подготовить экспорт`, 500)
			return
		}
		defer rows.Close()
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="fluxora-transactions.csv"`)
		_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
		writer := csv.NewWriter(w)
		_ = writer.Write([]string{"date", "title", "type", "amount", "bankFee", "category", "sourceAmount", "destinationAmount", "exchangeRate", "sourceCurrency", "destinationCurrency", "exchangeRateDate", "accountId", "transferAccountId", "productId", "transferProductId", "comment", "bankName", "externalAccountKey", "accountName", "accountStructure", "currency", "initialBalance", "productName", "productType", "productInitialBalance", "creditLimit", "creditDebt", "transferBankName", "transferExternalAccountKey", "transferAccountName", "transferAccountStructure", "transferCurrency", "transferInitialBalance", "transferProductName", "transferProductType", "transferProductInitialBalance", "transferCreditLimit", "transferCreditDebt", "cashInitialBalance", "exchangeSourceRateRUB", "exchangeDestinationRateRUB"})
		if fromValue == nil && toValue == nil && accountFilter == 0 && r.URL.Query().Get("category") == "" {
			accountRows, accountErr := database.Query(r.Context(), `
				SELECT a.id,COALESCE(a.bank_name,''),COALESCE(a.external_account_key,''),a.name,a.structure_type,a.currency,a.initial_balance::text,
					COALESCE(p.id,0),COALESCE(p.name,''),COALESCE(p.product_type,''),COALESCE(p.initial_balance::text,'0'),COALESCE(p.credit_limit::text,'0'),COALESCE(p.credit_debt::text,'0')
				FROM accounts a LEFT JOIN account_products p ON p.account_id=a.id AND p.user_id=a.user_id AND p.deleted_at IS NULL
				WHERE a.user_id=$1 AND a.status='active' AND a.deleted_at IS NULL ORDER BY a.id,p.id
			`, userID)
			if accountErr != nil {
				http.Error(w, "Не удалось экспортировать банковские счета", 500)
				return
			}
			for accountRows.Next() {
				var accountID, productID int64
				var bankName, externalKey, accountName, structure, currency, initialBalance, productName, productType, productInitial, creditLimit, creditDebt string
				if scanErr := accountRows.Scan(&accountID, &bankName, &externalKey, &accountName, &structure, &currency, &initialBalance, &productID, &productName, &productType, &productInitial, &creditLimit, &creditDebt); scanErr != nil {
					accountRows.Close()
					http.Error(w, "Не удалось прочитать банковские счета", 500)
					return
				}
				if structure == "ordinary" && productID == 0 {
					productName = "Основная карта"
					productType = "debit_card"
					productInitial = initialBalance
					initialBalance = "0"
				}
				_ = writer.Write([]string{"1970-01-01", safeCSVCell(accountName), "account_snapshot", "0", "0", "Account metadata", "", "", "", "", "", "", strconv.FormatInt(accountID, 10), "0", strconv.FormatInt(productID, 10), "0", "", safeCSVCell(bankName), safeCSVCell(externalKey), safeCSVCell(accountName), structure, currency, initialBalance, safeCSVCell(productName), productType, productInitial, creditLimit, creditDebt, "", "", "", "", "", "", "", "", "", "", "", "", "", ""})
			}
			if accountRows.Err() != nil {
				accountRows.Close()
				http.Error(w, "Ошибка экспорта банковских счетов", 500)
				return
			}
			accountRows.Close()
		}
		for rows.Next() {
			var record []string
			var date, title, kind, amount, bankFee, category string
			var sourceAmount, destinationAmount, exchangeRate, sourceCurrency, destinationCurrency, exchangeRateDate, exchangeSourceRateRUB, exchangeDestinationRateRUB string
			var comment, bankName, externalAccountKey, accountName, accountStructure, currency, initialBalance string
			var productName, productType, productInitialBalance, creditLimit, creditDebt string
			var transferBankName, transferExternalAccountKey, transferAccountName, transferAccountStructure, transferCurrency, transferInitialBalance string
			var transferProductName, transferProductType, transferProductInitialBalance, transferCreditLimit, transferCreditDebt string
			var account, transfer, product, transferProduct int64
			if err := rows.Scan(&date, &title, &kind, &amount, &bankFee, &category,
				&sourceAmount, &destinationAmount, &exchangeRate, &sourceCurrency, &destinationCurrency, &exchangeRateDate, &exchangeSourceRateRUB, &exchangeDestinationRateRUB,
				&account, &transfer, &product, &transferProduct, &comment,
				&bankName, &externalAccountKey, &accountName, &accountStructure, &currency, &initialBalance,
				&productName, &productType, &productInitialBalance, &creditLimit, &creditDebt,
				&transferBankName, &transferExternalAccountKey, &transferAccountName, &transferAccountStructure, &transferCurrency, &transferInitialBalance,
				&transferProductName, &transferProductType, &transferProductInitialBalance, &transferCreditLimit, &transferCreditDebt); err != nil {
				return
			}
			record = []string{
				date, safeCSVCell(title), kind, amount, bankFee, safeCSVCell(category),
				sourceAmount, destinationAmount, exchangeRate, sourceCurrency, destinationCurrency, exchangeRateDate,
				strconv.FormatInt(account, 10), strconv.FormatInt(transfer, 10), strconv.FormatInt(product, 10), strconv.FormatInt(transferProduct, 10),
				safeCSVCell(comment), safeCSVCell(bankName), safeCSVCell(externalAccountKey), safeCSVCell(accountName),
				accountStructure, currency, initialBalance, safeCSVCell(productName), productType, productInitialBalance, creditLimit, creditDebt,
				safeCSVCell(transferBankName), safeCSVCell(transferExternalAccountKey), safeCSVCell(transferAccountName), transferAccountStructure, transferCurrency, transferInitialBalance,
				safeCSVCell(transferProductName), transferProductType, transferProductInitialBalance, transferCreditLimit, transferCreditDebt,
				"", exchangeSourceRateRUB, exchangeDestinationRateRUB,
			}
			_ = writer.Write(record)
		}
		// Cash wallet opening balance and movements are exported separately from transactions.
		fullExport := fromValue == nil && toValue == nil && accountFilter == 0 && r.URL.Query().Get("category") == ""
		cashInitialBalance := "0"
		cashBalanceErr := database.QueryRow(r.Context(), "SELECT initial_balance::text FROM cash_wallets WHERE user_id=$1", userID).Scan(&cashInitialBalance)
		if cashBalanceErr == nil && fullExport {
			_ = writer.Write([]string{"1970-01-01", "Cash wallet opening balance", "cash_snapshot", "0", "0", "Cash", "", "", "", "", "", "", "0", "0", "0", "0", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", cashInitialBalance, "", ""})
		}
		categoryFilter := r.URL.Query().Get("category")
		if categoryFilter == "" || strings.EqualFold(categoryFilter, "Cash") {
			if !fullExport {
				// A filtered export is a report, not a full wallet backup. Start its
				// cash movement subset from zero rather than carrying a stale opening balance.
				cashInitialBalance = "0"
			}
			cashRows, cashErr := database.Query(r.Context(), `
				SELECT m.operation_date::text,m.title,m.movement_type,m.amount::text,m.account_id,
					COALESCE(m.product_id,0),COALESCE(a.bank_name,''),COALESCE(a.external_account_key,''),a.name,
					a.structure_type,a.currency,a.initial_balance::text,COALESCE(p.name,''),COALESCE(p.product_type,''),
					COALESCE(p.initial_balance::text,'0'),COALESCE(p.credit_limit::text,'0'),COALESCE(p.credit_debt::text,'0')
				FROM cash_wallet_movements m
				JOIN accounts a ON a.id=m.account_id AND a.user_id=m.user_id
				LEFT JOIN account_products p ON p.id=m.product_id AND p.user_id=m.user_id
				WHERE m.user_id=$1
				  AND ($2::date IS NULL OR m.operation_date >= $2::date)
				  AND ($3::date IS NULL OR m.operation_date <= $3::date)
				  AND ($4::bigint=0 OR m.account_id=$4)
				ORDER BY m.operation_date,m.id
			`, userID, fromValue, toValue, accountFilter)
			if cashErr == nil {
				for cashRows.Next() {
					var date, title, kind, amount, bankName, externalKey, accountName, structure, currency, initialBalance, productName, productType, productInitial, creditLimit, creditDebt string
					var accountID, productID int64
					if scanErr := cashRows.Scan(&date, &title, &kind, &amount, &accountID, &productID, &bankName, &externalKey, &accountName, &structure, &currency, &initialBalance, &productName, &productType, &productInitial, &creditLimit, &creditDebt); scanErr != nil {
						cashRows.Close()
						writer.Flush()
						return
					}
					csvType := "cash_withdrawal"
					if kind == "deposit" {
						csvType = "cash_deposit"
					}
					_ = writer.Write([]string{date, safeCSVCell(title), csvType, amount, "0", "Cash", "", "", "", "", "", "", strconv.FormatInt(accountID, 10), "0", strconv.FormatInt(productID, 10), "0", "", safeCSVCell(bankName), safeCSVCell(externalKey), safeCSVCell(accountName), structure, currency, initialBalance, safeCSVCell(productName), productType, productInitial, creditLimit, creditDebt, "", "", "", "", "", "", "", "", "", "", "", cashInitialBalance, "", ""})
				}
				cashRows.Close()
			}
		}
		writer.Flush()
	case "/api/import/headers", "/api/import/preview", "/api/import/confirm":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			http.Error(w, `{"error":"Файл слишком большой или некорректный"}`, 400)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, `{"error":"Выберите CSV-файл"}`, 400)
			return
		}
		defer file.Close()
		if header.Size > 5<<20 {
			http.Error(w, `{"error":"Максимальный размер файла 5 МБ"}`, 400)
			return
		}
		data, err := io.ReadAll(io.LimitReader(file, (5<<20)+1))
		if err != nil || len(data) > 5<<20 {
			http.Error(w, `{"error":"Не удалось прочитать CSV-файл"}`, 400)
			return
		}
		headers, headerErr := parseCSVHeaders(data)
		if headerErr != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Ошибка CSV: " + headerErr.Error()})
			return
		}
		if r.URL.Path == "/api/import/headers" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"headers": headers, "suggestedMapping": csvSuggestedMapping(headers, header.Filename), "format": csvFormat(headers, header.Filename), "bank": detectCSVBank(headers, header.Filename),
			})
			return
		}
		mapping := map[string]string(nil)
		if raw := strings.TrimSpace(r.FormValue("mapping")); raw != "" {
			if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
				http.Error(w, `{"error":"Некорректная карта колонок"}`, 400)
				return
			}
		}
		items, skipped, err := parseImportCSVWithMappingStats(data, mapping)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Ошибка CSV: " + err.Error()})
			return
		}
		rawEditedRows := r.FormValue("rows")
		if len(rawEditedRows) > 5<<20 {
			http.Error(w, `{"error":"Изменённые строки CSV слишком велики"}`, http.StatusRequestEntityTooLarge)
			return
		}
		items, err = applyCSVRowEdits(items, rawEditedRows)
		if err != nil {
			http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
			return
		}
		// Identical repeated lines in a bank export are skipped instead of
		// invalidating the entire statement. Keep the first occurrence.
		var duplicateRows int
		items, duplicateRows = removeDuplicateCSVRows(items)
		skipped += duplicateRows
		// Create metadata first, then replay financial operations chronologically.
		// This keeps cash and bank balances consistent when both kinds of movement
		// are present in the same backup.
		sort.SliceStable(items, func(i, j int) bool {
			metadataI := items[i].Type == "account_snapshot" || items[i].Type == "cash_snapshot"
			metadataJ := items[j].Type == "account_snapshot" || items[j].Type == "cash_snapshot"
			if metadataI != metadataJ {
				return metadataI
			}
			dateI, _ := parseImportDate(items[i].Date)
			dateJ, _ := parseImportDate(items[j].Date)
			return dateI.Before(dateJ)
		})
		valid := 0
		for i := range items {
			row := &items[i]
			validateImportRow(row)
			if len(row.Errors) == 0 && row.Type != "cash_snapshot" {
				if err := resolveCSVAccountAndProduct(r.Context(), database, userID, row, false); err != nil {
					row.Errors = append(row.Errors, err.Error())
				}
			}
			if len(row.Errors) == 0 && row.AccountStructure == "savings" &&
				row.Type != "transfer" && row.Type != "account_snapshot" {
				row.Errors = append(row.Errors, "Накопительный счёт поддерживает только переводы между собственными счетами")
			}
			if len(row.Errors) == 0 && (row.Type == "transfer" || row.Type == "debt_payment" || row.Type == "exchange") {
				if err := resolveCSVTransferEndpoint(r.Context(), database, userID, row, false); err != nil {
					row.Errors = append(row.Errors, err.Error())
				}
				destinationStructure, destinationCurrency := row.TransferAccountStructure, row.TransferCurrency
				destinationAccountID := row.TransferAccountID
				if destinationAccountID > 0 {
					err := database.QueryRow(r.Context(), "SELECT structure_type,currency FROM accounts WHERE id=$1 AND user_id=$2", destinationAccountID, userID).Scan(&destinationStructure, &destinationCurrency)
					if err != nil {
						row.Errors = append(row.Errors, "Счёт получения не найден")
					}
				}
				if len(row.Errors) == 0 && destinationStructure == "savings" && row.Type != "transfer" {
					row.Errors = append(row.Errors, "Накопительный счёт поддерживает только переводы между собственными счетами")
				}
				if len(row.Errors) == 0 {
					if row.Type == "exchange" {
						if row.Currency != row.SourceCurrency || destinationCurrency != row.DestinationCurrency {
							row.Errors = append(row.Errors, "Валюты обмена не совпадают с валютами выбранных счетов")
						}
					} else if row.Currency != destinationCurrency {
						row.Errors = append(row.Errors, "Перевод между валютами должен выполняться через обмен валют")
					}
					if destinationStructure == "ordinary" {
						if destinationAccountID > 0 {
							var validProduct bool
							_ = database.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3)", row.TransferProductID, destinationAccountID, userID).Scan(&validProduct)
							if row.TransferProductID <= 0 || !validProduct {
								row.Errors = append(row.Errors, "Выберите продукт счёта получения")
							}
						} else if row.TransferProductName == "" {
							row.Errors = append(row.Errors, "Укажите продукт счёта получения")
						}
					} else if row.TransferProductID > 0 || row.TransferProductName != "" {
						row.Errors = append(row.Errors, "У счёта получения нет продуктов")
					}
					if row.Type == "transfer" && destinationAccountID > 0 && destinationAccountID == row.AccountID && (row.ProductID <= 0 || row.TransferProductID <= 0 || row.ProductID == row.TransferProductID) {
						row.Errors = append(row.Errors, "Для перевода внутри одного счёта выберите два разных продукта")
					}
				}
			}
			if len(row.Errors) == 0 && (row.Type == "cash_withdrawal" || row.Type == "cash_deposit") {
				if err := validateCSVCashMovementAccount(r.Context(), database, userID, row); err != nil {
					row.Errors = append(row.Errors, err.Error())
				}
			}
			if len(row.Errors) == 0 && row.Type == "cash_snapshot" {
				var exists bool
				if row.CashInitialBalance == "" || !accountAmountPattern.MatchString(row.CashInitialBalance) || strings.HasPrefix(row.CashInitialBalance, "-") {
					row.Errors = append(row.Errors, "Некорректный начальный остаток наличных")
				}
				if err := database.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM cash_wallets WHERE user_id=$1)", userID).Scan(&exists); err != nil {
					row.Errors = append(row.Errors, "Не удалось проверить кошелёк наличных")
				}
			}
			if len(row.Errors) == 0 && (row.Type == "cash_withdrawal" || row.Type == "cash_deposit") {
				date, _ := parseImportDate(row.Date)
				var duplicate bool
				if err := database.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cash_wallet_movements WHERE user_id=$1 AND operation_date=$2 AND lower(title)=lower($3) AND movement_type=$4 AND amount=$5::numeric AND account_id=$6 AND product_id IS NOT DISTINCT FROM NULLIF($7,0)::bigint)`, userID, date, row.Title, strings.TrimPrefix(row.Type, "cash_"), row.Amount, row.AccountID, row.ProductID).Scan(&duplicate); err != nil {
					row.Errors = append(row.Errors, "Не удалось проверить движения наличных")
				} else if duplicate {
					row.Errors = append(row.Errors, "Такое движение наличных уже существует")
				}
			}
			if len(row.Errors) == 0 && row.AccountID > 0 && row.Type != "cash_withdrawal" && row.Type != "cash_deposit" && row.Type != "cash_snapshot" && row.Type != "account_snapshot" {
				date, _ := parseImportDate(row.Date)
				var duplicate bool
				err := database.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM transactions WHERE user_id=$1 AND operation_date=$2 AND LOWER(title)=LOWER($3) AND operation_type=$4 AND amount=$5::numeric AND LOWER(category)=LOWER($6) AND account_id=$7 AND product_id IS NOT DISTINCT FROM NULLIF($8,0)::bigint AND COALESCE(transfer_account_id,0)=$9 AND transfer_product_id IS NOT DISTINCT FROM NULLIF($10,0)::bigint AND comment=$11 AND bank_fee=$12::numeric AND source_amount IS NOT DISTINCT FROM NULLIF($13,'')::numeric AND destination_amount IS NOT DISTINCT FROM NULLIF($14,'')::numeric AND exchange_rate IS NOT DISTINCT FROM NULLIF($15,'')::numeric AND source_currency IS NOT DISTINCT FROM NULLIF($16,'') AND destination_currency IS NOT DISTINCT FROM NULLIF($17,'') AND exchange_rate_date IS NOT DISTINCT FROM NULLIF($18,'')::date AND exchange_source_rate_rub IS NOT DISTINCT FROM NULLIF($19,'')::numeric AND exchange_destination_rate_rub IS NOT DISTINCT FROM NULLIF($20,'')::numeric)`, userID, date, row.Title, row.Type, row.Amount, row.Category, row.AccountID, row.ProductID, row.TransferAccountID, row.TransferProductID, row.Comment, row.BankFee, row.SourceAmount, row.DestinationAmount, row.ExchangeRate, row.SourceCurrency, row.DestinationCurrency, row.ExchangeRateDate, row.ExchangeSourceRateRUB, row.ExchangeDestinationRateRUB).Scan(&duplicate)
				if err != nil {
					row.Errors = append(row.Errors, "Не удалось проверить дубликаты")
				} else if duplicate {
					row.Errors = append(row.Errors, "Такая операция уже существует")
				}
			}
			if len(row.Errors) == 0 {
				valid++
			}
		}
		if r.URL.Path == "/api/import/preview" {
			_ = json.NewEncoder(w).Encode(map[string]any{"rows": items, "valid": valid, "invalid": len(items) - valid, "skipped": skipped})
			return
		}
		if valid != len(items) || len(items) == 0 {
			http.Error(w, `{"error":"Импорт отменён: исправьте ошибки в предварительном просмотре"}`, 400)
			return
		}
		sum := sha256.Sum256(data)
		fileKey := hex.EncodeToString(sum[:])
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать импорт"}`, 500)
			return
		}
		defer tx.Rollback(r.Context())
		imported := 0
		metadataImported := 0
		for i, item := range items {
			if item.Type == "cash_snapshot" {
				_, err := tx.Exec(r.Context(), "INSERT INTO cash_wallets(user_id,initial_balance) VALUES($1,$2::numeric) ON CONFLICT(user_id) DO UPDATE SET initial_balance=EXCLUDED.initial_balance WHERE cash_wallets.initial_balance=0 AND NOT EXISTS(SELECT 1 FROM cash_wallet_movements WHERE user_id=$1)", userID, item.CashInitialBalance)
				if err != nil {
					http.Error(w, `{"error":"Не удалось импортировать начальный остаток наличных"}`, 500)
					return
				}
				metadataImported++
				continue
			}
			if item.Type == "account_snapshot" {
				if err := resolveCSVAccountAndProduct(r.Context(), tx, userID, &item, true); err != nil {
					http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusConflict)
					return
				}
				metadataImported++
				continue
			}
			if item.Type != "cash_snapshot" {
				if err := resolveCSVAccountAndProduct(r.Context(), tx, userID, &item, true); err != nil {
					http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusConflict)
					return
				}
				if err := resolveCSVTransferEndpoint(r.Context(), tx, userID, &item, true); err != nil {
					http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusConflict)
					return
				}
			}
			date, _ := parseImportDate(item.Date)
			key := "csv:" + fileKey[:40] + ":" + strconv.Itoa(i)
			if item.Type == "cash_withdrawal" || item.Type == "cash_deposit" {
				if err := validateCSVCashMovementAccount(r.Context(), tx, userID, &item); err != nil {
					http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusConflict)
					return
				}
				_, err := tx.Exec(r.Context(), "INSERT INTO cash_wallets(user_id,initial_balance) VALUES($1,$2::numeric) ON CONFLICT(user_id) DO NOTHING", userID, item.CashInitialBalance)
				if err != nil {
					http.Error(w, `{"error":"Не удалось открыть кошелёк наличных"}`, 500)
					return
				}
				var lockedWalletID int64
				if err := tx.QueryRow(r.Context(), "SELECT user_id FROM cash_wallets WHERE user_id=$1 FOR UPDATE", userID).Scan(&lockedWalletID); err != nil {
					http.Error(w, `{"error":"Не удалось заблокировать кошелёк наличных"}`, 500)
					return
				}
				var walletBalance string
				err = tx.QueryRow(r.Context(), `SELECT (w.initial_balance+COALESCE(SUM(CASE WHEN m.movement_type='withdrawal' THEN m.amount WHEN m.movement_type='deposit' THEN -m.amount ELSE 0 END),0))::text FROM cash_wallets w LEFT JOIN cash_wallet_movements m ON m.user_id=w.user_id WHERE w.user_id=$1 GROUP BY w.user_id,w.initial_balance`, userID).Scan(&walletBalance)
				if err != nil {
					http.Error(w, `{"error":"Не удалось проверить наличные"}`, 500)
					return
				}
				if item.Type == "cash_deposit" {
					var enough bool
					if err := tx.QueryRow(r.Context(), "SELECT $1::numeric >= $2::numeric", walletBalance, item.Amount).Scan(&enough); err != nil || !enough {
						http.Error(w, `{"error":"Недостаточно наличных для внесения на счёт"}`, 409)
						return
					}
				} else {
					var available string
					if item.ProductID > 0 {
						err = tx.QueryRow(r.Context(), `SELECT (p.initial_balance+COALESCE((SELECT SUM(CASE WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount WHEN t.operation_type='expense' AND t.product_id=p.id THEN -t.amount WHEN t.operation_type='debt_payment' AND t.product_id=p.id THEN -t.amount WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)+COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0))::text FROM account_products p WHERE p.id=$1 AND p.user_id=$2`, item.ProductID, userID).Scan(&available)
					} else {
						err = tx.QueryRow(r.Context(), `SELECT (a.initial_balance+COALESCE((SELECT SUM(CASE WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount WHEN t.operation_type='expense' AND t.account_id=a.id THEN -t.amount WHEN t.operation_type='debt_payment' AND t.account_id=a.id THEN -t.amount WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)+COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0))::text FROM accounts a WHERE a.id=$1 AND a.user_id=$2`, item.AccountID, userID).Scan(&available)
					}
					var enough bool
					if err != nil || tx.QueryRow(r.Context(), "SELECT $1::numeric >= $2::numeric", available, item.Amount).Scan(&enough) != nil || !enough {
						http.Error(w, `{"error":"Недостаточно средств на счёте для снятия наличных"}`, 409)
						return
					}
				}
				var productArg any
				if item.ProductID > 0 {
					productArg = item.ProductID
				}
				movementType := strings.TrimPrefix(item.Type, "cash_")
				_, err = tx.Exec(r.Context(), `INSERT INTO cash_wallet_movements(user_id,account_id,product_id,movement_type,amount,operation_date,title,idempotency_key) VALUES($1,$2,$3,$4,$5::numeric,$6,$7,$8)`, userID, item.AccountID, productArg, movementType, item.Amount, date, item.Title, key)
				if err != nil {
					http.Error(w, `{"error":"Не удалось импортировать движение наличных"}`, 409)
					return
				}
				imported++
				continue
			}
			var productID, transferProductID *int64
			if item.ProductID > 0 {
				productID = &item.ProductID
			}
			if item.TransferProductID > 0 {
				transferProductID = &item.TransferProductID
			}
			var destinationAccountID *int64
			if item.Type == "transfer" || item.Type == "debt_payment" || item.Type == "exchange" {
				destinationAccountID = &item.TransferAccountID
			}
			if message := validateTransactionEndpoints(r.Context(), tx, userID, item.AccountID, productID, destinationAccountID, transferProductID, item.Type, item.Amount, item.BankFee); message != "" {
				http.Error(w, `{"error":"`+message+`"}`, 400)
				return
			}
			if message := validateProductOperationType(r.Context(), tx, userID, item.Type, productID, transferProductID); message != "" {
				http.Error(w, `{"error":"`+message+`"}`, 400)
				return
			}
			// Imported statements may start mid-history and omit the opening
			// balance, so do not reject historical debit expenses or transfers
			// merely because the imported ledger temporarily goes below zero.
			if item.Type == "expense" && productID != nil {
				var isCreditCard bool
				if err := tx.QueryRow(r.Context(), "SELECT product_type='credit_card' FROM account_products WHERE id=$1 AND user_id=$2", *productID, userID).Scan(&isCreditCard); err != nil {
					http.Error(w, `{"error":"Не удалось определить тип банковского продукта"}`, 500)
					return
				}
				if isCreditCard {
					if err := ensureCreditLimit(r.Context(), tx, userID, *productID, item.Amount, 0); err != nil {
						http.Error(w, `{"error":"Покупка превышает доступный кредитный лимит"}`, 409)
						return
					}
				}
			}
			if item.Type == "debt_payment" {
				if transferProductID == nil {
					http.Error(w, `{"error":"Для погашения долга выберите кредитный продукт"}`, 400)
					return
				}
				if err := validateDebtPayment(r.Context(), tx, userID, item.AccountID, productID, *transferProductID, item.Amount, 0); err != nil {
					http.Error(w, `{"error":"Недостаточно средств или задолженности для погашения"}`, 409)
					return
				}
			}
			if item.Type == "exchange" {
				if err := validateExchangeSourceBalance(r.Context(), tx, userID, item.AccountID, productID, item.Amount, "0", 0); err != nil {
					http.Error(w, `{"error":"Недостаточно средств на исходном счёте обмена"}`, 409)
					return
				}
			}
			tag, err := tx.Exec(r.Context(), `INSERT INTO transactions(
				user_id,account_id,transfer_account_id,product_id,transfer_product_id,title,operation_type,amount,bank_fee,
				source_amount,destination_amount,exchange_rate,source_currency,destination_currency,exchange_rate_date,
				exchange_source_rate_rub,exchange_destination_rate_rub,category,operation_date,comment,idempotency_key
			) VALUES(
				$1,$2,NULLIF($3,0),$4,$5,$6,$7,$8::numeric,$9::numeric,
				NULLIF($10,'')::numeric,NULLIF($11,'')::numeric,NULLIF($12,'')::numeric,
				NULLIF($13,''),NULLIF($14,''),NULLIF($15,'')::date,
				NULLIF($16,'')::numeric,NULLIF($17,'')::numeric,$18,$19,$20,$21
			) ON CONFLICT(user_id,idempotency_key) DO NOTHING`,
				userID, item.AccountID, item.TransferAccountID, productID, transferProductID, item.Title, item.Type,
				item.Amount, item.BankFee, item.SourceAmount, item.DestinationAmount, item.ExchangeRate,
				item.SourceCurrency, item.DestinationCurrency, item.ExchangeRateDate, item.ExchangeSourceRateRUB, item.ExchangeDestinationRateRUB, item.Category, date, item.Comment, key)
			if err != nil {
				http.Error(w, `{"error":"Не удалось импортировать строки"}`, 500)
				return
			}
			imported += int(tag.RowsAffected())
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить импорт"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]int{"imported": imported, "metadataImported": metadataImported, "duplicates": len(items) - imported - metadataImported, "skipped": skipped})
	default:
		http.NotFound(w, r)
	}
}

func parseIntDefault(v string) int64 {
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func parseOptionalDate(v string) (any, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	d, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func safeCSVCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func normalizeCSVAmount(value string) string {
	parts := strings.SplitN(value, ".", 2)
	whole := strings.TrimLeft(parts[0], "0")
	if whole == "" {
		whole = "0"
	}
	if len(parts) == 1 {
		return whole
	}
	fraction := strings.TrimRight(parts[1], "0")
	if fraction == "" {
		return whole
	}
	return whole + "." + fraction
}
