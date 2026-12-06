package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionPayload struct {
	Title             string `json:"title"`
	Type              string `json:"type"`
	Amount            string `json:"amount"`
	BankFee           string `json:"bankFee"`
	Category          string `json:"category"`
	Date              string `json:"date"`
	AccountID         int64  `json:"accountId"`
	TransferAccountID int64  `json:"transferAccountId"`
	ProductID         int64  `json:"productId"`
	TransferProductID int64  `json:"transferProductId"`
	Comment           string `json:"comment"`
	IdempotencyKey    string `json:"idempotencyKey"`
}

type transactionResponse struct {
	ID                         int64     `json:"id"`
	Title                      string    `json:"title"`
	Type                       string    `json:"type"`
	Amount                     string    `json:"amount"`
	BankFee                    string    `json:"bankFee"`
	Category                   string    `json:"category"`
	Date                       string    `json:"date"`
	AccountID                  int64     `json:"accountId"`
	TransferAccountID          *int64    `json:"transferAccountId,omitempty"`
	ProductID                  *int64    `json:"productId,omitempty"`
	TransferProductID          *int64    `json:"transferProductId,omitempty"`
	Comment                    string    `json:"comment"`
	CreatedAt                  time.Time `json:"createdAt"`
	SourceAmount               string    `json:"sourceAmount,omitempty"`
	DestinationAmount          string    `json:"destinationAmount,omitempty"`
	ExchangeRate               string    `json:"exchangeRate,omitempty"`
	ExchangeSourceRateRUB      string    `json:"exchangeSourceRateRUB,omitempty"`
	ExchangeDestinationRateRUB string    `json:"exchangeDestinationRateRUB,omitempty"`
	SourceCurrency             string    `json:"sourceCurrency,omitempty"`
	DestinationCurrency        string    `json:"destinationCurrency,omitempty"`
	ExchangeRateDate           string    `json:"exchangeRateDate,omitempty"`
}

func scanTransaction(row interface{ Scan(...any) error }) (transactionResponse, error) {
	var item transactionResponse
	var transferID, productID, transferProductID pgtype.Int8
	var date time.Time
	err := row.Scan(&item.ID, &item.Title, &item.Type, &item.Amount, &item.BankFee, &item.Category, &date,
		&item.AccountID, &transferID, &productID, &transferProductID, &item.Comment, &item.CreatedAt, &item.SourceAmount, &item.DestinationAmount, &item.ExchangeRate, &item.ExchangeSourceRateRUB, &item.ExchangeDestinationRateRUB, &item.SourceCurrency, &item.DestinationCurrency, &item.ExchangeRateDate)
	item.Date = date.Format("2006-01-02")
	if transferID.Valid {
		value := transferID.Int64
		item.TransferAccountID = &value
	}
	if productID.Valid {
		value := productID.Int64
		item.ProductID = &value
	}
	if transferProductID.Valid {
		value := transferProductID.Int64
		item.TransferProductID = &value
	}
	return item, err
}

func validateTransactionPayload(input *transactionPayload) (time.Time, *int64, string) {
	input.Title = strings.TrimSpace(input.Title)
	input.Type = strings.TrimSpace(input.Type)
	input.Amount = strings.TrimSpace(input.Amount)
	input.BankFee = strings.TrimSpace(input.BankFee)
	if input.BankFee == "" {
		input.BankFee = "0"
	}
	input.Category = strings.TrimSpace(input.Category)
	input.Comment = strings.TrimSpace(input.Comment)
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	if input.Title == "" || len([]rune(input.Title)) > 160 {
		return time.Time{}, nil, "Название операции должно содержать от 1 до 160 символов"
	}
	if !accountAmountPattern.MatchString(input.Amount) || strings.HasPrefix(input.Amount, "-") || strings.Trim(input.Amount, "0.") == "" {
		return time.Time{}, nil, "Сумма должна быть положительным числом с точностью до двух знаков"
	}
	if !accountAmountPattern.MatchString(input.BankFee) || strings.HasPrefix(input.BankFee, "-") {
		return time.Time{}, nil, "Комиссия должна быть неотрицательной суммой в рублях"
	}
	if input.Type != "transfer" && input.Type != "exchange" && input.BankFee != "0" && input.BankFee != "0.0" && input.BankFee != "0.00" {
		return time.Time{}, nil, "Комиссия допустима только для перевода или обмена валют"
	}
	if input.Category == "" || len([]rune(input.Category)) > 80 || len([]rune(input.Comment)) > 1000 {
		return time.Time{}, nil, "Проверьте категорию и комментарий"
	}
	if input.AccountID <= 0 {
		return time.Time{}, nil, "Выберите счёт"
	}
	if input.ProductID < 0 || input.TransferProductID < 0 {
		return time.Time{}, nil, "Некорректный банковский продукт"
	}
	parsedDate, err := time.Parse("2006-01-02", input.Date)
	if err != nil {
		return time.Time{}, nil, "Укажите корректную дату операции"
	}
	var transferID *int64
	switch input.Type {
	case "income", "expense":
		if input.TransferAccountID != 0 || input.TransferProductID != 0 {
			return time.Time{}, nil, "Для дохода или расхода нельзя указывать второй счёт или продукт"
		}
	case "transfer", "exchange":
		if input.TransferAccountID <= 0 {
			return time.Time{}, nil, "Для перевода выберите счёт получения"
		}
		if input.TransferAccountID == input.AccountID && (input.ProductID <= 0 || input.TransferProductID <= 0 || input.ProductID == input.TransferProductID) {
			return time.Time{}, nil, "Для перевода внутри одного счёта выберите два разных продукта"
		}
		value := input.TransferAccountID
		transferID = &value
	case "debt_payment":
		if input.TransferAccountID <= 0 {
			return time.Time{}, nil, "Выберите кредитную карту для погашения"
		}
		value := input.TransferAccountID
		transferID = &value
	default:
		return time.Time{}, nil, "Неизвестный тип операции"
	}
	if input.IdempotencyKey != "" && len(input.IdempotencyKey) > 100 {
		return time.Time{}, nil, "Некорректный ключ операции"
	}
	return parsedDate, transferID, ""
}

func hasNonZeroFraction(value string) bool {
	parts := strings.Split(normalizeDecimal(value), ".")
	return len(parts) == 2 && strings.Trim(parts[1], "0") != ""
}

func lockTransactionAccountsInOrder(ctx context.Context, tx pgx.Tx, userID int64, accountIDs ...int64) error {
	sort.Slice(accountIDs, func(i, j int) bool { return accountIDs[i] < accountIDs[j] })
	var previous int64
	for _, accountID := range accountIDs {
		if accountID <= 0 || accountID == previous {
			continue
		}
		var lockedID int64
		if err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL FOR UPDATE", accountID, userID).Scan(&lockedID); err != nil {
			return err
		}
		previous = accountID
	}
	return nil
}

func savingsAccountOperationError(sourceStructure, destinationStructure, operationType string) string {
	if operationType != "transfer" && (sourceStructure == "savings" || destinationStructure == "savings") {
		return "Накопительный счёт поддерживает только переводы между собственными счетами"
	}
	return ""
}

func validateTransactionEndpoints(ctx context.Context, tx pgx.Tx, userID, sourceAccountID int64, sourceProductID *int64, destinationAccountID *int64, destinationProductID *int64, operationType, sourceAmount, bankFee string) string {
	// Lock both endpoints in ID order so opposite-direction transfers cannot
	// deadlock while acquiring their account rows.
	lockAccount := func(accountID int64) (string, string, error) {
		var structure, currency string
		err := tx.QueryRow(ctx, "SELECT structure_type, currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", accountID, userID).Scan(&structure, &currency)
		return structure, currency, err
	}
	var sourceStructure, sourceCurrency string
	var destinationStructure, destinationCurrency string
	if destinationAccountID == nil {
		var err error
		sourceStructure, sourceCurrency, err = lockAccount(sourceAccountID)
		if err != nil {
			return "Исходный счёт не найден"
		}
	} else if sourceAccountID == *destinationAccountID {
		var err error
		sourceStructure, sourceCurrency, err = lockAccount(sourceAccountID)
		if err != nil {
			return "Исходный счёт не найден"
		}
		destinationStructure, destinationCurrency = sourceStructure, sourceCurrency
	} else {
		firstID, secondID := sourceAccountID, *destinationAccountID
		sourceIsFirst := sourceAccountID < *destinationAccountID
		if firstID > secondID {
			firstID, secondID = secondID, firstID
		}
		firstStructure, firstCurrency, err := lockAccount(firstID)
		if err != nil {
			if sourceIsFirst {
				return "Исходный счёт не найден"
			}
			return "Счёт получения не найден"
		}
		secondStructure, secondCurrency, err := lockAccount(secondID)
		if err != nil {
			if sourceIsFirst {
				return "Счёт получения не найден"
			}
			return "Исходный счёт не найден"
		}
		if sourceIsFirst {
			sourceStructure, sourceCurrency = firstStructure, firstCurrency
			destinationStructure, destinationCurrency = secondStructure, secondCurrency
		} else {
			sourceStructure, sourceCurrency = secondStructure, secondCurrency
			destinationStructure, destinationCurrency = firstStructure, firstCurrency
		}
	}
	if sourceCurrency == "JPY" || destinationCurrency == "JPY" {
		return "Валюта JPY больше не поддерживается"
	}
	if sourceStructure == "ordinary" && sourceProductID == nil {
		return "Для операции по обычному счёту выберите банковский продукт"
	}
	if sourceStructure != "ordinary" && sourceProductID != nil {
		return "У накопительного и иностранного счёта нет банковских продуктов"
	}
	if message := savingsAccountOperationError(sourceStructure, destinationStructure, operationType); message != "" {
		return message
	}
	if destinationAccountID == nil {
		return ""
	}
	if operationType == "transfer" && sourceCurrency != "RUB" && strings.Trim(bankFee, "0.") != "" {
		return "Комиссия указывается в рублях. Для перевода из иностранной валюты используйте обмен валют."
	}
	if operationType == "exchange" {
		if sourceCurrency == destinationCurrency {
			return "Для обмена выберите счета в разных валютах"
		}
		if !supportedExchangeUnit(sourceCurrency) || !supportedExchangeUnit(destinationCurrency) {
			return "Обмен поддерживается только между RUB, USD, EUR и CNY"
		}
	} else if sourceCurrency != destinationCurrency {
		return "Перевод между разными валютами требует операции обмена валют"
	}
	if destinationStructure == "ordinary" && destinationProductID == nil {
		return "Для обычного счёта получения выберите банковский продукт"
	}
	if destinationStructure != "ordinary" && destinationProductID != nil {
		return "У накопительного и иностранного счёта нет банковских продуктов"
	}
	return ""
}

func validateExchangeSourceBalance(ctx context.Context, tx pgx.Tx, userID, accountID int64, productID *int64, amount, additionalFee string, excludeTransactionID int64) error {
	var structureType string
	if err := tx.QueryRow(ctx, "SELECT structure_type FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", accountID, userID).Scan(&structureType); err != nil {
		return fmt.Errorf("исходный счёт не найден")
	}
	var available bool
	if structureType == "ordinary" {
		if productID == nil {
			return fmt.Errorf("выберите продукт списания")
		}
		var lockedProductID int64
		if err := tx.QueryRow(ctx, "SELECT id FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND deleted_at IS NULL FOR UPDATE", *productID, accountID, userID).Scan(&lockedProductID); err != nil {
			return fmt.Errorf("исходный продукт не найден")
		}
		err := tx.QueryRow(ctx, `
			SELECT p.product_type='debit_card' AND
				(p.initial_balance + COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
					WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
					WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
					WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
					WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
					ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id) AND t.id<>$4),0)
				 + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0)) >= ($5::numeric + $6::numeric)
			FROM account_products p WHERE p.id=$1 AND p.account_id=$2 AND p.user_id=$3 AND p.deleted_at IS NULL
		`, *productID, accountID, userID, excludeTransactionID, amount, additionalFee).Scan(&available)
		if err != nil {
			return err
		}
	} else {
		err := tx.QueryRow(ctx, `
			SELECT (a.initial_balance + COALESCE((SELECT SUM(CASE
				WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
				WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
				WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
				WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
				WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
				WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
				ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id) AND t.id<>$3),0)
			 + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0)) >= ($4::numeric + $5::numeric)
			FROM accounts a WHERE a.id=$1 AND a.user_id=$2
		`, accountID, userID, excludeTransactionID, amount, additionalFee).Scan(&available)
		if err != nil {
			return err
		}
	}
	if !available {
		return fmt.Errorf("недостаточно средств на исходном счёте")
	}
	return nil
}

func prepareExchangeSnapshot(ctx context.Context, tx pgx.Tx, userID int64, sourceAccountID, destinationAccountID int64, amount, bankFee string) (string, string, string, string, string, string, string, string, error) {
	var sourceCurrency, destinationCurrency string
	if err := tx.QueryRow(ctx, "SELECT currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", sourceAccountID, userID).Scan(&sourceCurrency); err != nil {
		return "", "", "", "", "", "", "", "", fmt.Errorf("не найден исходный счёт")
	}
	if err := tx.QueryRow(ctx, "SELECT currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", destinationAccountID, userID).Scan(&destinationCurrency); err != nil {
		return "", "", "", "", "", "", "", "", fmt.Errorf("не найден счёт получения")
	}
	snapshot, err := getCBRExchangeSnapshot(ctx, sourceCurrency, destinationCurrency)
	if err != nil {
		return "", "", "", "", "", "", "", "", err
	}
	destinationAmount, err := calculateExchangeDestinationWithRates(amount, bankFee, snapshot.SourceRateRUB, snapshot.DestinationRateRUB, sourceCurrency, destinationCurrency)
	if err != nil {
		return "", "", "", "", "", "", "", "", err
	}
	return amount, destinationAmount, snapshot.Rate, sourceCurrency, destinationCurrency, snapshot.RateDate,
		snapshot.SourceRateRUB, snapshot.DestinationRateRUB, nil
}

func validateProductOperationType(ctx context.Context, tx pgx.Tx, userID int64, operationType string, sourceProductID, destinationProductID *int64) string {
	if operationType != "transfer" && operationType != "exchange" && operationType != "income" {
		return ""
	}
	var invalid bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM account_products p
			WHERE p.user_id=$1 AND p.product_type='credit_card' AND p.deleted_at IS NULL
			  AND (($2::bigint IS NOT NULL AND p.id=$2) OR ($3::bigint IS NOT NULL AND p.id=$3))
			  AND ($4 IN ('transfer','exchange') OR ($4='income' AND p.id=$2))
		)
	`, userID, sourceProductID, destinationProductID, operationType).Scan(&invalid)
	if err != nil {
		return "Не удалось проверить тип банковского продукта"
	}
	if invalid {
		return "Переводы и обычные доходы нельзя проводить через кредитную карту. Для долга используйте погашение задолженности."
	}
	return ""
}

func validateDebtPayment(ctx context.Context, tx pgx.Tx, userID, sourceAccountID int64, sourceProductID *int64, destinationProductID int64, amount string, excludeTransactionID int64) error {
	var lockedAccountID int64
	if err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", sourceAccountID, userID).Scan(&lockedAccountID); err != nil {
		return fmt.Errorf("исходный счёт не найден")
	}
	if sourceProductID != nil {
		var lockedSourceProductID int64
		if err := tx.QueryRow(ctx, "SELECT id FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND deleted_at IS NULL FOR UPDATE", *sourceProductID, sourceAccountID, userID).Scan(&lockedSourceProductID); err != nil {
			return fmt.Errorf("исходный продукт не найден")
		}
	}
	var lockedTargetProductID int64
	if err := tx.QueryRow(ctx, "SELECT id FROM account_products WHERE id=$1 AND user_id=$2 AND product_type='credit_card' AND deleted_at IS NULL FOR UPDATE", destinationProductID, userID).Scan(&lockedTargetProductID); err != nil {
		return fmt.Errorf("кредитная карта не найдена")
	}
	var valid bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM accounts source_account
			JOIN account_products target ON target.id=$3 AND target.user_id=$4
			LEFT JOIN account_products source_product ON source_product.id=$2 AND source_product.account_id=source_account.id AND source_product.user_id=source_account.user_id
			WHERE source_account.id=$1 AND source_account.user_id=$4 AND source_account.currency='RUB'
			  AND target.product_type='credit_card'
			  AND (
				(source_account.structure_type='ordinary' AND source_product.product_type='debit_card'
				 AND source_product.id<>target.id
				 AND source_product.initial_balance
				 + COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.product_id=source_product.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=source_product.id THEN -t.amount
					WHEN t.operation_type='exchange' AND t.product_id=source_product.id THEN -t.source_amount
					WHEN t.operation_type='transfer' AND t.product_id=source_product.id THEN -t.amount - t.bank_fee
					WHEN t.operation_type='exchange' AND t.transfer_product_id=source_product.id THEN t.destination_amount
					WHEN t.operation_type='transfer' AND t.transfer_product_id=source_product.id THEN t.amount
					ELSE 0 END) FROM transactions t
					WHERE t.user_id=source_product.user_id AND (t.product_id=source_product.id OR t.transfer_product_id=source_product.id) AND t.id<>$6),0)
				 + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=source_product.user_id AND m.product_id=source_product.id),0) >= $5::numeric)
				OR
				(source_account.structure_type='savings' AND $2::bigint IS NULL
				 AND source_account.initial_balance
				 + COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.account_id=source_account.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=source_account.id THEN -t.amount
					WHEN t.operation_type='exchange' AND t.account_id=source_account.id THEN -t.source_amount
					WHEN t.operation_type='transfer' AND t.account_id=source_account.id THEN -t.amount - t.bank_fee
					WHEN t.operation_type='exchange' AND t.transfer_account_id=source_account.id THEN t.destination_amount
					WHEN t.operation_type='transfer' AND t.transfer_account_id=source_account.id THEN t.amount
					ELSE 0 END) FROM transactions t
					WHERE t.user_id=source_account.user_id AND (t.account_id=source_account.id OR t.transfer_account_id=source_account.id) AND t.id<>$6),0)
				 + COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=source_account.user_id AND m.account_id=source_account.id),0) >= $5::numeric)
			  )
			  AND target.credit_debt + COALESCE((SELECT SUM(CASE
				WHEN t.operation_type='expense' AND t.product_id=target.id THEN t.amount
				WHEN t.operation_type='income' AND t.product_id=target.id THEN -t.amount
				WHEN t.operation_type='debt_payment' AND t.transfer_product_id=target.id THEN -t.amount
				ELSE 0 END) FROM transactions t
				WHERE t.user_id=target.user_id AND (t.product_id=target.id OR t.transfer_product_id=target.id) AND t.id<>$6),0) >= $5::numeric
		)
	`, sourceAccountID, sourceProductID, destinationProductID, userID, amount, excludeTransactionID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("Недостаточно средств, задолженность отсутствует или выбран неверный тип счёта/продукта")
	}
	return nil
}

func ensureCreditLimit(ctx context.Context, tx pgx.Tx, userID, productID int64, amount string, excludeTransactionID int64) error {
	var lockedProductID int64
	if err := tx.QueryRow(ctx, "SELECT id FROM account_products WHERE id=$1 AND user_id=$2 AND product_type='credit_card' AND deleted_at IS NULL FOR UPDATE", productID, userID).Scan(&lockedProductID); err != nil {
		return fmt.Errorf("кредитная карта не найдена")
	}
	var exceeds bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM account_products p
			WHERE p.id=$1 AND p.user_id=$2 AND p.product_type='credit_card' AND p.deleted_at IS NULL
			  AND p.credit_limit - p.credit_debt - COALESCE((
				SELECT SUM(CASE WHEN t.operation_type='expense' AND t.product_id=p.id THEN t.amount
				                WHEN t.operation_type='income' AND t.product_id=p.id THEN -t.amount
				                WHEN t.operation_type='debt_payment' AND t.transfer_product_id=p.id THEN -t.amount ELSE 0 END)
				FROM transactions t WHERE (t.product_id=p.id OR t.transfer_product_id=p.id) AND t.id<>$4
			  ),0) < $3::numeric
		)
	`, productID, userID, amount, excludeTransactionID).Scan(&exceeds)
	if err != nil {
		return err
	}
	if exceeds {
		return fmt.Errorf("Покупка превышает доступный кредитный лимит")
	}
	return nil
}

func incomingBalanceReplacementSafe(ctx context.Context, tx pgx.Tx, userID, accountID int64, productID *int64, transactionID int64, replacementAmount string) error {
	var lockedAccountID int64
	if err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL FOR UPDATE", accountID, userID).Scan(&lockedAccountID); err != nil {
		return fmt.Errorf("исходный счёт операции не найден")
	}
	if productID != nil {
		var lockedProductID int64
		if err := tx.QueryRow(ctx, "SELECT id FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND product_type='debit_card' AND deleted_at IS NULL FOR UPDATE", *productID, accountID, userID).Scan(&lockedProductID); err != nil {
			return fmt.Errorf("исходная дебетовая карта операции не найдена")
		}
		var safe bool
		err := tx.QueryRow(ctx, `
			WITH balances AS (
				SELECT
					p.initial_balance
					+ COALESCE((SELECT SUM(CASE
						WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
						WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
						WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
						WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
						WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
						WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
						ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id)),0)
					+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0) AS current_balance,
					p.initial_balance
					+ COALESCE((SELECT SUM(CASE
						WHEN t.operation_type='income' AND t.product_id=p.id THEN t.amount
						WHEN t.operation_type IN ('expense','debt_payment') AND t.product_id=p.id THEN -t.amount
						WHEN t.operation_type='transfer' AND t.product_id=p.id THEN -t.amount-t.bank_fee
						WHEN t.operation_type='transfer' AND t.transfer_product_id=p.id THEN t.amount
						WHEN t.operation_type='exchange' AND t.product_id=p.id THEN -t.source_amount
						WHEN t.operation_type='exchange' AND t.transfer_product_id=p.id THEN t.destination_amount
						ELSE 0 END) FROM transactions t WHERE t.user_id=p.user_id AND (t.product_id=p.id OR t.transfer_product_id=p.id) AND t.id<>$4),0)
					+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=p.user_id AND m.product_id=p.id),0)
					+ $5::numeric AS new_balance
				FROM account_products p
				WHERE p.id=$1 AND p.account_id=$2 AND p.user_id=$3 AND p.product_type='debit_card'
			)
			SELECT new_balance>=0 OR new_balance>=current_balance FROM balances
		`, *productID, accountID, userID, transactionID, replacementAmount).Scan(&safe)
		if err != nil || !safe {
			return fmt.Errorf("изменение операции приведёт к отрицательному остатку на дебетовой карте")
		}
		return nil
	}
	var safe bool
	err := tx.QueryRow(ctx, `
		WITH balances AS (
			SELECT
				a.initial_balance
				+ COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
					WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
					WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
					WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
					WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
					ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id)),0)
				+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0) AS current_balance,
				a.initial_balance
				+ COALESCE((SELECT SUM(CASE
					WHEN t.operation_type='income' AND t.account_id=a.id THEN t.amount
					WHEN t.operation_type IN ('expense','debt_payment') AND t.account_id=a.id THEN -t.amount
					WHEN t.operation_type='transfer' AND t.account_id=a.id THEN -t.amount-t.bank_fee
					WHEN t.operation_type='transfer' AND t.transfer_account_id=a.id THEN t.amount
					WHEN t.operation_type='exchange' AND t.account_id=a.id THEN -t.source_amount
					WHEN t.operation_type='exchange' AND t.transfer_account_id=a.id THEN t.destination_amount
					ELSE 0 END) FROM transactions t WHERE t.user_id=a.user_id AND (t.account_id=a.id OR t.transfer_account_id=a.id) AND t.id<>$3),0)
				+ COALESCE((SELECT SUM(CASE WHEN m.movement_type='deposit' THEN m.amount WHEN m.movement_type='withdrawal' THEN -m.amount ELSE 0 END) FROM cash_wallet_movements m WHERE m.user_id=a.user_id AND m.account_id=a.id),0)
				+ $4::numeric AS new_balance
			FROM accounts a WHERE a.id=$1 AND a.user_id=$2 AND a.deleted_at IS NULL AND a.structure_type<>'ordinary'
		)
		SELECT new_balance>=0 OR new_balance>=current_balance FROM balances
	`, accountID, userID, transactionID, replacementAmount).Scan(&safe)
	if err != nil || !safe {
		return fmt.Errorf("изменение операции приведёт к отрицательному остатку на счёте")
	}
	return nil
}

func validateDeletionBalance(ctx context.Context, tx pgx.Tx, userID, accountID int64, productID *int64, excludeTransactionID int64) error {
	if productID != nil {
		var isCreditCard bool
		if err := tx.QueryRow(ctx, "SELECT product_type='credit_card' FROM account_products WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL AND deleted_at IS NULL", *productID, userID).Scan(&isCreditCard); err != nil {
			return fmt.Errorf("банковский продукт не найден")
		}
		if isCreditCard {
			return ensureCreditLimit(ctx, tx, userID, *productID, "0", excludeTransactionID)
		}
	}
	return validateExchangeSourceBalance(ctx, tx, userID, accountID, productID, "0", "0", excludeTransactionID)
}

func transactionsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.URL.Path != "/api/transactions" {
		transactionItemHandler(w, r, database)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized)
		return
	}

	switch r.Method {
	case http.MethodGet:
		offset := 0
		if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {
			parsedOffset, parseErr := strconv.Atoi(rawOffset)
			if parseErr != nil || parsedOffset < 0 {
				http.Error(w, `{"error":"Invalid transaction offset"}`, http.StatusBadRequest)
				return
			}
			offset = parsedOffset
		}
		rows, err := database.Query(r.Context(), `
			SELECT id, title, operation_type, amount::text, bank_fee::text, category, operation_date,
			       account_id, transfer_account_id, product_id, transfer_product_id, comment, created_at, COALESCE(source_amount::text,''), COALESCE(destination_amount::text,''), COALESCE(exchange_rate::text,''), COALESCE(exchange_source_rate_rub::text,''), COALESCE(exchange_destination_rate_rub::text,''), COALESCE(source_currency,''), COALESCE(destination_currency,''), COALESCE(exchange_rate_date::text,'')
			FROM transactions WHERE user_id = $1
			ORDER BY operation_date DESC, id DESC LIMIT 500 OFFSET $2
		`, userID, offset)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить операции"}`, http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		items := make([]transactionResponse, 0)
		for rows.Next() {
			item, err := scanTransaction(rows)
			if err != nil {
				http.Error(w, `{"error":"Не удалось прочитать операции"}`, http.StatusInternalServerError)
				return
			}
			items = append(items, item)
		}
		if rows.Err() != nil {
			http.Error(w, `{"error":"Ошибка чтения операций"}`, http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(items)

	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		var input transactionPayload
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, http.StatusBadRequest)
			return
		}
		date, transferID, validationError := validateTransactionPayload(&input)
		if validationError != "" || input.IdempotencyKey == "" {
			if validationError == "" {
				validationError = "Отсутствует ключ идемпотентности"
			}
			http.Error(w, `{"error":"`+validationError+`"}`, http.StatusBadRequest)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать создание операции"}`, http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())
		var exists bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1 AND user_id = $2 AND status='active' AND deleted_at IS NULL)", input.AccountID, userID).Scan(&exists); err != nil || !exists {
			http.Error(w, `{"error":"Исходный счёт не найден"}`, http.StatusBadRequest)
			return
		}
		if transferID != nil {
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL)", *transferID, userID).Scan(&exists); err != nil || !exists {
				http.Error(w, `{"error":"Счёт получения не найден"}`, http.StatusBadRequest)
				return
			}
		}
		var productID, transferProductID *int64
		if input.ProductID > 0 {
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND deleted_at IS NULL)", input.ProductID, input.AccountID, userID).Scan(&exists); err != nil || !exists {
				http.Error(w, `{"error":"Продукт списания не найден в выбранном счёте"}`, http.StatusBadRequest)
				return
			}
			productID = &input.ProductID
		}
		if input.TransferProductID > 0 {
			if transferID == nil {
				http.Error(w, `{"error":"Продукт получения допустим только для перевода"}`, http.StatusBadRequest)
				return
			}
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND deleted_at IS NULL)", input.TransferProductID, *transferID, userID).Scan(&exists); err != nil || !exists {
				http.Error(w, `{"error":"Продукт получения не найден в выбранном счёте"}`, http.StatusBadRequest)
				return
			}
			transferProductID = &input.TransferProductID
		}
		var destinationAccountID *int64
		if transferID != nil {
			destinationAccountID = transferID
		}
		if message := validateTransactionEndpoints(r.Context(), tx, userID, input.AccountID, productID, destinationAccountID, transferProductID, input.Type, input.Amount, input.BankFee); message != "" {
			http.Error(w, `{"error":"`+message+`"}`, http.StatusBadRequest)
			return
		}
		if message := validateProductOperationType(r.Context(), tx, userID, input.Type, productID, transferProductID); message != "" {
			http.Error(w, `{"error":"`+message+`"}`, http.StatusBadRequest)
			return
		}
		var idempotencyAlreadyUsed bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM transactions WHERE user_id=$1 AND idempotency_key=$2)", userID, input.IdempotencyKey).Scan(&idempotencyAlreadyUsed); err != nil {
			http.Error(w, `{"error":"Не удалось проверить повтор операции"}`, http.StatusInternalServerError)
			return
		}
		if idempotencyAlreadyUsed {
			item, err := scanTransaction(tx.QueryRow(r.Context(), `
				SELECT id, title, operation_type, amount::text, bank_fee::text, category, operation_date,
				       account_id, transfer_account_id, product_id, transfer_product_id, comment, created_at,
				       COALESCE(source_amount::text,''), COALESCE(destination_amount::text,''), COALESCE(exchange_rate::text,''), COALESCE(exchange_source_rate_rub::text,''), COALESCE(exchange_destination_rate_rub::text,''),
				       COALESCE(source_currency,''), COALESCE(destination_currency,''), COALESCE(exchange_rate_date::text,'')
				FROM transactions WHERE user_id=$1 AND idempotency_key=$2
			`, userID, input.IdempotencyKey))
			if err != nil {
				http.Error(w, `{"error":"Не удалось получить ранее созданную операцию"}`, http.StatusInternalServerError)
				return
			}
			var samePayload bool
			if err := tx.QueryRow(r.Context(), `SELECT EXISTS (
				SELECT 1 FROM transactions
				WHERE id=$1 AND title=$2 AND operation_type=$3 AND amount=$4::numeric AND bank_fee=$5::numeric
				  AND category=$6 AND operation_date=$7::date AND account_id=$8
				  AND transfer_account_id IS NOT DISTINCT FROM $9::bigint
				  AND product_id IS NOT DISTINCT FROM $10::bigint
				  AND transfer_product_id IS NOT DISTINCT FROM $11::bigint AND comment=$12
			)`, item.ID, input.Title, input.Type, input.Amount, input.BankFee, input.Category, date,
				input.AccountID, transferID, productID, transferProductID, input.Comment).Scan(&samePayload); err != nil {
				http.Error(w, `{"error":"Не удалось проверить повтор операции"}`, http.StatusInternalServerError)
				return
			}
			if !samePayload {
				http.Error(w, `{"error":"Ключ идемпотентности уже использован для другой операции"}`, http.StatusConflict)
				return
			}
			if err := tx.Commit(r.Context()); err != nil {
				http.Error(w, `{"error":"Не удалось завершить повтор операции"}`, http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(item)
			return
		}

		if !idempotencyAlreadyUsed {
			if input.Type == "transfer" {
				if err := validateExchangeSourceBalance(r.Context(), tx, userID, input.AccountID, productID, input.Amount, input.BankFee, 0); err != nil {
					http.Error(w, `{"error":"Недостаточно средств на исходном счёте с учётом комиссии"}`, http.StatusConflict)
					return
				}
			}
			if input.Type == "expense" {
				isCreditCard := false
				if productID != nil {
					if err := tx.QueryRow(r.Context(), "SELECT product_type='credit_card' FROM account_products WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL AND deleted_at IS NULL", *productID, userID).Scan(&isCreditCard); err != nil {
						http.Error(w, `{"error":"Не удалось проверить банковский продукт"}`, http.StatusInternalServerError)
						return
					}
				}
				if !isCreditCard {
					if err := validateExchangeSourceBalance(r.Context(), tx, userID, input.AccountID, productID, input.Amount, "0", 0); err != nil {
						http.Error(w, `{"error":"Недостаточно средств на исходном счёте"}`, http.StatusConflict)
						return
					}
				}
			}
			if input.Type == "exchange" {
				if err := validateExchangeSourceBalance(r.Context(), tx, userID, input.AccountID, productID, input.Amount, "0", 0); err != nil {
					http.Error(w, `{"error":"Недостаточно средств на исходном счёте"}`, http.StatusConflict)
					return
				}
			}
			if input.Type == "debt_payment" {
				if transferProductID == nil {
					http.Error(w, `{"error":"Для погашения выберите кредитную карту"}`, http.StatusBadRequest)
					return
				}
				if err := validateDebtPayment(r.Context(), tx, userID, input.AccountID, productID, *transferProductID, input.Amount, 0); err != nil {
					http.Error(w, `{"error":"Недостаточно средств, задолженность отсутствует или выбран неверный тип продукта"}`, http.StatusConflict)
					return
				}
			}
			if input.Type == "expense" && productID != nil {
				var isCreditCard bool
				if err := tx.QueryRow(r.Context(), "SELECT product_type='credit_card' FROM account_products WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL AND deleted_at IS NULL", *productID, userID).Scan(&isCreditCard); err != nil {
					http.Error(w, `{"error":"Не удалось проверить банковский продукт"}`, http.StatusInternalServerError)
					return
				}
				if isCreditCard {
					if err := ensureCreditLimit(r.Context(), tx, userID, *productID, input.Amount, 0); err != nil {
						if strings.Contains(err.Error(), "доступный кредитный лимит") {
							http.Error(w, `{"error":"Покупка превышает доступный кредитный лимит"}`, http.StatusConflict)
						} else {
							http.Error(w, `{"error":"Не удалось проверить кредитный лимит"}`, http.StatusInternalServerError)
						}
						return
					}
				}
			}

		}
		var sourceAmount, destinationAmount, exchangeRate, exchangeSourceRateRUB, exchangeDestinationRateRUB, sourceCurrency, destinationCurrency, exchangeRateDate any
		if input.Type == "exchange" && !idempotencyAlreadyUsed {
			src, dst, rate, srcCurrency, dstCurrency, rateDate, sourceRateRUB, destinationRateRUB, exchangeErr := prepareExchangeSnapshot(r.Context(), tx, userID, input.AccountID, *transferID, input.Amount, input.BankFee)
			if exchangeErr != nil {
				http.Error(w, `{"error":"Не удалось рассчитать обмен валюты"}`, http.StatusBadGateway)
				return
			}
			parsedRateDate, parseErr := time.Parse("2006-01-02", rateDate)
			if parseErr != nil {
				http.Error(w, `{"error":"Некорректная дата курса"}`, http.StatusInternalServerError)
				return
			}
			sourceAmount, destinationAmount, exchangeRate = src, dst, rate
			exchangeSourceRateRUB, exchangeDestinationRateRUB = sourceRateRUB, destinationRateRUB
			sourceCurrency, destinationCurrency, exchangeRateDate = srcCurrency, dstCurrency, parsedRateDate
		}

		item, err := scanTransaction(tx.QueryRow(r.Context(), `
			INSERT INTO transactions (user_id, account_id, transfer_account_id, product_id, transfer_product_id, title, operation_type, amount, bank_fee, category, operation_date, comment, idempotency_key, source_amount, destination_amount, exchange_rate, exchange_source_rate_rub, exchange_destination_rate_rub, source_currency, destination_currency, exchange_rate_date)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::numeric,$9::numeric,$10,$11,$12,$13,$14::numeric,$15::numeric,$16::numeric,$17::numeric,$18::numeric,$19,$20,$21::date)
			ON CONFLICT (user_id, idempotency_key) DO NOTHING
			RETURNING id, title, operation_type, amount::text, bank_fee::text, category, operation_date,
			          account_id, transfer_account_id, product_id, transfer_product_id, comment, created_at, COALESCE(source_amount::text,''), COALESCE(destination_amount::text,''), COALESCE(exchange_rate::text,''), COALESCE(exchange_source_rate_rub::text,''), COALESCE(exchange_destination_rate_rub::text,''), COALESCE(source_currency,''), COALESCE(destination_currency,''), COALESCE(exchange_rate_date::text,'')
		`, userID, input.AccountID, transferID, productID, transferProductID, input.Title, input.Type, input.Amount, input.BankFee, input.Category, date, input.Comment, input.IdempotencyKey, sourceAmount, destinationAmount, exchangeRate, exchangeSourceRateRUB, exchangeDestinationRateRUB, sourceCurrency, destinationCurrency, exchangeRateDate))
		created := true
		if err == pgx.ErrNoRows {
			created = false
			item, err = scanTransaction(tx.QueryRow(r.Context(), `
				SELECT id, title, operation_type, amount::text, bank_fee::text, category, operation_date,
				       account_id, transfer_account_id, product_id, transfer_product_id, comment, created_at, COALESCE(source_amount::text,''), COALESCE(destination_amount::text,''), COALESCE(exchange_rate::text,''), COALESCE(exchange_source_rate_rub::text,''), COALESCE(exchange_destination_rate_rub::text,''), COALESCE(source_currency,''), COALESCE(destination_currency,''), COALESCE(exchange_rate_date::text,'')
				FROM transactions WHERE user_id = $1 AND idempotency_key = $2
			`, userID, input.IdempotencyKey))
		}
		if err != nil {
			http.Error(w, `{"error":"Не удалось сохранить операцию"}`, http.StatusInternalServerError)
			return
		}
		if !created {
			var samePayload bool
			if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM transactions WHERE id=$1 AND title=$2 AND operation_type=$3 AND amount=$4::numeric AND bank_fee=$5::numeric AND category=$6 AND operation_date=$7::date AND account_id=$8 AND transfer_account_id IS NOT DISTINCT FROM $9::bigint AND product_id IS NOT DISTINCT FROM $10::bigint AND transfer_product_id IS NOT DISTINCT FROM $11::bigint AND comment=$12)`, item.ID, input.Title, input.Type, input.Amount, input.BankFee, input.Category, date, input.AccountID, transferID, productID, transferProductID, input.Comment).Scan(&samePayload); err != nil {
				http.Error(w, `{"error":"Не удалось проверить повтор операции"}`, http.StatusInternalServerError)
				return
			}
			if !samePayload {
				http.Error(w, `{"error":"Ключ идемпотентности уже использован для другой операции"}`, http.StatusConflict)
				return
			}
		}
		if created {
			_, _ = tx.Exec(r.Context(), "INSERT INTO notifications(user_id,notification_type,title,message,related_type,related_id) VALUES($1,'transaction','Операция добавлена', $2, 'transaction', $3)", userID, input.Title, item.ID)
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить создание операции"}`, http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(item)

	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
	}
}

func transactionItemHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, http.StatusUnauthorized)
		return
	}
	rawID := strings.TrimPrefix(r.URL.Path, "/api/transactions/")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 || strings.Contains(rawID, "/") {
		http.Error(w, `{"error":"Некорректный идентификатор операции"}`, http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodDelete:
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать удаление операции"}`, http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())
		var lockedID, sourceAccountID int64
		var destinationAccountID, sourceProductID, destinationProductID pgtype.Int8
		var operationType string
		if err := tx.QueryRow(r.Context(), "SELECT id,account_id,transfer_account_id,product_id,transfer_product_id,operation_type FROM transactions WHERE id=$1 AND user_id=$2 FOR UPDATE", id, userID).Scan(&lockedID, &sourceAccountID, &destinationAccountID, &sourceProductID, &destinationProductID, &operationType); err != nil {
			http.Error(w, `{"error":"Операция не найдена"}`, http.StatusNotFound)
			return
		}
		var linkedToDebt bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM debt_payments WHERE transaction_id = $1 AND user_id = $2) OR EXISTS (SELECT 1 FROM goal_entries WHERE transaction_id = $1 AND user_id = $2) OR EXISTS (SELECT 1 FROM family_goal_entries WHERE transaction_id = $1 AND author_user_id = $2)", id, userID).Scan(&linkedToDebt); err != nil {
			http.Error(w, `{"error":"Не удалось проверить связь с историей долга или цели"}`, http.StatusInternalServerError)
			return
		}
		if linkedToDebt {
			http.Error(w, `{"error":"Эта операция связана с историей долга или цели и защищена от отдельного изменения, чтобы не нарушить финансовые данные."}`, http.StatusConflict)
			return
		}
		var balanceErr error
		switch operationType {
		case "income":
			var productID *int64
			if sourceProductID.Valid {
				value := sourceProductID.Int64
				productID = &value
			}
			balanceErr = validateDeletionBalance(r.Context(), tx, userID, sourceAccountID, productID, id)
		case "transfer", "exchange":
			if destinationAccountID.Valid {
				var productID *int64
				if destinationProductID.Valid {
					value := destinationProductID.Int64
					productID = &value
				}
				balanceErr = validateDeletionBalance(r.Context(), tx, userID, destinationAccountID.Int64, productID, id)
			}
		case "debt_payment":
			if destinationProductID.Valid {
				balanceErr = ensureCreditLimit(r.Context(), tx, userID, destinationProductID.Int64, "0", id)
			}
		}
		if balanceErr != nil {
			http.Error(w, `{"error":"Нельзя удалить операцию: это приведёт к отрицательному остатку или превышению кредитного лимита"}`, http.StatusConflict)
			return
		}
		if _, err := tx.Exec(r.Context(), `UPDATE recurring_occurrences SET status='skipped',transaction_id=NULL WHERE transaction_id=$1 AND user_id=$2 AND status='confirmed'`, id, userID); err != nil {
			http.Error(w, `{"error":"Не удалось обновить историю регулярных операций"}`, http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM transactions WHERE id = $1 AND user_id = $2", id, userID); err != nil {
			http.Error(w, `{"error":"Не удалось удалить операцию"}`, http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить удаление операции"}`, http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})

	case http.MethodPatch:
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		var input transactionPayload
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, `{"error":"Некорректные данные"}`, http.StatusBadRequest)
			return
		}
		date, transferID, validationError := validateTransactionPayload(&input)
		if validationError != "" {
			http.Error(w, `{"error":"`+validationError+`"}`, http.StatusBadRequest)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось начать изменение операции"}`, http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(r.Context())
		var lockedID int64
		if err := tx.QueryRow(r.Context(), "SELECT id FROM transactions WHERE id = $1 AND user_id = $2 FOR UPDATE", id, userID).Scan(&lockedID); err != nil {
			http.Error(w, `{"error":"Операция не найдена"}`, http.StatusNotFound)
			return
		}
		var existingType, existingSourceCurrency, existingDestinationCurrency, existingRate, existingSourceRateRUB, existingDestinationRateRUB, existingRateDate, existingOperationDate string
		var existingSourceAccountID int64
		var existingDestinationAccountID, existingSourceProductID, existingDestinationProductID pgtype.Int8
		var existingAmount, existingDestinationAmount string
		if err := tx.QueryRow(r.Context(), `
			SELECT operation_type, COALESCE(source_currency,''), COALESCE(destination_currency,''),
			       COALESCE(exchange_rate::text,''), COALESCE(exchange_source_rate_rub::text,''), COALESCE(exchange_destination_rate_rub::text,''), COALESCE(exchange_rate_date::text,''), operation_date::text,
			       account_id, transfer_account_id, product_id, transfer_product_id,
			       amount::text, COALESCE(destination_amount::text,'')
			FROM transactions WHERE id=$1 AND user_id=$2
		`, id, userID).Scan(&existingType, &existingSourceCurrency, &existingDestinationCurrency, &existingRate, &existingSourceRateRUB, &existingDestinationRateRUB, &existingRateDate, &existingOperationDate,
			&existingSourceAccountID, &existingDestinationAccountID, &existingSourceProductID, &existingDestinationProductID,
			&existingAmount, &existingDestinationAmount); err != nil {
			http.Error(w, `{"error":"Не удалось прочитать текущую операцию"}`, http.StatusInternalServerError)
			return
		}

		accountIDsToLock := []int64{input.AccountID, existingSourceAccountID}
		if transferID != nil {
			accountIDsToLock = append(accountIDsToLock, *transferID)
		}
		if existingDestinationAccountID.Valid {
			accountIDsToLock = append(accountIDsToLock, existingDestinationAccountID.Int64)
		}
		if err := lockTransactionAccountsInOrder(r.Context(), tx, userID, accountIDsToLock...); err != nil {
			http.Error(w, `{"error":"Не удалось заблокировать счета операции"}`, http.StatusConflict)
			return
		}
		var isRecurringTransaction bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM recurring_occurrences WHERE transaction_id=$1 AND user_id=$2)", id, userID).Scan(&isRecurringTransaction); err != nil {
			http.Error(w, `{"error":"Не удалось проверить регулярную операцию"}`, http.StatusInternalServerError)
			return
		}
		if isRecurringTransaction && date.Format("2006-01-02") != existingOperationDate {
			http.Error(w, `{"error":"Дату созданной регулярной операции можно менять только через расписание"}`, http.StatusConflict)
			return
		}
		var linkedToDebt bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM debt_payments WHERE transaction_id = $1 AND user_id = $2) OR EXISTS (SELECT 1 FROM goal_entries WHERE transaction_id = $1 AND user_id = $2) OR EXISTS (SELECT 1 FROM family_goal_entries WHERE transaction_id = $1 AND author_user_id = $2)", id, userID).Scan(&linkedToDebt); err != nil {
			http.Error(w, `{"error":"Не удалось проверить связь с историей долга или цели"}`, http.StatusInternalServerError)
			return
		}
		if linkedToDebt {
			http.Error(w, `{"error":"Эта операция связана с историей долга или цели и защищена от отдельного изменения, чтобы не нарушить финансовые данные."}`, http.StatusConflict)
			return
		}
		var exists bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL)", input.AccountID, userID).Scan(&exists); err != nil || !exists {
			http.Error(w, `{"error":"Исходный счёт не найден"}`, http.StatusBadRequest)
			return
		}
		if transferID != nil {
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL)", *transferID, userID).Scan(&exists); err != nil || !exists {
				http.Error(w, `{"error":"Счёт получения не найден"}`, http.StatusBadRequest)
				return
			}
		}
		var productID, transferProductID *int64
		if input.ProductID > 0 {
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND deleted_at IS NULL)", input.ProductID, input.AccountID, userID).Scan(&exists); err != nil || !exists {
				http.Error(w, `{"error":"Продукт списания не найден в выбранном счёте"}`, http.StatusBadRequest)
				return
			}
			productID = &input.ProductID
		}
		if input.TransferProductID > 0 {
			if transferID == nil {
				http.Error(w, `{"error":"Продукт получения допустим только для перевода"}`, http.StatusBadRequest)
				return
			}
			if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM account_products WHERE id=$1 AND account_id=$2 AND user_id=$3 AND deleted_at IS NULL)", input.TransferProductID, *transferID, userID).Scan(&exists); err != nil || !exists {
				http.Error(w, `{"error":"Продукт получения не найден в выбранном счёте"}`, http.StatusBadRequest)
				return
			}
			transferProductID = &input.TransferProductID
		}
		var destinationAccountID *int64
		if transferID != nil {
			destinationAccountID = transferID
		}
		if message := validateTransactionEndpoints(r.Context(), tx, userID, input.AccountID, productID, destinationAccountID, transferProductID, input.Type, input.Amount, input.BankFee); message != "" {
			http.Error(w, `{"error":"`+message+`"}`, http.StatusBadRequest)
			return
		}
		if message := validateProductOperationType(r.Context(), tx, userID, input.Type, productID, transferProductID); message != "" {
			http.Error(w, `{"error":"`+message+`"}`, http.StatusBadRequest)
			return
		}
		if input.Type == "transfer" {
			if err := validateExchangeSourceBalance(r.Context(), tx, userID, input.AccountID, productID, input.Amount, input.BankFee, id); err != nil {
				http.Error(w, `{"error":"Недостаточно средств на исходном счёте с учётом комиссии"}`, http.StatusConflict)
				return
			}
		}
		if input.Type == "expense" {
			isCreditCard := false
			if productID != nil {
				if err := tx.QueryRow(r.Context(), "SELECT product_type='credit_card' FROM account_products WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL AND deleted_at IS NULL", *productID, userID).Scan(&isCreditCard); err != nil {
					http.Error(w, `{"error":"Не удалось проверить банковский продукт"}`, http.StatusInternalServerError)
					return
				}
			}
			if !isCreditCard {
				if err := validateExchangeSourceBalance(r.Context(), tx, userID, input.AccountID, productID, input.Amount, "0", id); err != nil {
					http.Error(w, `{"error":"Недостаточно средств на исходном счёте"}`, http.StatusConflict)
					return
				}
			}
		}
		if input.Type == "exchange" {
			if err := validateExchangeSourceBalance(r.Context(), tx, userID, input.AccountID, productID, input.Amount, "0", id); err != nil {
				http.Error(w, `{"error":"Недостаточно средств на исходном счёте"}`, http.StatusConflict)
				return
			}
		}
		if input.Type == "debt_payment" {
			if transferProductID == nil {
				http.Error(w, `{"error":"Для погашения выберите кредитную карту"}`, http.StatusBadRequest)
				return
			}
			if err := validateDebtPayment(r.Context(), tx, userID, input.AccountID, productID, *transferProductID, input.Amount, id); err != nil {
				http.Error(w, `{"error":"Недостаточно средств, задолженность отсутствует или выбран неверный тип продукта"}`, http.StatusConflict)
				return
			}
		}
		if input.Type == "expense" && productID != nil {
			var isCreditCard bool
			if err := tx.QueryRow(r.Context(), "SELECT product_type='credit_card' FROM account_products WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL AND deleted_at IS NULL", *productID, userID).Scan(&isCreditCard); err != nil {
				http.Error(w, `{"error":"Не удалось проверить банковский продукт"}`, http.StatusInternalServerError)
				return
			}
			if isCreditCard {
				if err := ensureCreditLimit(r.Context(), tx, userID, *productID, input.Amount, id); err != nil {
					if strings.Contains(err.Error(), "доступный кредитный лимит") {
						http.Error(w, `{"error":"Покупка превышает доступный кредитный лимит"}`, http.StatusConflict)
					} else {
						http.Error(w, `{"error":"Не удалось проверить кредитный лимит"}`, http.StatusInternalServerError)
					}
					return
				}
			}
		}
		var sourceAmount, destinationAmount, exchangeRate, exchangeSourceRateRUB, exchangeDestinationRateRUB, sourceCurrency, destinationCurrency, exchangeRateDate any
		if input.Type == "exchange" {
			var srcCurrency, dstCurrency, rate, rateDate, dst string
			var exchangeErr error
			if existingType == "exchange" {
				_ = tx.QueryRow(r.Context(), "SELECT currency FROM accounts WHERE id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL FOR UPDATE", input.AccountID, userID).Scan(&srcCurrency)
				_ = tx.QueryRow(r.Context(), "SELECT currency FROM accounts WHERE id=$1 AND user_id=$2", *transferID, userID).Scan(&dstCurrency)
			}
			if existingType == "exchange" && srcCurrency == existingSourceCurrency && dstCurrency == existingDestinationCurrency &&
				existingSourceRateRUB != "" && existingDestinationRateRUB != "" && existingRateDate != "" {
				rate, rateDate = existingRate, existingRateDate
				exchangeSourceRateRUB, exchangeDestinationRateRUB = existingSourceRateRUB, existingDestinationRateRUB
				dst, exchangeErr = calculateExchangeDestinationWithRates(input.Amount, input.BankFee, existingSourceRateRUB, existingDestinationRateRUB, srcCurrency, dstCurrency)
			} else {
				_, dst, rate, srcCurrency, dstCurrency, rateDate, exchangeSourceRateRUB, exchangeDestinationRateRUB, exchangeErr =
					prepareExchangeSnapshot(r.Context(), tx, userID, input.AccountID, *transferID, input.Amount, input.BankFee)
			}
			if exchangeErr != nil {
				http.Error(w, `{"error":"Не удалось рассчитать обмен валюты"}`, http.StatusBadGateway)
				return
			}
			parsedRateDate, parseErr := time.Parse("2006-01-02", rateDate)
			if parseErr != nil {
				http.Error(w, `{"error":"Некорректная дата курса"}`, http.StatusInternalServerError)
				return
			}
			sourceAmount, destinationAmount, exchangeRate = input.Amount, dst, rate
			sourceCurrency, destinationCurrency, exchangeRateDate = srcCurrency, dstCurrency, parsedRateDate
		}
		// Replacing an incoming ledger entry must not remove funds that later
		// operations have already spent from its original destination.
		var oldIncomingAccountID int64
		var oldIncomingProductID *int64
		hasOldIncoming := false
		switch existingType {
		case "income":
			oldIncomingAccountID = existingSourceAccountID
			if existingSourceProductID.Valid {
				value := existingSourceProductID.Int64
				oldIncomingProductID = &value
			}
			hasOldIncoming = true
		case "transfer", "exchange":
			if existingDestinationAccountID.Valid {
				oldIncomingAccountID = existingDestinationAccountID.Int64
				if existingDestinationProductID.Valid {
					value := existingDestinationProductID.Int64
					oldIncomingProductID = &value
				}
				hasOldIncoming = true
			}
		}
		if hasOldIncoming {
			newIncomingAccountID := int64(0)
			var newIncomingProductID *int64
			newIncomingAmount := "0"
			switch input.Type {
			case "income":
				newIncomingAccountID, newIncomingProductID, newIncomingAmount = input.AccountID, productID, input.Amount
			case "transfer":
				if transferID != nil {
					newIncomingAccountID, newIncomingProductID, newIncomingAmount = *transferID, transferProductID, input.Amount
				}
			case "exchange":
				if transferID != nil {
					newIncomingAccountID, newIncomingProductID = *transferID, transferProductID
					if value, ok := destinationAmount.(string); ok {
						newIncomingAmount = value
					}
				}
			}
			sameProduct := oldIncomingProductID == nil && newIncomingProductID == nil
			if oldIncomingProductID != nil && newIncomingProductID != nil && *oldIncomingProductID == *newIncomingProductID {
				sameProduct = true
			}
			if oldIncomingAccountID != newIncomingAccountID || !sameProduct {
				newIncomingAmount = "0"
			}
			if err := incomingBalanceReplacementSafe(r.Context(), tx, userID, oldIncomingAccountID, oldIncomingProductID, id, newIncomingAmount); err != nil {
				http.Error(w, `{"error":"Изменение операции приведёт к отрицательному остатку на счёте, который ранее получил средства"}`, http.StatusConflict)
				return
			}
		}
		if existingType == "debt_payment" && existingDestinationProductID.Valid {
			oldCreditProductID := existingDestinationProductID.Int64
			sameDebtDestination := input.Type == "debt_payment" && transferProductID != nil && *transferProductID == oldCreditProductID
			if !sameDebtDestination {
				if err := ensureCreditLimit(r.Context(), tx, userID, oldCreditProductID, "0", id); err != nil {
					http.Error(w, `{"error":"Изменение операции приведёт к превышению кредитного лимита на исходной карте"}`, http.StatusConflict)
					return
				}
			}
		}
		item, err := scanTransaction(tx.QueryRow(r.Context(), `
			UPDATE transactions SET account_id=$3, transfer_account_id=$4, product_id=$5, transfer_product_id=$6,
				title=$7, operation_type=$8, amount=$9::numeric, bank_fee=$10::numeric, category=$11, operation_date=$12, comment=$13, source_amount=$14::numeric, destination_amount=$15::numeric, exchange_rate=$16::numeric, exchange_source_rate_rub=$17::numeric, exchange_destination_rate_rub=$18::numeric, source_currency=$19, destination_currency=$20, exchange_rate_date=$21::date, updated_at=NOW()
			WHERE id=$1 AND user_id=$2
			RETURNING id, title, operation_type, amount::text, bank_fee::text, category, operation_date,
			          account_id, transfer_account_id, product_id, transfer_product_id, comment, created_at, COALESCE(source_amount::text,''), COALESCE(destination_amount::text,''), COALESCE(exchange_rate::text,''), COALESCE(exchange_source_rate_rub::text,''), COALESCE(exchange_destination_rate_rub::text,''), COALESCE(source_currency,''), COALESCE(destination_currency,''), COALESCE(exchange_rate_date::text,'')
		`, id, userID, input.AccountID, transferID, productID, transferProductID, input.Title, input.Type, input.Amount, input.BankFee, input.Category, date, input.Comment, sourceAmount, destinationAmount, exchangeRate, exchangeSourceRateRUB, exchangeDestinationRateRUB, sourceCurrency, destinationCurrency, exchangeRateDate))
		if err != nil {
			http.Error(w, `{"error":"Операция не найдена или не удалось сохранить изменения"}`, http.StatusNotFound)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить изменение операции"}`, http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(item)

	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		http.Error(w, `{"error":"Метод не поддерживается"}`, http.StatusMethodNotAllowed)
	}
}
