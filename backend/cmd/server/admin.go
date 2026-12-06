package main

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const adminCookieName = "fluxora_admin_session"
const adminSessionLifetime = 12 * time.Hour

type adminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type adminRateEntry struct {
	Started time.Time
	Count   int
}

var adminRateMu sync.Mutex
var adminRate = map[string]adminRateEntry{}
var adminRateCalls uint64

const adminRateCacheLimit = 8192

func adminConfig() (string, []byte, []byte, error) {
	username := strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))
	passwordHashEncoded := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_BCRYPT_B64"))
	passwordHash, decodeErr := base64.StdEncoding.DecodeString(passwordHashEncoded)
	secretHex := strings.TrimSpace(os.Getenv("ADMIN_SESSION_SECRET"))
	secret, err := hex.DecodeString(secretHex)
	if username == "" || decodeErr != nil || len(passwordHash) == 0 || err != nil || len(secret) < 32 {
		return "", nil, nil, fmt.Errorf("admin authentication is not configured")
	}
	return username, passwordHash, secret, nil
}

func adminClientIP(r *http.Request) string {
	return requestClientIP(r)
}

func adminLoginAllowed(ip string) bool {
	adminRateMu.Lock()
	defer adminRateMu.Unlock()
	now := time.Now()
	adminRateCalls++
	if adminRateCalls%128 == 0 {
		for key, cached := range adminRate {
			if now.Sub(cached.Started) >= 15*time.Minute {
				delete(adminRate, key)
			}
		}
	}
	if _, exists := adminRate[ip]; !exists && len(adminRate) >= adminRateCacheLimit {
		return false
	}
	entry := adminRate[ip]
	if now.Sub(entry.Started) >= 15*time.Minute {
		entry = adminRateEntry{Started: now}
	}
	if entry.Count >= 8 {
		adminRate[ip] = entry
		return false
	}
	entry.Count++
	adminRate[ip] = entry
	return true
}

func adminClearLoginFailures(ip string) {
	adminRateMu.Lock()
	delete(adminRate, ip)
	adminRateMu.Unlock()
}

func makeAdminSession(secret []byte, expires time.Time) (string, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	payload := strconv.FormatInt(expires.Unix(), 10) + "." + base64.RawURLEncoding.EncodeToString(nonce[:])
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func validAdminSession(token string, secret []byte) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() >= expires {
		return false
	}
	nonce, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(nonce) != 32 {
		return false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	return hmac.Equal(signature, mac.Sum(nil))
}

func adminAuthenticated(r *http.Request) bool {
	_, _, secret, err := adminConfig()
	if err != nil {
		return false
	}
	cookie, err := r.Cookie(adminCookieName)
	return err == nil && validAdminSession(cookie.Value, secret)
}

func adminJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func adminLoginHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	ip := adminClientIP(r)
	if !adminLoginAllowed(ip) {
		adminJSONError(w, http.StatusTooManyRequests, "Слишком много попыток. Попробуйте через 15 минут.")
		return
	}
	username, passwordHash, secret, err := adminConfig()
	if err != nil {
		adminJSONError(w, http.StatusServiceUnavailable, "Административная авторизация не настроена")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var input adminLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		adminJSONError(w, http.StatusBadRequest, "Некорректные данные")
		return
	}
	if !hmac.Equal([]byte(strings.TrimSpace(input.Username)), []byte(username)) ||
		bcrypt.CompareHashAndPassword(passwordHash, []byte(input.Password)) != nil {
		adminJSONError(w, http.StatusUnauthorized, "Неверный логин или пароль")
		return
	}
	expires := time.Now().Add(adminSessionLifetime)
	token, err := makeAdminSession(secret, expires)
	if err != nil {
		adminJSONError(w, http.StatusInternalServerError, "Не удалось создать административную сессию")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: adminCookieName, Value: token, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: int(adminSessionLifetime.Seconds()),
	})
	adminClearLoginFailures(ip)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"redirect": "/dashboard.html"})
}

func adminSessionHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	if !adminAuthenticated(r) {
		adminJSONError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"authenticated": true})
}

func adminLogoutHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: adminCookieName, Value: "", Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0)})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

type adminReport struct {
	TicketNumber string    `json:"ticketNumber"`
	Category     string    `json:"category"`
	CreatedAt    time.Time `json:"createdAt"`
	Username     string    `json:"username"`
	FirstName    string    `json:"firstName"`
	LastName     string    `json:"lastName"`
	Email        string    `json:"email"`
}

func adminReportsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if !adminAuthenticated(r) {
		adminJSONError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	limit := 50
	if value := r.URL.Query().Get("limit"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	rows, err := database.Query(r.Context(), `
		SELECT t.ticket_number, t.category, t.created_at, u.username, u.first_name, u.last_name, u.email
		FROM report_tickets t JOIN users u ON u.id = t.user_id
		ORDER BY t.created_at DESC, t.ticket_number DESC LIMIT $1
	`, limit)
	if err != nil {
		adminJSONError(w, http.StatusInternalServerError, "Не удалось загрузить список репортов")
		return
	}
	defer rows.Close()
	items := make([]adminReport, 0)
	for rows.Next() {
		var item adminReport
		var number int64
		if err := rows.Scan(&number, &item.Category, &item.CreatedAt, &item.Username, &item.FirstName, &item.LastName, &item.Email); err != nil {
			adminJSONError(w, http.StatusInternalServerError, "Ошибка чтения репортов")
			return
		}
		item.TicketNumber = formatReportTicketNumber(number)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		adminJSONError(w, http.StatusInternalServerError, "Ошибка чтения репортов")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"reports": items})
}

func adminDownloadHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if !adminAuthenticated(r) {
		adminJSONError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	numberText := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/admin/reports/"), "/download")
	number, err := strconv.ParseInt(numberText, 10, 64)
	if err != nil || number <= 0 || !strings.HasSuffix(r.URL.Path, "/download") {
		adminJSONError(w, http.StatusBadRequest, "Некорректный номер тикета")
		return
	}
	var prefix string
	if err := database.QueryRow(r.Context(), "SELECT object_prefix FROM report_tickets WHERE ticket_number=$1", number).Scan(&prefix); err != nil {
		adminJSONError(w, http.StatusNotFound, "Тикет не найден")
		return
	}
	if !strings.HasPrefix(prefix, "Reports/Ticket/") || strings.Contains(prefix, "..") {
		adminJSONError(w, http.StatusInternalServerError, "Некорректный путь тикета")
		return
	}
	store, err := newS3Store()
	if err != nil {
		adminJSONError(w, http.StatusServiceUnavailable, "Хранилище репортов недоступно")
		return
	}
	keys, err := store.listKeys(r.Context(), prefix)
	if err != nil {
		adminJSONError(w, http.StatusBadGateway, "Не удалось получить файлы тикета")
		return
	}
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	for _, key := range keys {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		name := path.Base(key)
		if name == "." || name == "/" || strings.Contains(name, "..") {
			continue
		}
		data, err := store.get(r.Context(), key)
		if err != nil {
			_ = zw.Close()
			adminJSONError(w, http.StatusBadGateway, "Не удалось прочитать файл тикета")
			return
		}
		entry, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			adminJSONError(w, http.StatusInternalServerError, "Не удалось собрать архив тикета")
			return
		}
		if _, err := entry.Write(data); err != nil {
			_ = zw.Close()
			adminJSONError(w, http.StatusInternalServerError, "Не удалось собрать архив тикета")
			return
		}
	}
	if err := zw.Close(); err != nil {
		adminJSONError(w, http.StatusInternalServerError, "Не удалось завершить архив тикета")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=fluxora-ticket-%s.zip", formatReportTicketNumber(number)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(archive.Bytes())
}

func adminDeleteReportHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Cache-Control", "no-store")
	if !adminAuthenticated(r) {
		adminJSONError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	numberText := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/admin/reports/"), "/delete")
	number, err := strconv.ParseInt(numberText, 10, 64)
	if err != nil || number <= 0 || !strings.HasSuffix(r.URL.Path, "/delete") {
		adminJSONError(w, http.StatusBadRequest, "Некорректный номер тикета")
		return
	}
	var prefix string
	if err := database.QueryRow(r.Context(), "SELECT object_prefix FROM report_tickets WHERE ticket_number=$1", number).Scan(&prefix); err != nil {
		adminJSONError(w, http.StatusNotFound, "Тикет не найден")
		return
	}
	if !strings.HasPrefix(prefix, "Reports/Ticket/") || strings.Contains(prefix, "..") {
		adminJSONError(w, http.StatusInternalServerError, "Некорректный путь тикета")
		return
	}
	store, err := newS3Store()
	if err != nil {
		adminJSONError(w, http.StatusServiceUnavailable, "Хранилище репортов недоступно")
		return
	}
	keys, err := store.listKeys(r.Context(), prefix)
	if err != nil {
		adminJSONError(w, http.StatusBadGateway, "Не удалось получить файлы тикета для удаления")
		return
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, prefix) || key == prefix || strings.Contains(strings.TrimPrefix(key, prefix), "/") {
			adminJSONError(w, http.StatusInternalServerError, "Обнаружен некорректный путь файла тикета")
			return
		}
		if err := store.delete(r.Context(), key); err != nil {
			adminJSONError(w, http.StatusBadGateway, "Не удалось удалить файлы тикета. Повторите попытку.")
			return
		}
	}
	tag, err := database.Exec(r.Context(), "DELETE FROM report_tickets WHERE ticket_number=$1", number)
	if err != nil {
		adminJSONError(w, http.StatusInternalServerError, "Файлы удалены, но запись тикета удалить не удалось")
		return
	}
	if tag.RowsAffected() == 0 {
		adminJSONError(w, http.StatusNotFound, "Тикет не найден")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "ticketNumber": formatReportTicketNumber(number)})
}

type adminReportAttachment struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func adminReportDetailHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if strings.HasSuffix(r.URL.Path, "/delete") {
		adminDeleteReportHandler(w, r, database)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/view") {
		adminDownloadHandler(w, r, database)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !adminAuthenticated(r) {
		adminJSONError(w, http.StatusUnauthorized, "Требуется вход")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		adminJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}
	numberText := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/admin/reports/"), "/view")
	number, err := strconv.ParseInt(numberText, 10, 64)
	if err != nil || number <= 0 {
		adminJSONError(w, http.StatusBadRequest, "Некорректный номер тикета")
		return
	}
	var prefix string
	if err := database.QueryRow(r.Context(), "SELECT object_prefix FROM report_tickets WHERE ticket_number=$1", number).Scan(&prefix); err != nil {
		adminJSONError(w, http.StatusNotFound, "Тикет не найден")
		return
	}
	if !strings.HasPrefix(prefix, "Reports/Ticket/") || strings.Contains(prefix, "..") {
		adminJSONError(w, http.StatusInternalServerError, "Некорректный путь тикета")
		return
	}
	store, err := newS3Store()
	if err != nil {
		adminJSONError(w, http.StatusServiceUnavailable, "Хранилище репортов недоступно")
		return
	}
	keys, err := store.listKeys(r.Context(), prefix)
	if err != nil {
		adminJSONError(w, http.StatusBadGateway, "Не удалось получить файлы тикета")
		return
	}
	var description string
	attachments := make([]adminReportAttachment, 0, reportMaxImages)
	for _, key := range keys {
		if !strings.HasPrefix(key, prefix) || strings.Contains(strings.TrimPrefix(key, prefix), "/") {
			continue
		}
		name := path.Base(key)
		if name == "." || name == "/" || strings.Contains(name, "..") {
			continue
		}
		if strings.EqualFold(path.Ext(name), ".txt") {
			data, getErr := store.get(r.Context(), key)
			if getErr != nil {
				adminJSONError(w, http.StatusBadGateway, "Не удалось прочитать описание тикета")
				return
			}
			description = string(data)
			continue
		}
		if !strings.EqualFold(path.Ext(name), ".png") || len(attachments) >= reportMaxImages {
			continue
		}
		url, signErr := store.presignGet(key, 5*time.Minute)
		if signErr != nil {
			adminJSONError(w, http.StatusBadGateway, "Не удалось подготовить просмотр вложения")
			return
		}
		attachments = append(attachments, adminReportAttachment{Name: name, URL: url})
	}
	if description == "" {
		adminJSONError(w, http.StatusNotFound, "Описание тикета не найдено")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ticketNumber": formatReportTicketNumber(number),
		"description":  description,
		"attachments":  attachments,
	})
}
