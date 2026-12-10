package api_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"school-journal/internal/api"
	"school-journal/internal/config"
	"school-journal/internal/platform/postgres"
)

func TestExcelImportWithAdminSession(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; requires an isolated database with demo seed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, dsn, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server := httptest.NewServer(api.New(config.Config{
		JWTSecret:      []byte("integration-test-secret-at-least-32-bytes"),
		AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 24 * time.Hour,
	}, db))
	defer server.Close()
	client := server.Client()
	admin := loginDemoUser(t, client, server.URL, "admin@demo-school.local", "DemoAdmin2026!")

	subject := fmt.Sprintf("qa-excel-import-%d", time.Now().UnixNano())
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM subjects WHERE name=$1", subject); err != nil {
			t.Errorf("clean up imported subject: %v", err)
		}
	}()

	workbook := excelize.NewFile()
	defer workbook.Close()
	const sheet = "Предметы"
	if err := workbook.SetSheetName("Sheet1", sheet); err != nil {
		t.Fatal(err)
	}
	for cell, value := range map[string]string{"A1": "Предмет", "A2": subject} {
		if err := workbook.SetCellStr(sheet, cell, value); err != nil {
			t.Fatal(err)
		}
	}
	xlsx, err := workbook.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "subjects.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(file, xlsx); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/admin/excel", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+admin.AccessToken)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	response, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import Excel: %d %s", resp.StatusCode, response)
	}
	var result struct{ Total int }
	decodeJSON(t, response, &result)
	if result.Total != 1 {
		t.Fatalf("expected one imported row, got %d", result.Total)
	}
	var persisted bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM subjects WHERE name=$1)", subject).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if !persisted {
		t.Fatal("imported subject was not saved")
	}
}
