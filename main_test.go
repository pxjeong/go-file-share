package main

import (
	"bytes"
	"crypto/sha256"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func uploadRequest(t *testing.T, filename string, content []byte, key string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if key != "" {
		req.Header.Set("X-Upload-Key", key)
	}
	return req
}

func TestUploadAndDownload(t *testing.T) {
	const key = "local-test-key-12345"
	a := &app{uploadDir: t.TempDir(), baseURL: "http://localhost:8080", keyHash: sha256.Sum256([]byte(key))}
	data := []byte("Hello from Go\n")
	w := httptest.NewRecorder()
	a.upload(w, uploadRequest(t, "sample.txt", data, key))
	if w.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, body = %s", w.Code, w.Body.String())
	}
	link := strings.TrimSpace(w.Body.String())
	name := strings.TrimPrefix(link, "http://localhost:8080/f/")
	if !storedNamePattern.MatchString(name) {
		t.Fatalf("invalid shared name: %q", name)
	}
	r := httptest.NewRequest(http.MethodGet, "/f/"+name, nil)
	r.SetPathValue("name", name)
	download := httptest.NewRecorder()
	a.download(download, r)
	if download.Code != http.StatusOK || !bytes.Equal(download.Body.Bytes(), data) {
		t.Fatalf("download status = %d, body = %q", download.Code, download.Body.String())
	}
	if got := download.Header().Get("Content-Disposition"); got != `attachment; filename="download.txt"` {
		t.Fatalf("Content-Disposition = %q", got)
	}
}

func TestUploadRejectsBadInputs(t *testing.T) {
	const key = "local-test-key-12345"
	a := &app{uploadDir: t.TempDir(), baseURL: "http://localhost:8080", keyHash: sha256.Sum256([]byte(key))}
	cases := []struct {
		name     string
		filename string
		content  []byte
		key      string
		want     int
	}{
		{"missing key", "sample.txt", []byte("hello"), "", http.StatusUnauthorized},
		{"wrong key", "sample.txt", []byte("hello"), "wrong", http.StatusUnauthorized},
		{"wrong extension", "sample.exe", []byte("hello"), key, http.StatusBadRequest},
		{"mismatched content", "sample.png", []byte("hello"), key, http.StatusBadRequest},
		{"double dot name", "evil..txt", []byte("hello"), key, http.StatusBadRequest},
		{"empty file", "sample.txt", nil, key, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			a.upload(w, uploadRequest(t, tc.filename, tc.content, tc.key))
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}

func TestUploadRejectsLargeFile(t *testing.T) {
	const key = "local-test-key-12345"
	a := &app{uploadDir: t.TempDir(), baseURL: "http://localhost:8080", keyHash: sha256.Sum256([]byte(key))}
	content := bytes.Repeat([]byte("a"), int(maxFileSize)+1)
	w := httptest.NewRecorder()
	a.upload(w, uploadRequest(t, "large.txt", content, key))
	if w.Code != http.StatusBadRequest && w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestDownloadRejectsInvalidName(t *testing.T) {
	a := &app{uploadDir: t.TempDir()}
	r := httptest.NewRequest(http.MethodGet, "/f/secret", nil)
	r.SetPathValue("name", "../secret.txt")
	w := httptest.NewRecorder()
	a.download(w, r)
	if w.Code != http.StatusNotFound {
		b, _ := io.ReadAll(w.Result().Body)
		t.Fatalf("status = %d, body = %s", w.Code, b)
	}
}

