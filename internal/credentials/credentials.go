// Package credentials resolves a domain.TokenRef into the actual secret at
// runtime. Resolved secrets must never be persisted, logged, or returned
// through JSON/MCP output — callers should use Reference/Available for any
// user-facing display.
package credentials

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

var ErrNotFound = errors.New("credential not found")
var ErrUnavailable = errors.New("credential store unavailable")

// Store is the minimal OS-credential-store surface Son needs.
type Store interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
	Delete(service, account string) error
}

type osStore struct{}

// OSStore returns a Store backed by the OS-native credential store (macOS
// Keychain, Windows Credential Manager, Linux Secret Service).
func OSStore() Store { return osStore{} }

func (osStore) Get(service, account string) (string, error) {
	value, err := keyring.Get(service, account)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("%w: %s", ErrUnavailable, err)
	}
	return value, nil
}

func (osStore) Set(service, account, secret string) error {
	if err := keyring.Set(service, account, secret); err != nil {
		return fmt.Errorf("%w: %s", ErrUnavailable, err)
	}
	return nil
}

func (osStore) Delete(service, account string) error {
	if err := keyring.Delete(service, account); err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("%w: %s", ErrUnavailable, err)
	}
	return nil
}

// Resolve returns the actual secret value ref refers to.
func Resolve(ref domain.TokenRef, store Store) (string, error) {
	switch ref.Type {
	case domain.TokenEnv:
		value := os.Getenv(ref.Value)
		if value == "" {
			return "", errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, fmt.Sprintf("environment variable %q is not set", ref.Value), fmt.Sprintf("export %s, or update the token reference with `son org edit`.", ref.Value), nil)
		}
		return value, nil
	case domain.TokenKeychain:
		service, account, ok := splitKeychainRef(ref.Value)
		if !ok {
			return "", errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, fmt.Sprintf("keychain reference %q is malformed, expected \"service/account\"", ref.Value), "", nil)
		}
		if store == nil {
			store = OSStore()
		}
		value, err := store.Get(service, account)
		if err != nil {
			return "", errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, fmt.Sprintf("keychain entry %q is not available: %s", ref.Value, err), "Run `son org edit` to re-store the token.", err)
		}
		return value, nil
	case domain.TokenPlain:
		if ref.Value == "" {
			return "", errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, "plaintext token is empty", "", nil)
		}
		return ref.Value, nil
	default:
		return "", errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, fmt.Sprintf("unknown token type %q", ref.Type), "", nil)
	}
}

// Available reports whether Resolve would succeed, without leaking the
// secret value.
func Available(ref domain.TokenRef, store Store) bool {
	_, err := Resolve(ref, store)
	return err == nil
}

// Reference returns a safe display string for ref: the env var name or
// keychain reference, never a plaintext secret.
func Reference(ref domain.TokenRef) string {
	if ref.Type == domain.TokenPlain {
		return "[REDACTED]"
	}
	return ref.Value
}

func splitKeychainRef(value string) (service, account string, ok bool) {
	idx := strings.Index(value, "/")
	if idx <= 0 || idx == len(value)-1 {
		return "", "", false
	}
	return value[:idx], value[idx+1:], true
}
