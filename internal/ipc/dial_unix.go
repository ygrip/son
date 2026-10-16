//go:build !windows

package ipc

import (
	"net"
)

func dial(endpoint string) (net.Conn, error) {
	return net.DialTimeout("unix", endpoint, clientTimeout)
}
