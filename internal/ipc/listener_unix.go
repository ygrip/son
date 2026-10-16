//go:build !windows

package ipc

import (
	"net"
	"os"
)

func listen(endpoint string) (net.Listener, error) {
	// Remove a stale socket file left by a process that did not shut down
	// cleanly (e.g. killed rather than cancelled); Listen fails with
	// "address already in use" otherwise.
	_ = os.Remove(endpoint)
	return net.Listen("unix", endpoint)
}
