package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/mail"
	"net/http"
	"net/smtp"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func registrationError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func registrationSMTPConfig(host string) (*tls.Config, error) {
	config := &tls.Config{
		ServerName: host,
		MinVersion: tls.VersionTLS12,
	}
	caFile := strings.TrimSpace(os.Getenv("SMTP_TLS_CA_FILE"))
	if caFile == "" {
		return config, nil
	}

	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read SMTP TLS CA certificate: %w", err)
	}
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("SMTP TLS CA file contains no valid certificates")
	}
	config.RootCAs = roots
	return config, nil
}

func sendRegistrationCode(to, code string) error {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	username, password := strings.TrimSpace(os.Getenv("SMTP_USER")), os.Getenv("SMTP_PASSWORD")
	if host == "" || from == "" {
		return fmt.Errorf("SMTP is not configured")
	}
	if username == "" || password == "" {
		return fmt.Errorf("SMTP authentication credentials are not configured")
	}
	if port == "" {
		port = "587"
	}
	fromAddress, err := mail.ParseAddress(from)
	if err != nil {
		return fmt.Errorf("SMTP_FROM is invalid")
	}
	tlsConfig, err := registrationSMTPConfig(host)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 15*time.Second)
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return fmt.Errorf("SMTP server does not support STARTTLS")
	}
	if err := client.StartTLS(tlsConfig); err != nil {
		return err
	}
	if err := client.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
		return err
	}
	if err := client.Mail(fromAddress.Address); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	subject := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte("Подтверждение регистрации в Fluxora")) + "?="
	body := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nЗдравствуйте!\r\n\r\nВаш код подтверждения регистрации в Fluxora: %s\r\n\r\nКод действует 10 минут. Никому не сообщайте его. Если вы не регистрировались в Fluxora, просто проигнорируйте это письмо.\r\n", fromAddress.Address, to, subject, code)
	if _, err := io.WriteString(writer, body); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func registrationStartHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		registrationError(w, 405, "Метод не поддерживается")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var user RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		registrationError(w, 400, "Некорректные данные")
		return
	}
	user.FirstName = strings.TrimSpace(user.FirstName)
	user.LastName = strings.TrimSpace(user.LastName)
	user.Username = strings.ToLower(strings.TrimSpace(user.Username))
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	if user.FirstName == "" || user.LastName == "" || user.Username == "" || user.Email == "" || user.Password == "" {
		registrationError(w, 400, "Заполните все поля")
		return
	}
	if len([]rune(user.FirstName)) > 100 || len([]rune(user.LastName)) > 100 || len(user.Username) > 50 || len(user.Email) > 255 {
		registrationError(w, 400, "Проверьте длину имени, фамилии, логина и email")
		return
	}
	parsed, err := mail.ParseAddress(user.Email)
	if err != nil || parsed.Address != user.Email {
		registrationError(w, 400, "Укажите корректный email")
		return
	}
	if len(user.Password) < 8 || len(user.Password) > 72 {
		registrationError(w, 400, "Пароль должен содержать от 8 до 72 байт")
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		registrationError(w, 500, "Ошибка обработки пароля")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		registrationError(w, 500, "Не удалось создать код")
		return
	}
	code := fmt.Sprintf("%06d", n.Int64())
	codeHash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		registrationError(w, 500, "Не удалось создать код")
		return
	}

	tx, err := database.Begin(r.Context())
	if err != nil {
		registrationError(w, 500, "Не удалось начать регистрацию")
		return
	}
	defer tx.Rollback(r.Context())
	identifiers := []string{user.Username, user.Email}
	sort.Strings(identifiers)
	for i, identifier := range identifiers {
		if i > 0 && identifier == identifiers[i-1] {
			continue
		}
		if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended('fluxora-identity:' || $1, 0))", identifier); err != nil {
			registrationError(w, 500, "Не удалось проверить логин и email")
			return
		}
	}
	var exists bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(username) IN ($1,$2) OR LOWER(email) IN ($1,$2))`, user.Username, user.Email).Scan(&exists); err != nil {
		registrationError(w, 500, "Не удалось проверить логин и email")
		return
	}
	if exists {
		registrationError(w, 409, "Логин или email уже используются")
		return
	}
	var recent bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM registration_verifications WHERE (LOWER(email)=LOWER($1) OR LOWER(username)=LOWER($2)) AND created_at>NOW()-INTERVAL '1 minute')`, user.Email, user.Username).Scan(&recent); err != nil {
		registrationError(w, 500, "Не удалось проверить предыдущие запросы")
		return
	}
	if recent {
		registrationError(w, 429, "Код уже отправлен. Подождите минуту перед повторной попыткой.")
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM registration_verifications WHERE expires_at<=NOW() OR LOWER(email)=LOWER($1) OR LOWER(username)=LOWER($2)`, user.Email, user.Username); err != nil {
		registrationError(w, 500, "Не удалось подготовить регистрацию")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO registration_verifications(first_name,last_name,username,email,password_hash,code_hash,expires_at,attempts,created_at) VALUES($1,$2,$3,$4,$5,$6,NOW()+INTERVAL '10 minutes',0,NOW())`, user.FirstName, user.LastName, user.Username, user.Email, string(passwordHash), string(codeHash))
	if err != nil {
		registrationError(w, 409, "Не удалось создать запрос регистрации. Проверьте логин и email.")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		registrationError(w, 500, "Не удалось сохранить регистрацию")
		return
	}
	if err := sendRegistrationCode(user.Email, code); err != nil {
		_, _ = database.Exec(context.Background(), `DELETE FROM registration_verifications WHERE LOWER(email)=LOWER($1)`, user.Email)
		registrationError(w, 503, "Не удалось отправить письмо. Проверьте настройки почты сервера.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Код подтверждения отправлен на вашу почту", "email": user.Email})
}

func registrationVerifyHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		registrationError(w, 405, "Метод не поддерживается")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		registrationError(w, 400, "Некорректные данные")
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Code = strings.TrimSpace(in.Code)
	if len(in.Code) != 6 {
		registrationError(w, 400, "Введите шестизначный код")
		return
	}
	for _, digit := range in.Code {
		if digit < '0' || digit > '9' {
			registrationError(w, 400, "Код должен состоять из шести цифр")
			return
		}
	}
	tx, err := database.Begin(r.Context())
	if err != nil {
		registrationError(w, 500, "Не удалось проверить код")
		return
	}
	defer tx.Rollback(r.Context())
	var pending struct {
		FirstName, LastName, Username, Email, PasswordHash, CodeHash string
		Attempts                                                    int
	}
	err = tx.QueryRow(r.Context(), `SELECT first_name,last_name,username,email,password_hash,code_hash,attempts FROM registration_verifications WHERE LOWER(email)=LOWER($1) AND expires_at>NOW() FOR UPDATE`, in.Email).Scan(&pending.FirstName, &pending.LastName, &pending.Username, &pending.Email, &pending.PasswordHash, &pending.CodeHash, &pending.Attempts)
	if err != nil {
		registrationError(w, 400, "Код не найден или срок его действия истёк. Начните регистрацию заново.")
		return
	}
	if pending.Attempts >= 5 {
		_, _ = tx.Exec(r.Context(), `DELETE FROM registration_verifications WHERE LOWER(email)=LOWER($1)`, in.Email)
		_ = tx.Commit(r.Context())
		registrationError(w, 429, "Превышено число попыток. Начните регистрацию заново.")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(pending.CodeHash), []byte(in.Code)); err != nil {
		_, _ = tx.Exec(r.Context(), `UPDATE registration_verifications SET attempts=attempts+1 WHERE LOWER(email)=LOWER($1)`, in.Email)
		_ = tx.Commit(r.Context())
		registrationError(w, 400, "Неверный код. Попробуйте ещё раз.")
		return
	}
	identifiers := []string{pending.Username, pending.Email}
	sort.Strings(identifiers)
	for i, identifier := range identifiers {
		if i > 0 && identifier == identifiers[i-1] {
			continue
		}
		if _, err := tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended('fluxora-identity:' || $1, 0))", identifier); err != nil {
			registrationError(w, 500, "Не удалось завершить регистрацию")
			return
		}
	}
	var exists bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(username) IN ($1,$2) OR LOWER(email) IN ($1,$2))`, pending.Username, pending.Email).Scan(&exists); err != nil {
		registrationError(w, 500, "Не удалось проверить логин и email")
		return
	}
	if exists {
		_, _ = tx.Exec(r.Context(), `DELETE FROM registration_verifications WHERE LOWER(email)=LOWER($1)`, in.Email)
		_ = tx.Commit(r.Context())
		registrationError(w, 409, "Логин или email уже используются. Начните регистрацию заново.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO users(first_name,last_name,username,email,password_hash) VALUES($1,$2,$3,$4,$5)`, pending.FirstName, pending.LastName, pending.Username, pending.Email, pending.PasswordHash)
	if err != nil {
		registrationError(w, 409, "Не удалось создать аккаунт. Проверьте логин и email.")
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM registration_verifications WHERE LOWER(email)=LOWER($1)`, in.Email); err != nil {
		registrationError(w, 500, "Не удалось завершить регистрацию")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		registrationError(w, 500, "Не удалось завершить регистрацию")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Email подтверждён. Теперь войдите в аккаунт."})
}
