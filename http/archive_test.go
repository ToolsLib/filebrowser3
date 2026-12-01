package fbhttp

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/dsnet/compress/bzip2"
	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/zstd"
	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz"
)

var downloadArchiveFormats = []string{"zip", "tar", "targz", "tarbz2", "tarxz", "tarlz4", "tarsz", "tarbr", "tarzst"}

func TestDownloadArchiveUsesCapturedFileSize(t *testing.T) {
	for _, format := range []archiveFormat{"zip", "tar"} {
		t.Run(string(format), func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "changing.txt")
			if err := os.WriteFile(name, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(name)
			if err != nil {
				t.Fatal(err)
			}
			entry := archiveEntry{FileInfo: info, NameInArchive: "changing.txt", Open: func() (fs.File, error) { return os.Open(name) }}
			if err := os.WriteFile(name, []byte("old-and-growing"), 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := format.Archive(context.Background(), &output, []archiveEntry{entry}); err != nil {
				t.Fatalf("growing source: %v", err)
			}
			var content []byte
			if format == "zip" {
				archive, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
				if err != nil {
					t.Fatal(err)
				}
				reader, err := archive.File[0].Open()
				if err != nil {
					t.Fatal(err)
				}
				content, err = io.ReadAll(reader)
				closeErr := reader.Close()
				if err != nil || closeErr != nil {
					t.Fatalf("ZIP content: %v, %v", err, closeErr)
				}
			} else {
				reader := tar.NewReader(bytes.NewReader(output.Bytes()))
				if _, err := reader.Next(); err != nil {
					t.Fatal(err)
				}
				content, err = io.ReadAll(reader)
				if err != nil {
					t.Fatal(err)
				}
			}
			if string(content) != "old" {
				t.Fatalf("read beyond snapshot: %q", content)
			}
			if err := os.WriteFile(name, []byte("x"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := format.Archive(context.Background(), io.Discard, []archiveEntry{entry}); !errors.Is(err, io.EOF) {
				t.Fatalf("shrinking source was not rejected: %v", err)
			}
		})
	}
}

func archiveTestEntries(t *testing.T, data []byte) []archiveEntry {
	t.Helper()
	fixture := fstest.MapFS{
		"folder":              &fstest.MapFile{Mode: fs.ModeDir | 0755},
		"folder/hello-世界.txt": &fstest.MapFile{Data: data, Mode: 0644, ModTime: time.Unix(1_700_000_000, 0)},
	}
	var result []archiveEntry
	for _, name := range []string{"folder", "folder/hello-世界.txt"} {
		info, err := fs.Stat(fixture, name)
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, archiveEntry{FileInfo: info, NameInArchive: name, Open: func() (fs.File, error) { return fixture.Open(name) }})
	}
	return result
}

func archiveTestTarReader(t *testing.T, format string, data []byte) io.Reader {
	t.Helper()
	reader := bytes.NewReader(data)
	switch format {
	case "tar":
		return reader
	case "targz":
		r, err := gzip.NewReader(reader)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Close() })
		return r
	case "tarbz2":
		r, err := bzip2.NewReader(reader, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Close() })
		return r
	case "tarxz":
		r, err := xz.NewReader(reader)
		if err != nil {
			t.Fatal(err)
		}
		return r
	case "tarlz4":
		return lz4.NewReader(reader)
	case "tarsz":
		return s2.NewReader(reader)
	case "tarbr":
		return brotli.NewReader(reader)
	case "tarzst":
		r, err := zstd.NewReader(reader, zstd.WithDecoderConcurrency(1))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		return r
	default:
		t.Fatalf("unexpected format %s", format)
		return nil
	}
}

func TestDownloadArchiveFormatsRoundTrip(t *testing.T) {
	payload := []byte(strings.Repeat("Unicode content 世界\n", 500))
	for _, format := range downloadArchiveFormats {
		t.Run(format, func(t *testing.T) {
			ext, archiver, err := parseQueryAlgorithm(httptest.NewRequest("GET", "/?algo="+format, nil))
			if err != nil || ext == "" {
				t.Fatalf("format selection: %q, %v", ext, err)
			}
			var output bytes.Buffer
			if err := archiver.Archive(context.Background(), &output, archiveTestEntries(t, payload)); err != nil {
				t.Fatal(err)
			}
			if format == "zip" {
				archive, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
				if err != nil {
					t.Fatal(err)
				}
				if len(archive.File) != 2 || archive.File[0].Name != "folder/" || !archive.File[0].FileInfo().IsDir() {
					t.Fatal("directory entry missing")
				}
				file := archive.File[1]
				if file.Name != "folder/hello-世界.txt" || !file.Modified.Equal(time.Unix(1_700_000_000, 0)) {
					t.Fatal("file metadata changed")
				}
				reader, err := file.Open()
				if err != nil {
					t.Fatal(err)
				}
				contents, err := io.ReadAll(reader)
				closeErr := reader.Close()
				if err != nil || closeErr != nil || !bytes.Equal(contents, payload) {
					t.Fatalf("file content: %v, %v", err, closeErr)
				}
				return
			}
			reader := tar.NewReader(archiveTestTarReader(t, format, output.Bytes()))
			header, err := reader.Next()
			if err != nil || header.Name != "folder" || header.Typeflag != tar.TypeDir {
				t.Fatalf("directory entry: %v", err)
			}
			header, err = reader.Next()
			if err != nil || header.Name != "folder/hello-世界.txt" || header.Mode != 0644 || !header.ModTime.Equal(time.Unix(1_700_000_000, 0)) {
				t.Fatalf("file metadata: %v", err)
			}
			contents, err := io.ReadAll(reader)
			if err != nil || !bytes.Equal(contents, payload) {
				t.Fatalf("file content: %v", err)
			}
			if _, err := reader.Next(); !errors.Is(err, io.EOF) {
				t.Fatalf("archive end: %v", err)
			}
		})
	}
	for _, alias := range []string{"", "true"} {
		ext, format, err := parseQueryAlgorithm(httptest.NewRequest("GET", "/?algo="+alias, nil))
		if err != nil || ext != ".zip" || format != "zip" {
			t.Fatalf("legacy ZIP alias %q changed", alias)
		}
	}
}

type archiveCancelFile struct {
	fs.File
	cancel context.CancelFunc
	closed bool
	read   int
}

func (f *archiveCancelFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	f.read += n
	f.cancel()
	return n, err
}
func (f *archiveCancelFile) Close() error { f.closed = true; return f.File.Close() }

type archiveFailedWriter struct{}

func (archiveFailedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestDownloadArchiveCancellationAndFinalizationErrors(t *testing.T) {
	for _, name := range downloadArchiveFormats {
		t.Run(name, func(t *testing.T) {
			format := archiveFormat(name)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			entry := archiveTestEntries(t, bytes.Repeat([]byte("x"), 1<<20))[1]
			open, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			file := &archiveCancelFile{File: open, cancel: cancel}
			entry.Open = func() (fs.File, error) { return file, nil }
			if err := format.Archive(ctx, io.Discard, []archiveEntry{entry}); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation: %v", err)
			}
			if !file.closed || file.read > 32*1024 {
				t.Fatalf("source not closed or read past cancellation: closed=%v bytes=%d", file.closed, file.read)
			}
			// With no entries, writes happen during archive/compressor close.
			if err := format.Archive(context.Background(), archiveFailedWriter{}, nil); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("finalization failure was lost: %v", err)
			}
		})
	}
}
