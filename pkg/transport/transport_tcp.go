package transport

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
)

// defaultPort is the near-universal raw printing port.
const defaultPort = "9100"

func init() {
	register("tcp", openTCP)
}

func openTCP(ctx context.Context, u *url.URL, log *slog.Logger) (Transport, error) {
	addr := u.Host
	if addr == "" {
		return nil, fmt.Errorf("tcp target %q has no host", u.String())
	}
	if u.Port() == "" {
		addr = net.JoinHostPort(addr, defaultPort)
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial %q: %w", addr, err)
	}
	log.Debug("opened tcp transport", "addr", addr)

	return conn, nil
}
