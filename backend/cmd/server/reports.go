package main

import (
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	reportMaxRequestSize = 26 << 20
	reportMaxImageSize   = 5 << 20
	reportMaxImages      = 5
	reportMaxDescription = 500
)

var reportCategories = map[string]struct{}{
	"Визуальная неисправность":  {},
	"Техническая неисправность": {},
	"Другое": {},
}

func validReportDescription(description string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(description)) <= reportMaxDescription
}

func validReportCategory(category string) bool {
	_, ok := reportCategories[category]
	return ok
}

func formatReportTicketNumber(number int64) string {
	return fmt.Sprintf("%012d", number)
}

func buildReportText(ticketNumber, category, description string, imageNames []string, createdAt time.Time) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Номер тикета: %s\nКатегория: %s\nДата отправки: %s\n\nОписание проблемы:\n%s\n",
		ticketNumber, category, createdAt.UTC().Format(time.RFC3339), strings.TrimSpace(description))
	if len(imageNames) > 0 {
		builder.WriteString("\nПрикреплённые скриншоты:\n")
		for _, name := range imageNames {
			fmt.Fprintf(&builder, "- %s\n", name)
		}
	}
	return builder.String()
}

func reportJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "{\"error\":%q}", message)
}

func reportHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		reportJSONError(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
		return
	}

	userID, err := authenticatedUserID(r, database)
	if err != nil {
		reportJSONError(w, http.StatusUnauthorized, "Пользователь не авторизован")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, reportMaxRequestSize)
	if err := r.ParseMultipartForm(reportMaxRequestSize); err != nil {
		reportJSONError(w, http.StatusBadRequest, "Форма некорректна или общий размер файлов превышен")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	category := strings.TrimSpace(r.FormValue("category"))
	description := strings.TrimSpace(r.FormValue("description"))
	if !validReportCategory(category) {
		reportJSONError(w, http.StatusBadRequest, "Выберите категорию неисправности")
		return
	}
	if description == "" {
		reportJSONError(w, http.StatusBadRequest, "Опишите найденную проблему")
		return
	}
	if !validReportDescription(description) {
		reportJSONError(w, http.StatusBadRequest, "Описание слишком длинное. Максимум 500 символов.")
		return
	}

	files := r.MultipartForm.File["screenshots"]
	if len(files) > reportMaxImages {
		reportJSONError(w, http.StatusBadRequest, "Можно прикрепить не более пяти PNG-скриншотов")
		return
	}

	type reportImage struct {
		name string
		data []byte
	}
	images := make([]reportImage, 0, len(files))
	for index, header := range files {
		if header.Size <= 0 || header.Size > reportMaxImageSize {
			reportJSONError(w, http.StatusBadRequest, "Каждый скриншот должен быть размером не более 5 МБ")
			return
		}
		file, err := header.Open()
		if err != nil {
			reportJSONError(w, http.StatusBadRequest, "Не удалось прочитать прикреплённый скриншот")
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(file, reportMaxImageSize+1))
		_ = file.Close()
		if readErr != nil || len(data) == 0 || len(data) > reportMaxImageSize || http.DetectContentType(data) != "image/png" {
			reportJSONError(w, http.StatusBadRequest, "Поддерживаются только корректные PNG-изображения размером до 5 МБ")
			return
		}
		images = append(images, reportImage{
			name: fmt.Sprintf("screenshot-%02d.png", index+1),
			data: data,
		})
	}

	store, err := newS3Store()
	if err != nil {
		reportJSONError(w, http.StatusServiceUnavailable, "Хранилище репортов временно недоступно")
		return
	}

	var rawTicketNumber int64
	if err := database.QueryRow(r.Context(), "SELECT nextval('report_ticket_number_seq')").Scan(&rawTicketNumber); err != nil {
		reportJSONError(w, http.StatusInternalServerError, "Не удалось создать номер тикета")
		return
	}
	ticketNumber := formatReportTicketNumber(rawTicketNumber)
	prefix := path.Join("Reports", "Ticket", ticketNumber) + "/"
	now := time.Now().UTC()
	imageNames := make([]string, 0, len(images))
	uploadedKeys := make([]string, 0, len(images)+1)
	cleanup := func() {
		for _, key := range uploadedKeys {
			if err := store.delete(r.Context(), key); err != nil {
				// Best-effort cleanup; the original upload error is more useful.
			}
		}
	}

	for _, image := range images {
		key := prefix + image.name
		if err := store.put(r.Context(), key, "image/png", image.data); err != nil {
			cleanup()
			reportJSONError(w, http.StatusBadGateway, "Не удалось сохранить скриншот в S3")
			return
		}
		uploadedKeys = append(uploadedKeys, key)
		imageNames = append(imageNames, image.name)
	}

	textName := category + ".txt"
	textKey := prefix + textName
	textBody := buildReportText(ticketNumber, category, description, imageNames, now)
	if err := store.put(r.Context(), textKey, "text/plain; charset=utf-8", []byte(textBody)); err != nil {
		cleanup()
		reportJSONError(w, http.StatusBadGateway, "Не удалось сохранить описание репорта в S3")
		return
	}
	uploadedKeys = append(uploadedKeys, textKey)

	_, err = database.Exec(r.Context(),
		"INSERT INTO report_tickets(ticket_number, user_id, category, object_prefix, created_at) VALUES($1, $2, $3, $4, $5)",
		rawTicketNumber, userID, category, prefix, now)
	if err != nil {
		cleanup()
		reportJSONError(w, http.StatusInternalServerError, "Не удалось зарегистрировать тикет")
		return
	}

	w.WriteHeader(http.StatusCreated)
	_, _ = fmt.Fprintf(w, "{\"success\":true,\"ticketNumber\":%q}", ticketNumber)
}
