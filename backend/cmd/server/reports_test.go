package main

import (
	"strings"
	"testing"
	"time"
)

func TestValidReportCategory(t *testing.T) {
	for _, category := range []string{
		"Визуальная неисправность",
		"Техническая неисправность",
		"Другое",
	} {
		if !validReportCategory(category) {
			t.Errorf("validReportCategory(%q) = false", category)
		}
	}
	for _, category := range []string{"", "Баг", "визуальная неисправность", "Другое\n"} {
		if validReportCategory(category) {
			t.Errorf("validReportCategory(%q) = true, want false", category)
		}
	}
}

func TestValidReportDescriptionLimit(t *testing.T) {
	if !validReportDescription(strings.Repeat("а", 500)) {
		t.Fatal("500 characters should be valid")
	}
	if validReportDescription(strings.Repeat("а", 501)) {
		t.Fatal("501 characters should be invalid")
	}
	if !validReportDescription(strings.Repeat("🙂", 500)) {
		t.Fatal("500 Unicode code points should be valid")
	}
	if validReportDescription(strings.Repeat("🙂", 501)) {
		t.Fatal("501 Unicode code points should be invalid")
	}
}

func TestFormatReportTicketNumber(t *testing.T) {
	if got, want := formatReportTicketNumber(11), "000000000011"; got != want {
		t.Fatalf("formatReportTicketNumber(11) = %q, want %q", got, want)
	}
}

func TestBuildReportTextIncludesDescriptionAndSeparateScreenshotNames(t *testing.T) {
	createdAt := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	got := buildReportText("000000000011", "Визуальная неисправность",
		"Кнопка на главной странице смещена.", []string{"screenshot-01.png", "screenshot-02.png"}, createdAt)

	for _, want := range []string{
		"Номер тикета: 000000000011",
		"Категория: Визуальная неисправность",
		"Кнопка на главной странице смещена.",
		"- screenshot-01.png",
		"- screenshot-02.png",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report text does not contain %q", want)
		}
	}
}
