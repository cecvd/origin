package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestMedia(t *testing.T) (string, []byte) {
	t.Helper()

	dir := t.TempDir()
	chunkDir := filepath.Join(dir, "v001", "1000")
	if err := os.MkdirAll(chunkDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	chunkData := bytes.Repeat([]byte("A"), 1024)
	if err := os.WriteFile(filepath.Join(chunkDir, "chunk_0.m4s"), chunkData, 0o644); err != nil {
		t.Fatalf("write chunk: %v", err)
	}
	if err := os.WriteFile(filepath.Join(chunkDir, "init.mp4"), []byte("INITDATA"), 0o644); err != nil {
		t.Fatalf("write init.mp4: %v", err)
	}
	playlist := "#EXTM3U\n#EXT-X-VERSION:7\n#EXTINF:4.000000,\nchunk_0.m4s\n#EXT-X-ENDLIST\n"
	if err := os.WriteFile(filepath.Join(chunkDir, "playlist.m3u8"), []byte(playlist), 0o644); err != nil {
		t.Fatalf("write playlist: %v", err)
	}

	return dir, chunkData
}

func newTestServer(t *testing.T, mediaDir string) (*Server, *bytes.Buffer) {
	t.Helper()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	srv, err := New(mediaDir, logger)
	if err != nil {
		t.Fatalf("server.New() error: %v", err)
	}
	return srv, &logBuf
}

func TestServeChunkAndRange(t *testing.T) {
	dir, chunkData := setupTestMedia(t)
	srv, _ := newTestServer(t, dir)

	// GET existing chunk returns 200 with exact size and Content-Type.
	req := httptest.NewRequest(http.MethodGet, "/videos/v001/1000/chunk_0.m4s", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET chunk status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Length"); got != "1024" {
		t.Fatalf("Content-Length = %q, want %q", got, "1024")
	}
	if got := rec.Header().Get("Content-Type"); got != "video/iso.segment" {
		t.Fatalf("Content-Type = %q, want %q", got, "video/iso.segment")
	}
	if !bytes.Equal(rec.Body.Bytes(), chunkData) {
		t.Fatalf("body length = %d, want %d", rec.Body.Len(), len(chunkData))
	}

	// HEAD returns 200 with Content-Length and empty body.
	headReq := httptest.NewRequest(http.MethodHead, "/videos/v001/1000/chunk_0.m4s", nil)
	headRec := httptest.NewRecorder()
	srv.ServeHTTP(headRec, headReq)

	if headRec.Code != http.StatusOK {
		t.Fatalf("HEAD chunk status = %d, want 200", headRec.Code)
	}
	if got := headRec.Header().Get("Content-Length"); got != "1024" {
		t.Fatalf("HEAD Content-Length = %q, want %q", got, "1024")
	}
	if headRec.Body.Len() != 0 {
		t.Fatalf("HEAD body should be empty, got %d bytes", headRec.Body.Len())
	}

	// Range request returns 206 Partial Content with 100 bytes.
	rangeReq := httptest.NewRequest(http.MethodGet, "/videos/v001/1000/chunk_0.m4s", nil)
	rangeReq.Header.Set("Range", "bytes=0-99")
	rangeRec := httptest.NewRecorder()
	srv.ServeHTTP(rangeRec, rangeReq)

	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("Range status = %d, want 206", rangeRec.Code)
	}
	if got := rangeRec.Header().Get("Content-Range"); got != "bytes 0-99/1024" {
		t.Fatalf("Content-Range = %q, want %q", got, "bytes 0-99/1024")
	}
	if rangeRec.Body.Len() != 100 {
		t.Fatalf("Range body length = %d, want 100", rangeRec.Body.Len())
	}
}

func TestServePlaylistAndInit(t *testing.T) {
	dir, _ := setupTestMedia(t)
	srv, _ := newTestServer(t, dir)

	cases := []struct {
		path string
		want string
	}{
		{"/videos/v001/1000/playlist.m3u8", "application/vnd.apple.mpegurl"},
		{"/videos/v001/1000/init.mp4", "video/mp4"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != tc.want {
			t.Fatalf("%s Content-Type = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestValidationAndErrors(t *testing.T) {
	dir, _ := setupTestMedia(t)
	srv, logBuf := newTestServer(t, dir)

	cases := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{"missing chunk", "/videos/v001/1000/chunk_99.m4s", http.StatusNotFound},
		{"missing video", "/videos/v999/1000/chunk_0.m4s", http.StatusNotFound},
		{"missing valid bitrate dir", "/videos/v001/4000/chunk_0.m4s", http.StatusNotFound},
		{"bad bitrate numeric", "/videos/v001/777/chunk_0.m4s", http.StatusBadRequest},
		{"bad bitrate alpha", "/videos/v001/hd/chunk_0.m4s", http.StatusBadRequest},
		{"bad chunk non-numeric", "/videos/v001/1000/chunk_abc.m4s", http.StatusBadRequest},
		{"bad chunk negative", "/videos/v001/1000/chunk_-1.m4s", http.StatusBadRequest},
		{"bad chunk empty", "/videos/v001/1000/chunk_.m4s", http.StatusBadRequest},
		{"bad filename", "/videos/v001/1000/secret.txt", http.StatusBadRequest},
		{"unknown root path", "/unknown", http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			var payload map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("expected JSON error body, got %q: %v", rec.Body.String(), err)
			}
			if payload["error"] == "" {
				t.Fatalf("expected non-empty error field in %v", payload)
			}
		})
	}

	if !strings.Contains(logBuf.String(), `"level":"WARN"`) {
		t.Fatalf("expected WARN log entries for 400/404 responses, got %q", logBuf.String())
	}
}

func TestPathTraversalRejected(t *testing.T) {
	dir, _ := setupTestMedia(t)
	srv, logBuf := newTestServer(t, dir)

	paths := []string{
		"/videos/../../etc/passwd",
		"/videos/v001/1000/../../etc/passwd",
		"/videos/v001/1000/%2e%2e/secret",
		"/videos/v001%2f..%2fsecret/1000/chunk_0.m4s",
		`/videos/v001/1000/..\secret`,
	}

	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
				t.Fatalf("traversal path %q got status %d, want 400 or 404", p, rec.Code)
			}
		})
	}

	if !strings.Contains(logBuf.String(), "path traversal attempt") {
		t.Fatalf("expected path traversal warning log, got %q", logBuf.String())
	}
}

func TestCountVideos(t *testing.T) {
	dir, _ := setupTestMedia(t)
	if err := os.MkdirAll(filepath.Join(dir, "v002"), 0o755); err != nil {
		t.Fatalf("mkdir v002: %v", err)
	}
	// Hidden dir and regular file should be ignored.
	if err := os.MkdirAll(filepath.Join(dir, ".hidden"), 0o755); err != nil {
		t.Fatalf("mkdir .hidden: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	count, err := CountVideos(dir)
	if err != nil {
		t.Fatalf("CountVideos unexpected error: %v", err)
	}
	if count != 2 {
		t.Fatalf("CountVideos = %d, want 2", count)
	}

	if _, err := CountVideos(filepath.Join(dir, "does-not-exist")); err == nil {
		t.Fatalf("expected error for missing directory")
	}
}
