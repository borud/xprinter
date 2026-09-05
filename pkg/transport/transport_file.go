package transport

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
)

func init() {
	register("file", openFile)
}

// fileTransport writes a job to a regular file. It exists for dry runs and for
// tests, and cannot be read from.
type fileTransport struct {
	f *os.File
}

func openFile(_ context.Context, u *url.URL, log *slog.Logger) (Transport, error) {
	path := u.Path
	if path == "" {
		path = u.Opaque
	}

	// #nosec G304 G703 -- the path is the target the user asked for. This is a
	// CLI library with no privilege boundary between caller and filesystem.
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create %q: %w", path, err)
	}
	log.Debug("opened file transport", "path", path)

	return &fileTransport{f: f}, nil
}

func (t *fileTransport) Write(p []byte) (int, error) {
	return t.f.Write(p)
}

func (t *fileTransport) Read([]byte) (int, error) {
	return 0, ErrReadNotSupported
}

func (t *fileTransport) Close() error {
	return t.f.Close()
}
