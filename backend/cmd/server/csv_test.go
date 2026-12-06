package main

import (
	"strings"
	"testing"
)

func TestRemoveDuplicateCSVRowsSkipsOnlyRepeatedLines(t *testing.T) {
	rows := []importCSVRow{
		{Date: "2026-12-01", Title: "Coffee", Type: "expense", Amount: "150.00", Category: "Food", AccountID: 1},
		{Date: "2026-12-01", Title: "Coffee", Type: "expense", Amount: "150.00", Category: "Food", AccountID: 1},
		{Date: "2026-12-01", Title: "Coffee", Type: "expense", Amount: "151.00", Category: "Food", AccountID: 1},
	}
	filtered, skipped := removeDuplicateCSVRows(rows)
	if skipped != 1 || len(filtered) != 2 {
		t.Fatalf("removeDuplicateCSVRows() = %d rows, %d skipped; want 2 rows, 1 skipped", len(filtered), skipped)
	}
	if filtered[1].Amount != "151.00" {
		t.Fatalf("distinct transaction was removed: %#v", filtered[1])
	}
}

func TestParseImportCSV(t *testing.T) {
	data := []byte("date,title,type,amount,category,accountId,transferAccountId,comment\n2026-11-24,Salary,income,1200.50,Work,7,0,Monthly salary\n")
	rows, err := parseImportCSV(data)
	if err != nil {
		t.Fatalf("parseImportCSV returned error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one row, got %d", len(rows))
	}
	if rows[0].Title != "Salary" || rows[0].AccountID != 7 || rows[0].Amount != "1200.50" {
		t.Fatalf("unexpected parsed row: %#v", rows[0])
	}
}

func TestDetectPopularRussianBanksFromStatementFilename(t *testing.T) {
	tests := []struct{ filename, want string }{
		{"sberbank_statement.csv", "СберБанк"}, {"vtb_operations.csv", "ВТБ"},
		{"tbank_statement.csv", "Т-Банк"}, {"tinkoff_statement.csv", "Т-Банк"},
		{"alfa-bank.csv", "Альфа-Банк"}, {"psb_statement.csv", "ПСБ"},
		{"promsvyazbank.csv", "ПСБ"}, {"gazprombank.csv", "Газпромбанк"},
		{"rshb.csv", "Россельхозбанк"}, {"sovcombank.csv", "Совкомбанк"},
		{"postbank.csv", "Почта Банк"}, {"otpbank.csv", "ОТП Банк"},
		{"uralsib.csv", "Уралсиб"}, {"raiffeisen.csv", "Райффайзенбанк"},
		{"renaissance.csv", "Ренессанс Банк"}, {"ozon_bank.csv", "OZON Банк"},
		{"yandex_bank.csv", "Яндекс Банк"},
	}
	for _, test := range tests {
		if got := detectCSVBank([]string{"Дата операции", "Описание операции", "Сумма операции"}, test.filename); got != test.want {
			t.Errorf("detectCSVBank(%q) = %q, want %q", test.filename, got, test.want)
		}
	}
}
func TestCanonicalRussianBankNamesAndLegacyAliases(t *testing.T) {
	tests := map[string]string{
		"СберБанк": "СберБанк", "Сбербанк России": "СберБанк", "sberbank": "СберБанк",
		"Т-Банк": "Т-Банк", "Тинькофф Банк": "Т-Банк", "ВТБ": "ВТБ", "ВТБ Банк": "ВТБ",
		"Альфа": "Альфа-Банк", "Промсвязьбанк": "ПСБ", "ПСБ": "ПСБ",
		"ОЗОН Банк": "OZON Банк", "OZON": "OZON Банк",
	}
	for input, want := range tests {
		if got := canonicalRussianBankName(input); got != want {
			t.Errorf("canonicalRussianBankName(%q) = %q, want %q", input, got, want)
		}
	}
	if got := len(canonicalRussianBanks); got != 15 {
		t.Fatalf("canonical bank list has %d entries, want 15", got)
	}
	for _, bank := range canonicalRussianBanks {
		if canonicalRussianBankName(bank) != bank {
			t.Errorf("canonical bank %q does not round-trip", bank)
		}
	}
}
func TestPopularBankProfileBuildsAutomaticAccountMetadata(t *testing.T) {
	headers := []string{"Дата операции", "Описание операции", "Сумма операции"}
	mapping := csvSuggestedMapping(headers, "sberbank_statement.csv")
	rows, err := parseImportCSVWithMapping([]byte("Дата операции;Описание операции;Сумма операции\n24.11.2026;Покупка;-125,00\n"), mapping)
	if err != nil {
		t.Fatalf("bank profile parsing failed: %v", err)
	}
	if len(rows) != 1 || rows[0].BankName != "СберБанк" || rows[0].AccountName != "Основной счёт" ||
		rows[0].Currency != "RUB" || rows[0].AccountStructure != "ordinary" ||
		rows[0].ProductName != "Основная карта" || rows[0].ProductType != "debit_card" {
		t.Fatalf("bank profile did not build account metadata: %#v", rows)
	}
}

func TestParseImportCSVAutomaticallyMapsCommonRussianBankColumns(t *testing.T) {
	data := []byte("Дата операции;Описание операции;Сумма операции;Валюта;\n" +
		"24.11.2026 10:30;Покупка в магазине;-250,50;RUB;\n" +
		"25.11.2026 11:00;Зачисление зарплаты;125000,00;RUB;\n")
	rows, err := parseImportCSV(data)
	if err != nil {
		t.Fatalf("automatic bank CSV mapping failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].Type != "expense" || rows[0].Amount != "250.50" || rows[0].Category != "Без категории" {
		t.Fatalf("unexpected expense row: %#v", rows[0])
	}
	if rows[1].Type != "income" || rows[1].Amount != "125000.00" || rows[1].Category != "Без категории" {
		t.Fatalf("unexpected income row: %#v", rows[1])
	}
}

func TestParseImportCSVDefaultsMissingCategory(t *testing.T) {
	rows, err := parseImportCSV([]byte("date,title,type,amount\n"))
	if err != nil {
		t.Fatalf("missing category should be inferred safely: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected no data rows, got %d", len(rows))
	}
}

func TestValidateImportRow(t *testing.T) {
	valid := importCSVRow{Date: "2026-11-24", Title: "Coffee", Type: "expense", Amount: "250.00", Category: "Food", AccountID: 3, Errors: []string{}}
	validateImportRow(&valid)
	if len(valid.Errors) != 0 {
		t.Fatalf("valid row produced errors: %v", valid.Errors)
	}

	invalid := importCSVRow{Date: "24.11.2026", Title: "", Type: "transfer", Amount: "-1", Category: "", AccountID: 0, TransferAccountID: 0, Errors: []string{}}
	validateImportRow(&invalid)
	if len(invalid.Errors) < 5 {
		t.Fatalf("expected validation errors, got %v", invalid.Errors)
	}
}

func TestCSVRowFingerprintIncludesFinancialAndEndpointMetadata(t *testing.T) {
	base := importCSVRow{
		Date: "2026-11-24", Title: "Transfer", Type: "exchange", Amount: "100",
		BankFee: "5", SourceAmount: "100", DestinationAmount: "95", ExchangeRate: "1",
		SourceCurrency: "RUB", DestinationCurrency: "USD", ExchangeRateDate: "2026-11-23",
		Category: "Exchange", AccountID: 1, TransferAccountID: 2, ProductID: 3, TransferProductID: 4,
		BankName: "Bank A", ExternalAccountKey: "source-key", AccountName: "Main",
		AccountStructure: "ordinary", Currency: "RUB", InitialBalance: "1000",
		ProductName: "Debit", ProductType: "debit_card", ProductInitialBalance: "1000",
		CreditLimit: "0", CreditDebt: "0", CashInitialBalance: "20",
		TransferBankName: "Bank B", TransferExternalAccountKey: "destination-key",
		TransferAccountName: "Foreign", TransferAccountStructure: "foreign", TransferCurrency: "USD",
		TransferInitialBalance: "50", TransferProductName: "Destination card",
		TransferProductType: "debit_card", TransferProductInitialBalance: "50",
		TransferCreditLimit: "0", TransferCreditDebt: "0", Comment: "test",
	}
	original := csvRowFingerprint(base)
	caseVariant := base
	caseVariant.Title = strings.ToUpper(base.Title)
	caseVariant.Category = strings.ToUpper(base.Category)
	caseVariant.BankName = strings.ToUpper(base.BankName)
	caseVariant.TransferAccountName = strings.ToUpper(base.TransferAccountName)
	if got := csvRowFingerprint(caseVariant); got != original {
		t.Fatal("case-only differences must not change CSV duplicate fingerprints")
	}
	base.Errors = []string{"preview-only diagnostic"}
	if got := csvRowFingerprint(base); got != original {
		t.Fatal("preview diagnostics must not affect duplicate fingerprints")
	}
	mutations := []struct {
		name string
		edit func(*importCSVRow)
	}{
		{"bank fee", func(row *importCSVRow) { row.BankFee = "6" }},
		{"destination amount", func(row *importCSVRow) { row.DestinationAmount = "94" }},
		{"exchange rate date", func(row *importCSVRow) { row.ExchangeRateDate = "2026-11-24" }},
		{"source opening balance", func(row *importCSVRow) { row.InitialBalance = "2000" }},
		{"destination account key", func(row *importCSVRow) { row.TransferExternalAccountKey = "other-key" }},
		{"destination credit limit", func(row *importCSVRow) { row.TransferCreditLimit = "5000" }},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := base
			changed.Errors = nil
			mutation.edit(&changed)
			if got := csvRowFingerprint(changed); got == original {
				t.Fatalf("%s was omitted from CSV duplicate fingerprint", mutation.name)
			}
		})
	}
}

func TestCSVRowFingerprintNormalizesDatesAndDecimals(t *testing.T) {
	base := importCSVRow{
		Date: "2026-11-24", Title: "Transfer", Type: "transfer", Amount: "100",
		BankFee: "5", Category: "Transfer", AccountID: 10, TransferAccountID: 11,
		ProductID: 20, Comment: "same operation",
	}
	variant := base
	variant.Date = "24.11.2026 18:30:00"
	variant.Amount = "100.00"
	variant.BankFee = "5.000"
	if csvRowFingerprint(variant) != csvRowFingerprint(base) {
		t.Fatal("equivalent date and decimal representations must have the same CSV fingerprint")
	}
}

func TestApplyCSVRowEditsValidatesPayloadAndClearsPreviewErrors(t *testing.T) {
	original := []importCSVRow{{Title: "Original", Amount: "10", Errors: []string{"old preview error"}}}
	edited, err := applyCSVRowEdits(original, `[{"title":"Corrected","amount":"12.50","errors":["untrusted client error"]}]`)
	if err != nil {
		t.Fatalf("applyCSVRowEdits returned error: %v", err)
	}
	if len(edited) != 1 || edited[0].Title != "Corrected" || edited[0].Amount != "12.50" || len(edited[0].Errors) != 0 {
		t.Fatalf("unexpected edited rows: %#v", edited)
	}
	if _, err := applyCSVRowEdits(original, `[{"title":"one"},{"title":"two"}]`); err == nil {
		t.Fatal("expected row-count mismatch to be rejected")
	}
	if _, err := applyCSVRowEdits(original, `not-json`); err == nil {
		t.Fatal("expected malformed JSON to be rejected")
	}
	unchanged, err := applyCSVRowEdits(original, " ")
	if err != nil || len(unchanged) != 1 || unchanged[0].Title != "Original" {
		t.Fatalf("empty edits should preserve parsed rows: %#v, %v", unchanged, err)
	}
}

func TestSafeCSVCell(t *testing.T) {
	cases := map[string]string{
		"=1+1":          "'=1+1",
		"  @SUM(A1:A2)": "'  @SUM(A1:A2)",
		"+cmd":          "'+cmd",
		"-cmd":          "'-cmd",
		"ordinary text": "ordinary text",
		"":              "",
	}
	for input, want := range cases {
		if got := safeCSVCell(input); got != want {
			t.Errorf("safeCSVCell(%q)=%q, want %q", input, got, want)
		}
	}
}

func TestParseImportCSVWithUTF8BOM(t *testing.T) {
	data := []byte("\uFEFFdate,title,type,amount,category,accountId,transferAccountId,comment\n2026-11-24,Salary,income,1200.50,Work,7,0,Monthly salary\n")
	rows, err := parseImportCSV(data)
	if err != nil {
		t.Fatalf("parseImportCSV rejected exported CSV with BOM: %v", err)
	}
	if len(rows) != 1 || rows[0].Title != "Salary" {
		t.Fatalf("unexpected parsed rows: %#v", rows)
	}
}

func TestParseImportCSVWithCustomColumnMapping(t *testing.T) {
	data := []byte("Дата операции,Описание,Вид,Сумма,Категория,Счёт,Заметка\n2026-11-24,Кофе,expense,250.00,Еда,7,Утренний кофе\n")
	mapping := map[string]string{"date": "Дата операции", "title": "Описание", "type": "Вид", "amount": "Сумма", "category": "Категория", "accountId": "Счёт", "comment": "Заметка"}
	rows, err := parseImportCSVWithMapping(data, mapping)
	if err != nil {
		t.Fatalf("custom mapping failed: %v", err)
	}
	if len(rows) != 1 || rows[0].Title != "Кофе" || rows[0].AccountID != 7 || rows[0].Comment != "Утренний кофе" {
		t.Fatalf("unexpected mapped row: %#v", rows)
	}
}

func TestCSVSuggestedMappingRussianHeaders(t *testing.T) {
	headers := []string{"Дата операции", "Описание", "Тип", "Сумма", "Категория", "Счёт", "Комментарий"}
	mapping := csvSuggestedMapping(headers)
	if mapping["date"] != "Дата операции" || mapping["title"] != "Описание" || mapping["accountId"] != "Счёт" || mapping["comment"] != "Комментарий" {
		t.Fatalf("unexpected suggested mapping: %#v", mapping)
	}
}

func TestParseImportCSVWithSemicolonDelimiter(t *testing.T) {
	data := []byte("Дата;Описание;Тип;Сумма;Категория;Счёт\n2026-11-24;Кофе;expense;250,00;Еда;7\n")
	rows, err := parseImportCSV(data)
	if err != nil {
		t.Fatalf("semicolon-delimited CSV failed: %v", err)
	}
	if len(rows) != 1 || rows[0].Title != "Кофе" || rows[0].Amount != "250.00" || rows[0].AccountID != 7 {
		t.Fatalf("unexpected semicolon-delimited row: %#v", rows)
	}
}

func TestParseImportCSVAllowsExactly5000Rows(t *testing.T) {
	var b strings.Builder
	b.WriteString("date,title,type,amount,category,accountId\n")
	row := "2026-11-24,Coffee,expense,2.50,Food,7\n"
	b.WriteString(strings.Repeat(row, 5000))
	rows, err := parseImportCSV([]byte(b.String()))
	if err != nil {
		t.Fatalf("expected 5000 rows to be accepted, got error: %v", err)
	}
	if len(rows) != 5000 {
		t.Fatalf("expected 5000 rows, got %d", len(rows))
	}
}

func TestParseImportCSVRejectsMoreThan5000Rows(t *testing.T) {
	var b strings.Builder
	b.WriteString("date,title,type,amount,category,accountId\n")
	row := "2026-11-24,Coffee,expense,2.50,Food,7\n"
	b.WriteString(strings.Repeat(row, 5001))
	if _, err := parseImportCSV([]byte(b.String())); err == nil {
		t.Fatal("expected files with more than 5000 rows to be rejected")
	}
}

func TestCSVSuggestedMappingDoesNotTreatAccountNameAsID(t *testing.T) {
	mapping := csvSuggestedMapping([]string{"date", "title", "type", "amount", "category", "accountName"})
	if _, ok := mapping["accountId"]; ok {
		t.Fatalf("accountName must not be auto-mapped to numeric accountId: %#v", mapping)
	}
}

func TestTinkoffCSVProfileAndAccountCurrencyAmounts(t *testing.T) {
	data := []byte("\uFEFFИмя счёта;Дата операции;Сумма операции;Валюта операции;Сумма в валюте счёта;Валюта счёта;Статус;Категория по-умолчанию;Описание;Сообщение;Учёт в аналитике\n" +
		"Black;17.03.2026 14:38:23;-1,00;USD;-86,15;RUB;Ок;Переводы;Между своими счетами;;Да\n" +
		"Black;18.03.2026 10:00:00;12,50;RUB;12,50;RUB;Ок;Пополнения;Пополнение;;Да\n" +
		"Black;19.03.2026 10:00:00;-5,00;RUB;-5,00;RUB;Ошибка;Покупки;Неуспешная операция;;Да\n" +
		"Black;20.03.2026 10:00:00;-7,00;RUB;-7,00;RUB;Ок;Переводы;Пополнение Кубышки;;Нет\n")
	headers, err := parseCSVHeaders(data)
	if err != nil {
		t.Fatalf("parseCSVHeaders failed: %v", err)
	}
	if !isTinkoffCSV(headers) || csvFormat(headers) != "tinkoff" {
		t.Fatalf("Tinkoff format was not detected: %#v", headers)
	}
	mapping := csvSuggestedMapping(headers)
	mapping["accountId"] = csvTinkoffAccountPrefix + "42"
	rows, skipped, err := parseImportCSVWithMappingStats(data, mapping)
	if err != nil {
		t.Fatalf("Tinkoff CSV parse failed: %v", err)
	}
	if skipped != 2 {
		t.Fatalf("expected failed-status and analytics-excluded rows to be skipped, got %d", skipped)
	}
	if len(rows) != 2 {
		t.Fatalf("expected two successful rows, got %d", len(rows))
	}
	if rows[0].Date != "17.03.2026 14:38:23" || rows[0].Amount != "86.15" || rows[0].Type != "expense" || rows[0].AccountID != 42 {
		t.Fatalf("unexpected converted USD operation: %#v", rows[0])
	}
	if rows[1].Date != "18.03.2026 10:00:00" || rows[1].Amount != "12.50" || rows[1].Type != "income" {
		t.Fatalf("unexpected income operation: %#v", rows[1])
	}
	if rows[0].BankName != "Т-Банк" || rows[0].AccountName != "Black" || rows[0].Currency != "RUB" ||
		rows[0].AccountStructure != "ordinary" || rows[0].ExternalAccountKey != "Black|RUB" ||
		rows[0].ProductName != "Основная карта" || rows[0].ProductType != "debit_card" {
		t.Fatalf("Tinkoff account metadata was not detected: %#v", rows[0])
	}
}

func TestParseImportDateSupportsTinkoffDateTime(t *testing.T) {
	parsed, err := parseImportDate("24.11.2026 09:49:42")
	if err != nil {
		t.Fatalf("Tinkoff date parsing failed: %v", err)
	}
	if got := parsed.Format("2006-01-02"); got != "2026-11-24" {
		t.Fatalf("unexpected normalized date: %s", got)
	}
}

func TestGenericCSVMapsBankAccountAndProductMetadata(t *testing.T) {
	data := []byte("date,title,type,amount,category,bankName,accountName,accountType,currency,initialBalance,productName,productType,productInitialBalance\n" +
		"2026-11-24,Groceries,expense,250.00,Food,Example Bank,Main account,ordinary,RUB,1000.00,Debit card,debit_card,1000.00\n")
	rows, err := parseImportCSV(data)
	if err != nil {
		t.Fatalf("generic account metadata mapping failed: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one row, got %d", len(rows))
	}
	row := rows[0]
	if row.AccountID != 0 || row.BankName != "Example Bank" || row.AccountName != "Main account" ||
		row.AccountStructure != "ordinary" || row.Currency != "RUB" || row.InitialBalance != "1000.00" ||
		row.ProductName != "Debit card" || row.ProductType != "debit_card" || row.ProductInitialBalance != "1000.00" {
		t.Fatalf("unexpected imported account metadata: %#v", row)
	}
	validateImportRow(&row)
	if len(row.Errors) != 0 {
		t.Fatalf("metadata-backed row should be valid for automatic account creation: %v", row.Errors)
	}
}

func TestNormalizeImportedAccountStructure(t *testing.T) {
	tests := []struct {
		value, currency, want string
	}{
		{"", "USD", "foreign"},
		{"", "RUB", "ordinary"},
		{"накопительный счёт", "RUB", "savings"},
		{"foreign", "JPY", "foreign"},
		{"ordinary", "RUB", "ordinary"},
		{"unknown", "RUB", ""},
	}
	for _, test := range tests {
		if got := normalizeImportedAccountStructure(test.value, test.currency); got != test.want {
			t.Errorf("normalizeImportedAccountStructure(%q, %q) = %q, want %q", test.value, test.currency, got, test.want)
		}
	}
}

func TestCSVExchangeHistoryKeepsFeeAndRateSnapshot(t *testing.T) {
	data := []byte("date,title,type,amount,bankFee,category,accountId,transferAccountId,productId,transferProductId,sourceAmount,destinationAmount,exchangeRate,sourceCurrency,destinationCurrency,exchangeRateDate\n" +
		"2026-11-24,USD exchange,exchange,100,500,Exchange,2,1,0,10,100,7500,80.0000000000,USD,RUB,2026-11-23\n")
	rows, err := parseImportCSV(data)
	if err != nil {
		t.Fatalf("exchange CSV parse failed: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one exchange row, got %d", len(rows))
	}
	row := rows[0]
	validateImportRow(&row)
	if len(row.Errors) != 0 {
		t.Fatalf("valid exchange snapshot rejected: %v", row.Errors)
	}
	if row.BankFee != "500" || row.SourceAmount != "100" || row.DestinationAmount != "7500" ||
		row.ExchangeRate != "80.0000000000" || row.SourceCurrency != "USD" ||
		row.DestinationCurrency != "RUB" || row.ExchangeRateDate != "2026-11-23" {
		t.Fatalf("exchange snapshot was not preserved: %#v", row)
	}
}

func TestCSVExchangeRejectsInvalidJPYPrecisionAndRateMath(t *testing.T) {
	base := importCSVRow{
		Date: "2026-11-24", Title: "JPY exchange", Type: "exchange", Amount: "10.5",
		BankFee: "0", Category: "Exchange", AccountID: 1, TransferAccountID: 2,
		SourceAmount: "10.5", DestinationAmount: "800", ExchangeRate: "80",
		SourceCurrency: "JPY", DestinationCurrency: "RUB", ExchangeRateDate: "2026-11-24",
	}
	validateImportRow(&base)
	if len(base.Errors) == 0 {
		t.Fatal("fractional JPY source amount should be rejected")
	}
	incorrect := importCSVRow{
		Date: "2026-11-24", Title: "RUB exchange", Type: "exchange", Amount: "100000",
		BankFee: "500", Category: "Exchange", AccountID: 1, TransferAccountID: 2,
		SourceAmount: "100000", DestinationAmount: "1250", ExchangeRate: "80",
		SourceCurrency: "RUB", DestinationCurrency: "USD", ExchangeRateDate: "2026-11-24",
	}
	validateImportRow(&incorrect)
	if len(incorrect.Errors) == 0 {
		t.Fatal("destination amount inconsistent with fee and rate should be rejected")
	}
}
