package credentials

import (
	"strings"
	"testing"

	"github.com/ygrip/son/internal/domain"
)

func TestResolveEnvAvailable(t *testing.T) {
	t.Setenv("SON_TEST_TOKEN", "super-secret")
	ref := domain.TokenRef{Type: domain.TokenEnv, Value: "SON_TEST_TOKEN"}
	value, err := Resolve(ref, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if value != "super-secret" {
		t.Fatalf("Resolve = %q", value)
	}
	if !Available(ref, nil) {
		t.Fatalf("Available = false, want true")
	}
}

func TestResolveEnvMissing(t *testing.T) {
	t.Setenv("SON_TEST_TOKEN_MISSING", "")
	ref := domain.TokenRef{Type: domain.TokenEnv, Value: "SON_TEST_TOKEN_MISSING"}
	if _, err := Resolve(ref, nil); err == nil {
		t.Fatalf("Resolve succeeded, want error")
	}
	if Available(ref, nil) {
		t.Fatalf("Available = true, want false")
	}
}

func TestResolveKeychainViaMemStore(t *testing.T) {
	store := NewMemStore()
	if err := store.Set("son", "work", "keychain-secret"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	ref := domain.TokenRef{Type: domain.TokenKeychain, Value: "son/work"}
	value, err := Resolve(ref, store)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if value != "keychain-secret" {
		t.Fatalf("Resolve = %q", value)
	}
}

func TestResolveKeychainUnavailable(t *testing.T) {
	store := NewMemStore()
	store.SetUnavailable(true)
	ref := domain.TokenRef{Type: domain.TokenKeychain, Value: "son/work"}
	if _, err := Resolve(ref, store); err == nil {
		t.Fatalf("Resolve succeeded, want error")
	}
	if Available(ref, store) {
		t.Fatalf("Available = true, want false")
	}
}

func TestResolvePlainPassthrough(t *testing.T) {
	ref := domain.TokenRef{Type: domain.TokenPlain, Value: "literal-token"}
	value, err := Resolve(ref, nil)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if value != "literal-token" {
		t.Fatalf("Resolve = %q", value)
	}
}

func TestReferenceNeverLeaksPlainSecret(t *testing.T) {
	ref := domain.TokenRef{Type: domain.TokenPlain, Value: "literal-token"}
	if strings.Contains(Reference(ref), "literal-token") {
		t.Fatalf("Reference leaked plaintext secret: %q", Reference(ref))
	}
}

func TestReferenceShowsEnvAndKeychainRefsVerbatim(t *testing.T) {
	if got := Reference(domain.TokenRef{Type: domain.TokenEnv, Value: "SONAR_WORK_TOKEN"}); got != "SONAR_WORK_TOKEN" {
		t.Fatalf("Reference(env) = %q", got)
	}
	if got := Reference(domain.TokenRef{Type: domain.TokenKeychain, Value: "son/personal"}); got != "son/personal" {
		t.Fatalf("Reference(keychain) = %q", got)
	}
}

func TestResolveMalformedKeychainRef(t *testing.T) {
	ref := domain.TokenRef{Type: domain.TokenKeychain, Value: "no-slash"}
	if _, err := Resolve(ref, NewMemStore()); err == nil {
		t.Fatalf("Resolve succeeded, want error")
	}
}
