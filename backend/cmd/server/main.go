package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var db *pgxpool.Pool

func main() {
	// Получаем адрес базы данных
	databaseURL := os.Getenv("DATABASE_URL")

	if databaseURL == "" {
		log.Fatal("DATABASE_URL не задан")
	}

	// Создаём подключение к PostgreSQL
	var err error
	db, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		log.Fatal("Ошибка подключения к PostgreSQL: ", err)
	}
	defer db.Close()

	// Проверяем соединение
	if err := db.Ping(context.Background()); err != nil {
		log.Fatal("PostgreSQL недоступен: ", err)
	}

	log.Println("Подключение к PostgreSQL успешно!")

	if err := runMigrations(db); err != nil {
		log.Fatal("Ошибка применения миграций: ", err)
	}
	log.Println("Миграции базы данных применены")
	http.HandleFunc("/api/ai/chat", func(w http.ResponseWriter, r *http.Request) { fluxoraAIHandler(w, r, db) })
	http.HandleFunc("/api/ai/chat/reminder", func(w http.ResponseWriter, r *http.Request) { fluxoraAIReminderHandler(w, r, db) })
	http.HandleFunc("/api/ai/chat/read", func(w http.ResponseWriter, r *http.Request) { fluxoraAIReadHandler(w, r, db) })

	if os.Getenv("APPLY_DELETION_LEDGER") == "1" {
		if err := applyDeletionLedger(context.Background(), db); err != nil {
			log.Fatal("Ошибка применения журнала удалений: ", err)
		}
		log.Println("Журнал удалений применён")
		return
	}

	startNotificationListener(databaseURL)

	// Регистрация пользователя
	http.HandleFunc("/api/register", func(w http.ResponseWriter, r *http.Request) {
		registrationStartHandler(w, r, db)
	})
	http.HandleFunc("/api/register/verify", func(w http.ResponseWriter, r *http.Request) {
		registrationVerifyHandler(w, r, db)
	})

	// Авторизация пользователя
	http.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		loginHandler(w, r, db)
	})

	// Обновление сессии с ротацией токена
	http.HandleFunc("/api/auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		refreshSessionHandler(w, r, db)
	})

	// Проверка авторизации
	http.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		meHandler(w, r, db)
	})

	// Профиль пользователя
	http.HandleFunc("/api/settings/integrations", func(w http.ResponseWriter, r *http.Request) {
		integrationStatusHandler(w, r, db)
	})
	http.HandleFunc("/api/settings/preferences", func(w http.ResponseWriter, r *http.Request) {
		preferencesHandler(w, r, db)
	})
	http.HandleFunc("/api/profile", func(w http.ResponseWriter, r *http.Request) {
		profileHandler(w, r, db)
	})

	// Аватар пользователя
	http.HandleFunc("/api/profile/avatar", func(w http.ResponseWriter, r *http.Request) {
		avatarHandler(w, r, db)
	})

	// Личные счета пользователя
	http.HandleFunc("/api/accounts", func(w http.ResponseWriter, r *http.Request) {
		accountsHandler(w, r, db)
	})
	http.HandleFunc("/api/accounts/", func(w http.ResponseWriter, r *http.Request) {
		accountsHandler(w, r, db)
	})

	// Продукты банковских счетов
	http.HandleFunc("/api/products", func(w http.ResponseWriter, r *http.Request) {
		productsHandler(w, r, db)
	})
	http.HandleFunc("/api/products/", func(w http.ResponseWriter, r *http.Request) {
		productsHandler(w, r, db)
	})

	// Кредитные продукты и кредитные счета
	http.HandleFunc("/api/credit-products", func(w http.ResponseWriter, r *http.Request) { creditProductsHandler(w, r, db) })

	http.HandleFunc("/api/cash-wallet/currency", func(w http.ResponseWriter, r *http.Request) { foreignCashHandler(w, r, db) })

	// Единый кошелёк наличных
	http.HandleFunc("/api/cash-wallet", func(w http.ResponseWriter, r *http.Request) {
		cashWalletHandler(w, r, db)
	})

	// Официальный курс валют Банка России
	http.HandleFunc("/api/exchange-rate", func(w http.ResponseWriter, r *http.Request) {
		exchangeRateHandler(w, r, db)
	})

	// Финансовые операции
	http.HandleFunc("/api/transactions", func(w http.ResponseWriter, r *http.Request) {
		transactionsHandler(w, r, db)
	})
	http.HandleFunc("/api/transactions/", func(w http.ResponseWriter, r *http.Request) {
		transactionsHandler(w, r, db)
	})

	// Финансовая аналитика
	http.HandleFunc("/api/budgets", func(w http.ResponseWriter, r *http.Request) {
		budgetsHandler(w, r, db)
	})
	http.HandleFunc("/api/budgets/", func(w http.ResponseWriter, r *http.Request) {
		budgetsHandler(w, r, db)
	})
	http.HandleFunc("/api/analytics", func(w http.ResponseWriter, r *http.Request) {
		analyticsHandler(w, r, db)
	})

	// Сводка главной страницы
	http.HandleFunc("/api/dashboard", func(w http.ResponseWriter, r *http.Request) {
		dashboardHandler(w, r, db)
	})

	// Финансовые цели
	http.HandleFunc("/api/goals", func(w http.ResponseWriter, r *http.Request) {
		goalsHandler(w, r, db)
	})
	http.HandleFunc("/api/goals/", func(w http.ResponseWriter, r *http.Request) {
		goalsHandler(w, r, db)
	})

	// Семейный бюджет и общие операции
	http.HandleFunc("/api/family", func(w http.ResponseWriter, r *http.Request) {
		familyHandler(w, r, db)
	})
	http.HandleFunc("/api/family/", func(w http.ResponseWriter, r *http.Request) {
		familyHandler(w, r, db)
	})

	// Регулярные операции
	http.HandleFunc("/api/recurring", func(w http.ResponseWriter, r *http.Request) {
		recurringHandler(w, r, db)
	})
	http.HandleFunc("/api/recurring/", func(w http.ResponseWriter, r *http.Request) {
		recurringHandler(w, r, db)
	})

	// Долги и кредиты
	http.HandleFunc("/api/debts", func(w http.ResponseWriter, r *http.Request) {
		debtsHandler(w, r, db)
	})
	http.HandleFunc("/api/debts/", func(w http.ResponseWriter, r *http.Request) {
		debtsHandler(w, r, db)
	})

	// Уровни, достижения и уведомления
	http.HandleFunc("/api/gamification", func(w http.ResponseWriter, r *http.Request) {
		gamificationHandler(w, r, db)
	})
	http.HandleFunc("/api/notifications/events", func(w http.ResponseWriter, r *http.Request) {
		notificationsEventsHandler(w, r, db)
	})
	http.HandleFunc("/api/notifications", func(w http.ResponseWriter, r *http.Request) {
		notificationsHandler(w, r, db)
	})
	http.HandleFunc("/api/notifications/", func(w http.ResponseWriter, r *http.Request) {
		notificationsHandler(w, r, db)
	})

	// Закрытая административная панель
	http.HandleFunc("/api/admin/login", func(w http.ResponseWriter, r *http.Request) { adminLoginHandler(w, r) })
	http.HandleFunc("/api/admin/session", func(w http.ResponseWriter, r *http.Request) { adminSessionHandler(w, r) })
	http.HandleFunc("/api/admin/logout", func(w http.ResponseWriter, r *http.Request) { adminLogoutHandler(w, r) })
	http.HandleFunc("/api/admin/reports", func(w http.ResponseWriter, r *http.Request) { adminReportsHandler(w, r, db) })
	http.HandleFunc("/api/admin/reports/", func(w http.ResponseWriter, r *http.Request) { adminReportDetailHandler(w, r, db) })

	// Отправка репортов в S3
	http.HandleFunc("/api/reports", func(w http.ResponseWriter, r *http.Request) {
		reportHandler(w, r, db)
	})

	// Импорт и экспорт CSV
	http.HandleFunc("/api/export.csv", func(w http.ResponseWriter, r *http.Request) {
		csvHandler(w, r, db)
	})
	http.HandleFunc("/api/import/", func(w http.ResponseWriter, r *http.Request) {
		csvHandler(w, r, db)
	})

	// Смена пароля
	http.HandleFunc("/api/account/password", func(w http.ResponseWriter, r *http.Request) {
		passwordChangeHandler(w, r, db)
	})

	// Безвозвратное удаление аккаунта
	http.HandleFunc("/api/account/delete", func(w http.ResponseWriter, r *http.Request) {
		deleteAccountHandler(w, r, db)
	})

	// Управление активными сессиями
	http.HandleFunc("/api/account/sessions", func(w http.ResponseWriter, r *http.Request) {
		sessionsHandler(w, r, db)
	})
	http.HandleFunc("/api/account/sessions/", func(w http.ResponseWriter, r *http.Request) {
		sessionsHandler(w, r, db)
	})

	// Подтверждение смены email
	http.HandleFunc("/api/account/email/change", func(w http.ResponseWriter, r *http.Request) {
		emailChangeHandler(w, r, db)
	})
	http.HandleFunc("/api/account/email/confirm", func(w http.ResponseWriter, r *http.Request) {
		emailChangeHandler(w, r, db)
	})

	// Выход из аккаунта
	http.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		logoutHandler(w, r, db)
	})

	// Проверка Backend
	http.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := db.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status":  "error",
				"message": "database unavailable",
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":  "ok",
			"message": "Fluxora backend and database are healthy",
		})
	})

	startRecurringScheduler(db)
	startBackupScheduler()
	log.Println("Fluxora Backend запущен на http://localhost:8080")

	server := &http.Server{
		Addr:              ":8080",
		Handler:           apiRequestGuard(http.DefaultServeMux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // SSE-соединения уведомлений должны оставаться открытыми
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	log.Fatal(server.ListenAndServe())
}
