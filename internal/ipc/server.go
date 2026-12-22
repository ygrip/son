package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ygrip/son/internal/configstore"
	"github.com/ygrip/son/internal/errs"
)

// Server accepts control-channel connections and serves them against store.
type Server struct {
	listener   net.Listener
	store      *configstore.Store
	onShutdown func()
	closing    chan struct{}
	closeOnce  sync.Once
}

// Serve starts listening on endpoint (a Unix socket path, or a Windows named
// pipe name) and serves connections in the background until Close is
// called or ctx is cancelled. onShutdown, if non-nil, runs in its own
// goroutine when a SHUTDOWN command is received.
func Serve(ctx context.Context, store *configstore.Store, endpoint string, onShutdown func()) (*Server, error) {
	listener, err := listen(endpoint)
	if err != nil {
		return nil, errs.Wrap(errs.Local, "start control channel listener", "", err)
	}
	server := &Server{listener: listener, store: store, onShutdown: onShutdown, closing: make(chan struct{})}
	go server.acceptLoop(ctx)
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	return server, nil
}

// Close stops accepting new connections and closes the listener.
func (s *Server) Close() error {
	var err error
	s.closeOnce.Do(func() {
		close(s.closing)
		err = s.listener.Close()
	})
	return err
}

func (s *Server) acceptLoop(ctx context.Context) {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.closing:
				return
			default:
			}
			if ctx.Err() != nil {
				return
			}
			continue
		}
		go s.handle(ctx, conn)
	}
}

func (s *Server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	command := Command(strings.TrimSpace(line))
	switch command {
	case Ping:
		fmt.Fprint(conn, "OK PONG\n")
	case Status:
		snapshot := s.store.Current()
		payload, _ := json.Marshal(StatusResponse{
			PID:        os.Getpid(),
			Generation: snapshot.Generation,
			DefaultOrg: snapshot.File.DefaultOrg,
			Orgs:       len(snapshot.File.Orgs),
		})
		fmt.Fprintf(conn, "OK %s\n", payload)
	case ReloadConfig:
		if err := s.store.Reload(ctx); err != nil {
			fmt.Fprintf(conn, "ERROR %s %s\n", errs.CodeOf(err), oneLine(errs.Redact(err.Error())))
			return
		}
		fmt.Fprint(conn, "OK RELOADED\n")
	case Shutdown:
		fmt.Fprint(conn, "OK SHUTTING_DOWN\n")
		if s.onShutdown != nil {
			go s.onShutdown()
		}
	default:
		fmt.Fprintf(conn, "ERROR UNKNOWN_COMMAND %s\n", command)
	}
}

func oneLine(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "\n", " "), "\r", " ")
}
