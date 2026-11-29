package fbhttp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/share"
	"github.com/filebrowser/filebrowser/v2/users"
	"github.com/spf13/afero"
)

// Shorten only incoming-body deadlines, leaving real TCP writes and their
// deadlines untouched. Pacing makes even a small file outlast the read limit.
type pacedDownloadResponse struct {
	http.ResponseWriter
	readLimit time.Duration
	pause     time.Duration
}

func (w *pacedDownloadResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *pacedDownloadResponse) SetReadDeadline(at time.Time) error {
	if !at.IsZero() && w.readLimit > 0 {
		at = time.Now().Add(w.readLimit)
	}
	return http.NewResponseController(w.ResponseWriter).SetReadDeadline(at)
}

func (w *pacedDownloadResponse) Write(body []byte) (int, error) {
	total := 0
	for len(body) > 0 {
		chunk := min(len(body), 4096)
		time.Sleep(w.pause)
		n, err := w.ResponseWriter.Write(body[:chunk])
		total += n
		body = body[n:]
		if err != nil {
			return total, err
		}
		if n != chunk {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

func TestDownloadOutlastsRequestReadDeadline(t *testing.T) {
	for _, entry := range []struct {
		name                 string
		public, proxy, http2 bool
	}{
		{name: "private-http1"},
		{name: "public-http1", public: true},
		{name: "private-proxied", proxy: true},
		{name: "private-http2", http2: true},
	} {
		t.Run(entry.name, func(t *testing.T) {
			exerciseDownloadReadDeadline(t, entry.public, entry.proxy, entry.http2, 80*time.Millisecond, 2*time.Millisecond, 512<<10)
		})
	}
}

func TestDownloadOutlastsRealOneMinuteReadDeadline(t *testing.T) {
	if os.Getenv("FILEBROWSER_TEST_LONG_DOWNLOAD") != "1" {
		t.Skip("set FILEBROWSER_TEST_LONG_DOWNLOAD=1 for the real >60-second transfer")
	}
	exerciseDownloadReadDeadline(t, false, false, false, 0, 250*time.Millisecond, 1<<20)
}

func exerciseDownloadReadDeadline(t *testing.T, public, proxy, http2 bool, readLimit, pause time.Duration, size int) {
	t.Helper()
	st, handler := sessionFixture(t)
	u, err := st.Users.Get("", false, uint(1))
	if err != nil {
		t.Fatal(err)
	}
	u.Perm.Share = true
	if err := st.Users.Update(u, "Perm"); err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("0123456789abcdef"), size/16)
	if err := afero.WriteFile(u.Fs, "/duration.bin", payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.Share.Save(&share.Link{Hash: "download-duration", Path: "/duration.bin", UserID: 1}); err != nil {
		t.Fatal(err)
	}
	token, _ := sessionLogin(t, handler)
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(&pacedDownloadResponse{ResponseWriter: w, readLimit: readLimit, pause: pause}, r)
	}))
	origin.EnableHTTP2 = http2
	if http2 {
		origin.StartTLS()
	} else {
		origin.Start()
	}
	defer origin.Close()
	serverURL := origin.URL
	client := origin.Client()
	if proxy {
		target, _ := url.Parse(origin.URL)
		reverseProxy := httputil.NewSingleHostReverseProxy(target)
		reverseProxy.FlushInterval = -1
		server := httptest.NewServer(reverseProxy)
		defer server.Close()
		serverURL, client = server.URL, server.Client()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	endpoint := "/app/api/raw/duration.bin"
	if public {
		endpoint = "/app/api/public/dl/download-duration"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, serverURL+endpoint, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if !public {
		req.Header.Set("X-Auth", token)
	}
	started := time.Now()
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength != int64(len(payload)) {
		t.Fatalf("status=%d, length=%d", response.StatusCode, response.ContentLength)
	}
	if http2 && response.ProtoMajor != 2 {
		t.Fatal("HTTP/2 was not exercised")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, response.Body)
	if err != nil || n != int64(len(payload)) {
		t.Fatalf("active download interrupted after %s: got %d/%d bytes: %v", time.Since(started), n, len(payload), err)
	}
	want := sha256.Sum256(payload)
	if !bytes.Equal(hash.Sum(nil), want[:]) {
		t.Fatal("download contents changed")
	}
	if readLimit == 0 && time.Since(started) <= time.Minute {
		t.Fatal("long transfer did not cross the real deadline")
	}
	t.Logf("completed %d bytes in %s, beyond incoming-body deadline", n, time.Since(started))
}

type virtualLargeDownloadFS struct {
	afero.Fs
	size int64
}

func (fs *virtualLargeDownloadFS) Open(name string) (afero.File, error) {
	file, err := fs.Fs.Open(name)
	if err != nil {
		return nil, err
	}
	return &virtualLargeDownloadFile{File: file, size: fs.size}, nil
}

// Model a multi-GiB seekable file without allocating its contents or consuming
// several GiB of test disk space. Only requested ranges are generated.
type virtualLargeDownloadFile struct {
	afero.File
	size, offset int64
}

func (f *virtualLargeDownloadFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += f.offset
	case io.SeekEnd:
		offset += f.size
	case io.SeekStart:
	default:
		return 0, os.ErrInvalid
	}
	if offset < 0 {
		return 0, os.ErrInvalid
	}
	f.offset = offset
	return offset, nil
}

func (f *virtualLargeDownloadFile) Read(body []byte) (int, error) {
	if f.offset >= f.size {
		return 0, io.EOF
	}
	n := int(min(int64(len(body)), f.size-f.offset))
	for i := range body[:n] {
		body[i] = byte((f.offset + int64(i)) % 251)
	}
	f.offset += int64(n)
	return n, nil
}

func largeRangeBytes(start int64, size int) []byte {
	body := make([]byte, size)
	for i := range body {
		body[i] = byte((start + int64(i)) % 251)
	}
	return body
}

func TestLargeDownloadRangeAndIfRange(t *testing.T) {
	const size int64 = 3 << 30
	backing := afero.NewMemMapFs()
	if err := afero.WriteFile(backing, "/large.bin", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC)
	file := &files.FileInfo{Fs: &virtualLargeDownloadFS{Fs: backing, size: size}, Path: "/large.bin", Name: "large.bin", ModTime: modified, Size: size}
	d := &data{settings: &settings.Settings{}, user: &users.User{ID: 1, Perm: users.Permissions{Download: true}}, downloads: downloadTestController(0)}
	handler := withDownload(func(w http.ResponseWriter, r *http.Request, _ *data) (int, error) { return rawFileHandler(w, r, file) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = handler(w, r, d) }))
	defer server.Close()

	for _, entry := range []struct {
		name, method, rangeHeader, ifRange string
		status                             int
		start                              int64
		length                             int
	}{
		{name: "head", method: http.MethodHead, status: 200},
		{name: "cross-two-gib", rangeHeader: fmt.Sprintf("bytes=%d-%d", (2<<30)-16, (2<<30)+31), status: 206, start: (2 << 30) - 16, length: 48},
		{name: "suffix", rangeHeader: "bytes=-4096", status: 206, start: size - 4096, length: 4096},
		{name: "open-ended", rangeHeader: fmt.Sprintf("bytes=%d-", size-4096), status: 206, start: size - 4096, length: 4096},
		{name: "matching-if-range", rangeHeader: fmt.Sprintf("bytes=%d-", size-4096), ifRange: modified.Format(http.TimeFormat), status: 206, start: size - 4096, length: 4096},
		{name: "stale-if-range", rangeHeader: "bytes=0-15", ifRange: modified.Add(-time.Hour).Format(http.TimeFormat), status: 200},
		{name: "unknown-etag", rangeHeader: "bytes=0-15", ifRange: `"unknown-version"`, status: 200},
		{name: "unsatisfiable", rangeHeader: fmt.Sprintf("bytes=%d-", size), status: 416},
	} {
		t.Run(entry.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			method := entry.method
			if method == "" {
				method = http.MethodGet
			}
			req, err := http.NewRequestWithContext(ctx, method, server.URL+"/large.bin", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Range", entry.rangeHeader)
			req.Header.Set("If-Range", entry.ifRange)
			response, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != entry.status {
				t.Fatalf("status=%d, want %d", response.StatusCode, entry.status)
			}
			if entry.status == http.StatusOK {
				if response.ContentLength != size {
					t.Fatalf("large Content-Length=%d, want %d", response.ContentLength, size)
				}
				if response.Header.Get("Accept-Ranges") != "bytes" {
					t.Fatal("missing byte-range support")
				}
				// For stale validators the correct response is the entire file,
				// not a partial response. Cancel after headers instead of reading GiB.
				cancel()
				return
			}
			if entry.status == http.StatusRequestedRangeNotSatisfiable {
				if response.Header.Get("Content-Range") != "bytes */"+strconv.FormatInt(size, 10) {
					t.Fatal("missing unsatisfiable range size")
				}
				return
			}
			wantRange := fmt.Sprintf("bytes %d-%d/%d", entry.start, entry.start+int64(entry.length)-1, size)
			if response.Header.Get("Content-Range") != wantRange || response.ContentLength != int64(entry.length) {
				t.Fatalf("invalid range metadata: %v", response.Header)
			}
			body, err := io.ReadAll(response.Body)
			if err != nil || !bytes.Equal(body, largeRangeBytes(entry.start, entry.length)) {
				t.Fatalf("range contents: length=%d, error=%v", len(body), err)
			}
		})
	}

	t.Run("multipart", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, server.URL+"/large.bin", http.NoBody)
		req.Header.Set("Range", fmt.Sprintf("bytes=0-15,%d-%d", size-16, size-1))
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		media, params, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
		if err != nil || response.StatusCode != 206 || media != "multipart/byteranges" {
			t.Fatalf("multipart headers: %v, %v", response.Header, err)
		}
		reader := multipart.NewReader(response.Body, params["boundary"])
		for _, start := range []int64{0, size - 16} {
			part, err := reader.NextPart()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(part)
			if err != nil || !bytes.Equal(body, largeRangeBytes(start, 16)) || part.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", start, start+15, size) {
				t.Fatalf("multipart range at %d: %v", start, err)
			}
		}
		if _, err := reader.NextPart(); err != io.EOF {
			t.Fatalf("unexpected extra multipart part: %v", err)
		}
	})
}

func TestPrivateAndPublicDownloadResume(t *testing.T) {
	st, handler := sessionFixture(t)
	u, err := st.Users.Get("", false, uint(1))
	if err != nil {
		t.Fatal(err)
	}
	u.Perm.Share = true
	if err := st.Users.Update(u, "Perm"); err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("resume-data:"), 1024)
	if err := afero.WriteFile(u.Fs, "/resume.bin", payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.Share.Save(&share.Link{Hash: "resume-public", Path: "/resume.bin", UserID: 1}); err != nil {
		t.Fatal(err)
	}
	token, _ := sessionLogin(t, handler)
	server := httptest.NewServer(handler)
	defer server.Close()
	for _, endpoint := range []string{"/app/api/raw/resume.bin", "/app/api/public/dl/resume-public"} {
		t.Run(endpoint, func(t *testing.T) {
			var combined []byte
			var modified string
			for part, rangeHeader := range []string{"bytes=0-4095", "bytes=4096-"} {
				req, _ := http.NewRequest(http.MethodGet, server.URL+endpoint, http.NoBody)
				if !strings.Contains(endpoint, "/public/") {
					req.Header.Set("X-Auth", token)
				}
				req.Header.Set("Range", rangeHeader)
				if part > 0 {
					req.Header.Set("If-Range", modified)
				}
				response, err := server.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				modified = response.Header.Get("Last-Modified")
				body, readErr := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if readErr != nil || response.StatusCode != 206 || modified == "" {
					t.Fatalf("resume part %d: status=%d, error=%v", part, response.StatusCode, readErr)
				}
				combined = append(combined, body...)
			}
			if !bytes.Equal(combined, payload) {
				t.Fatal("resumed file content changed")
			}
		})
	}
}

func TestIncompleteRequestBodiesStillTimeOut(t *testing.T) {
	for _, entry := range []struct {
		name, method, path string
		status             int
		called             bool
	}{
		{"metadata", http.MethodPost, "/api/users", http.StatusRequestEntityTooLarge, false},
		{"upload", http.MethodPost, "/api/resources/file", http.StatusRequestTimeout, true},
		{"tus", http.MethodPatch, "/api/tus/file", http.StatusRequestTimeout, true},
	} {
		t.Run(entry.name, func(t *testing.T) {
			called := make(chan struct{}, 1)
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called <- struct{}{}
				if _, err := io.ReadAll(r.Body); err != nil {
					http.Error(w, "body timed out", http.StatusRequestTimeout)
					return
				}
				w.WriteHeader(http.StatusOK)
			})
			handler := requestLimits(next, &settings.Server{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handler.ServeHTTP(&pacedDownloadResponse{ResponseWriter: w, readLimit: 80 * time.Millisecond}, r)
			}))
			defer server.Close()
			conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			// Advertise eight bytes, send only one and leave the connection open.
			if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: example.test\r\nContent-Length: 8\r\nConnection: close\r\n\r\nx", entry.method, entry.path); err != nil {
				t.Fatal(err)
			}
			response, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != entry.status {
				t.Fatalf("status=%d, want %d", response.StatusCode, entry.status)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			select {
			case <-called:
				if !entry.called {
					t.Fatal("incomplete metadata body reached the handler")
				}
			default:
				if entry.called {
					t.Fatal("streaming body was not read by the handler")
				}
			}
		})
	}
}

type stalledDownloadResponse struct {
	http.ResponseWriter
	failure chan error
}

func (w *stalledDownloadResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *stalledDownloadResponse) SetWriteDeadline(at time.Time) error {
	if !at.IsZero() {
		at = time.Now().Add(80 * time.Millisecond)
	}
	return http.NewResponseController(w.ResponseWriter).SetWriteDeadline(at)
}

func (w *stalledDownloadResponse) Write(body []byte) (int, error) {
	n, err := w.ResponseWriter.Write(body)
	if err != nil {
		select {
		case w.failure <- err:
		default:
		}
	}
	return n, err
}

func TestDownloadStillTimesOutStalledClient(t *testing.T) {
	const size int64 = 3 << 30
	failure := make(chan error, 1)
	done := make(chan struct{})
	d := &data{settings: &settings.Settings{}, user: &users.User{ID: 1, Perm: users.Permissions{Download: true}}, downloads: downloadTestController(0)}
	content := withDownload(func(w http.ResponseWriter, _ *http.Request, _ *data) (int, error) {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		_, err := io.Copy(w, &virtualLargeDownloadFile{size: size})
		return 0, err
	})
	handler := requestLimits(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = content(w, r, d) }), &settings.Server{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		handler.ServeHTTP(&stalledDownloadResponse{ResponseWriter: w, failure: failure}, r)
	}))
	defer server.Close()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, "GET /api/raw/stalled HTTP/1.1\r\nHost: example.test\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 {
		t.Fatalf("status=%d", response.StatusCode)
	}
	// Read the headers, then stop consuming the body entirely. The socket send
	// buffer fills; the write-idle deadline must still terminate this transfer.
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stalled client kept the download alive")
	}
	_ = conn.Close()
	_ = response.Body.Close()
	select {
	case err := <-failure:
		var timeout net.Error
		if !errors.As(err, &timeout) || !timeout.Timeout() {
			t.Fatalf("expected write timeout, got %v", err)
		}
	default:
		t.Fatal("download stopped without a write timeout")
	}
}
