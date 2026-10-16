// Package ipc implements Son's local-only hot-reload control channel: a
// Unix domain socket (or, on Windows, a named pipe) that lets `son org
// add`/`edit`/`remove`/`default` and `son config reload` notify a running
// `son mcp` process to reload its configuration without a restart.
// There is no TCP listener and no
// remotely reachable endpoint.
package ipc

// Command is a control-channel request verb.
type Command string

const (
	Ping         Command = "PING"
	ReloadConfig Command = "RELOAD_CONFIG"
	Status       Command = "STATUS"
	Shutdown     Command = "SHUTDOWN"
)

// StatusResponse is the JSON payload returned by a STATUS command.
type StatusResponse struct {
	PID        int    `json:"pid"`
	Generation uint64 `json:"generation"`
	DefaultOrg string `json:"defaultOrg,omitempty"`
	Orgs       int    `json:"orgs"`
}
