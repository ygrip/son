//go:build windows

package ipc

import (
	"context"
	"net"

	winio "github.com/Microsoft/go-winio"
)

func dial(endpoint string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), clientTimeout)
	defer cancel()
	return winio.DialPipeContext(ctx, endpoint)
}
