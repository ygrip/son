//go:build windows

package ipc

import (
	"net"

	winio "github.com/Microsoft/go-winio"
)

func listen(endpoint string) (net.Listener, error) {
	return winio.ListenPipe(endpoint, nil)
}
