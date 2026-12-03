package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxFileSize    int64 = 10 << 20                // 10 MiB
	maxRequestSize int64 = maxFileSize + (1 << 20) // multipart 형식의 여유 공간
)

var (
	allowedTypes = map[string]string{
		".png": "image/png",
		".jpg": "image/jpeg",
		".pdf": "application/pdf",
		".txt": "text/plain",
	}
	storedNamePattern = regexp.MustCompile(`^[a-f0-9]{32}\.(png|jpg|pdf|txt)$`)
)

type app struct {
	uploadDir string
	baseURL   string
	keyHash   [32]byte
}

func main() {
	key := os.Getenv("UPLOAD_KEY")
	if len(key) < 16 {
		log.Fatal("UPLOAD_KEY 환경 변수를 16자 이상으로 설정하세요")
	}

	baseURL := strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(os.Getenv("RENDER_EXTERNAL_URL"), "/")
	}
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		log.Fatal("PUBLIC_BASE_URL은 https://도메인 형식이어야 합니다")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
		log.Fatal("외부 주소에는 HTTPS를 사용하세요")
	}

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = filepath.Join("data", "uploads")
	}
	uploadDir, err = filepath.Abs(uploadDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		log.Fatal(err)
	}
	info, err := os.Lstat(uploadDir)
	if err != nil || !info.IsDir() {
		log.Fatal("업로드 경로는 실제 디렉터리여야 합니다")
	}

	a := &app{uploadDir: uploadDir, baseURL: baseURL, keyHash: sha256.Sum256([]byte(key))}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.home)
	mux.HandleFunc("POST /upload", a.upload)
	mux.HandleFunc("GET /f/{name}", a.download)

	// 로컬에서는 자기 컴퓨터에서만 듣고, Render에서는 PORT로 외부 프록시 연결을 받습니다.
	listenAddr := "127.0.0.1:8080"
	if port := os.Getenv("PORT"); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			log.Fatal("PORT는 1~65535 사이 숫자여야 합니다")
		}
		listenAddr = "0.0.0.0:" + port
	}
	server := &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       time.Minute,
	}
	log.Printf("서버 시작: %s (listen: %s)", baseURL, listenAddr)
	log.Fatal(server.ListenAndServe())
}

func (a *app) home(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fmt.Fprint(w, indexHTML)
}

func (a *app) upload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestSize)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "요청이 너무 큽니다", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "올바른 업로드 요청이 아닙니다", http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()

	providedKey := r.Header.Get("X-Upload-Key")
	if providedKey == "" {
		if values := r.MultipartForm.Value["upload_key"]; len(values) == 1 {
			providedKey = values[0]
		}
	}
	providedHash := sha256.Sum256([]byte(providedKey))
	if subtle.ConstantTimeCompare(providedHash[:], a.keyHash[:]) != 1 {
		http.Error(w, "업로드 비밀번호가 틀렸습니다", http.StatusUnauthorized)
		return
	}

	files := r.MultipartForm.File["file"]
	if len(files) != 1 || len(r.MultipartForm.File) != 1 {
		http.Error(w, "파일 한 개를 선택하세요", http.StatusBadRequest)
		return
	}
	header := files[0]
	name := header.Filename
	if name == "" || len(name) > 128 || strings.ContainsAny(name, `/\:`) || strings.Contains(name, "..") {
		http.Error(w, "파일 이름에 사용할 수 없는 문자가 있습니다", http.StatusBadRequest)
		return
	}
	for _, ch := range name {
		if ch < 32 || ch == 127 {
			http.Error(w, "파일 이름에 제어 문자가 있습니다", http.StatusBadRequest)
			return
		}
	}
	ext := strings.ToLower(filepath.Ext(name))
	wantedType, ok := allowedTypes[ext]
	if !ok || header.Size > maxFileSize {
		http.Error(w, "허용하지 않는 형식이거나 파일이 너무 큽니다", http.StatusBadRequest)
		return
	}

	src, err := header.Open()
	if err != nil {
		http.Error(w, "파일을 읽을 수 없습니다", http.StatusBadRequest)
		return
	}
	defer src.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		http.Error(w, "파일을 읽을 수 없습니다", http.StatusBadRequest)
		return
	}
	if n == 0 {
		http.Error(w, "빈 파일은 올릴 수 없습니다", http.StatusBadRequest)
		return
	}
	detectedType := strings.SplitN(http.DetectContentType(head[:n]), ";", 2)[0]
	if detectedType != wantedType {
		http.Error(w, "확장자와 파일 내용이 일치하지 않습니다", http.StatusBadRequest)
		return
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "파일을 다시 읽을 수 없습니다", http.StatusInternalServerError)
		return
	}

	var storedName, path string
	var dst *os.File
	for attempt := 0; attempt < 3; attempt++ {
		storedName, err = newStoredName(ext)
		if err != nil {
			break
		}
		path = filepath.Join(a.uploadDir, storedName)
		dst, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if !os.IsExist(err) {
			break
		}
	}
	if err != nil {
		http.Error(w, "파일을 저장할 수 없습니다", http.StatusInternalServerError)
		return
	}
	written, copyErr := io.Copy(dst, io.LimitReader(src, maxFileSize+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || written > maxFileSize {
		os.Remove(path)
		if written > maxFileSize {
			http.Error(w, "파일은 10 MiB 이하만 올릴 수 있습니다", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "파일 저장에 실패했습니다", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	fmt.Fprintln(w, a.baseURL+"/f/"+storedName)
}

func (a *app) download(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !storedNamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(a.uploadDir, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="download`+filepath.Ext(name)+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func newStoredName(ext string) (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes[:]) + ext, nil
}

const indexHTML = `<!doctype html>
<html lang="ko">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>파일 공유 서비스</title>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 620px; margin: 4rem auto; padding: 0 1rem; line-height: 1.6; }
    form { display: grid; gap: 1rem; padding: 1.5rem; border: 1px solid #cbd5e1; border-radius: 12px; }
    label { display: grid; gap: .35rem; }
    input, button { font: inherit; padding: .6rem; }
    button { cursor: pointer; }
    a { overflow-wrap: anywhere; }
  </style>
</head>
<body>
  <h1>파일 공유 서비스</h1>
  <p>PNG, JPG, PDF, TXT 파일 한 개를 올릴 수 있습니다. 최대 크기는 10 MiB입니다.</p>
  <form id="uploadForm">
    <label>파일 <input name="file" type="file" accept=".png,.jpg,.pdf,.txt" required></label>
    <label>업로드 비밀번호 <input name="upload_key" type="password" required></label>
    <button type="submit">업로드</button>
  </form>
  <p id="status" role="status"></p>
  <p id="result" hidden>공유 링크: <a id="link"></a></p>
  <p>공유 링크를 아는 사람은 파일을 내려받을 수 있습니다. 민감한 파일은 올리지 마세요.</p>
  <script>
    const form = document.getElementById('uploadForm');
    const status = document.getElementById('status');
    const result = document.getElementById('result');
    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      result.hidden = true;
      status.textContent = '업로드 중...';
      try {
        const response = await fetch('/upload', { method: 'POST', body: new FormData(form) });
        const message = (await response.text()).trim();
        if (!response.ok) throw new Error(message);
        const link = document.getElementById('link');
        link.href = message;
        link.textContent = message;
        result.hidden = false;
        status.textContent = '업로드 완료';
        form.elements.upload_key.value = '';
      } catch (error) {
        status.textContent = error.message;
      }
    });
  </script>
</body>
</html>`

