package fbhttp

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/andybalholm/brotli"
	"github.com/dsnet/compress/bzip2"
	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/zstd"
	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz"
)

type archiveEntry struct {
	fs.FileInfo
	NameInArchive string
	Open          func() (fs.File, error)
}

type archiveFormat string

func parseQueryAlgorithm(r *http.Request) (string, archiveFormat, error) {
	format := r.URL.Query().Get("algo")
	switch format {
	case "zip", "true", "":
		return ".zip", "zip", nil
	case "tar":
		return ".tar", "tar", nil
	case "targz", "tarbz2", "tarxz", "tarlz4", "tarsz", "tarbr", "tarzst":
		return ".tar." + strings.TrimPrefix(format, "tar"), archiveFormat(format), nil
	default:
		return "", "", errors.New("format not implemented")
	}
}

// Archive only writes the formats exposed by the download API. No archive
// extraction, format detection, RAR or 7z registration is needed in the server.
func (format archiveFormat) Archive(ctx context.Context, output io.Writer, files []archiveEntry) (result error) {
	output = archiveContextWriter{ctx, output}
	if format == "zip" {
		return writeZipArchive(ctx, output, files)
	}
	compressor, err := format.compressor(output)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, compressor.Close()) }()
	return writeTarArchive(ctx, compressor, files)
}

type archivePlainWriter struct{ io.Writer }

func (archivePlainWriter) Close() error { return nil }

func (format archiveFormat) compressor(w io.Writer) (io.WriteCloser, error) {
	switch format {
	case "tar":
		return archivePlainWriter{w}, nil
	case "targz":
		return gzip.NewWriter(w), nil
	case "tarbz2":
		return bzip2.NewWriter(w, nil)
	case "tarxz":
		return xz.NewWriter(w)
	case "tarlz4":
		return lz4.NewWriter(w), nil
	case "tarsz":
		return s2.NewWriter(w, s2.WriterSnappyCompat(), s2.WriterConcurrency(1)), nil
	case "tarbr":
		return brotli.NewWriter(w), nil
	case "tarzst":
		return zstd.NewWriter(w, zstd.WithEncoderConcurrency(1))
	default:
		return nil, errors.New("format not implemented")
	}
}

type archiveContextWriter struct {
	ctx context.Context
	io.Writer
}

func (w archiveContextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}

type archiveContextReader struct {
	ctx context.Context
	io.Reader
}

func (r archiveContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func copyArchiveEntry(ctx context.Context, output io.Writer, entry archiveEntry) error {
	if entry.IsDir() {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := entry.Open()
	if err != nil {
		return err
	}
	// Retain the manifest's size snapshot when a source grows while streaming;
	// TAR headers already declare that size, and ZIP must use the same boundary.
	_, copyErr := io.CopyN(output, archiveContextReader{ctx, file}, entry.Size())
	return errors.Join(ctx.Err(), copyErr, file.Close())
}

func writeZipArchive(ctx context.Context, output io.Writer, files []archiveEntry) (result error) {
	writer := zip.NewWriter(output)
	defer func() { result = errors.Join(result, writer.Close()) }()
	for _, entry := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(entry.FileInfo)
		if err != nil {
			return err
		}
		header.Name = entry.NameInArchive
		if entry.IsDir() {
			header.Name = strings.TrimSuffix(header.Name, "/") + "/"
		} else {
			header.Method = zip.Deflate
		}
		fileWriter, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		if err := copyArchiveEntry(ctx, fileWriter, entry); err != nil {
			return fmt.Errorf("archive %s: %w", entry.NameInArchive, err)
		}
	}
	return nil
}

func writeTarArchive(ctx context.Context, output io.Writer, files []archiveEntry) (result error) {
	writer := tar.NewWriter(output)
	defer func() { result = errors.Join(result, writer.Close()) }()
	for _, entry := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(entry.FileInfo, "")
		if err != nil {
			return err
		}
		header.Name = entry.NameInArchive
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		if err := copyArchiveEntry(ctx, writer, entry); err != nil {
			return fmt.Errorf("archive %s: %w", entry.NameInArchive, err)
		}
	}
	return nil
}
