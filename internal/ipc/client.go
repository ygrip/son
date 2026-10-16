package ipc

import (
	"bufio"
	"fmt"
	"strings"
	"time"
)

const clientTimeout = 2 * time.Second

// Send dials endpoint, sends cmd, and returns the response payload (the text
// after "OK "). An "ERROR ..." response, a dial failure, or a read timeout
// all surface as a non-nil error.
func Send(endpoint string, cmd Command) (string, error) {
	conn, err := dial(endpoint)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(clientTimeout))
	if _, err := fmt.Fprintf(conn, "%s\n", cmd); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "ERROR") {
		return "", fmt.Errorf("%s", line)
	}
	return strings.TrimPrefix(line, "OK "), nil
}
