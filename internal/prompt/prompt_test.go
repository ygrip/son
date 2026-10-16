package prompt

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func nonTerminalPrompter(t *testing.T) *Prompter {
	t.Helper()
	inRead, inWrite, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	t.Cleanup(func() { inRead.Close(); inWrite.Close() })
	outRead, outWrite, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	t.Cleanup(func() { outRead.Close(); outWrite.Close() })
	return New(inRead, outWrite)
}

func TestIsInteractiveFalseForPipes(t *testing.T) {
	p := nonTerminalPrompter(t)
	if p.IsInteractive() {
		t.Fatalf("IsInteractive = true for a pipe, want false")
	}
}

// withTimeout fails the test if fn does not return within 2 seconds,
// proving the prompt methods never block on non-interactive input.
func withTimeout(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("prompt call did not return within timeout — it hung waiting on non-interactive input")
	}
}

func TestSelectReturnsImmediatelyOnNonInteractive(t *testing.T) {
	p := nonTerminalPrompter(t)
	withTimeout(t, func() {
		_, err := p.Select("Provider:", []string{"a", "b"}, 0)
		if err != ErrNonInteractive {
			t.Errorf("Select err = %v, want ErrNonInteractive", err)
		}
	})
}

func TestTextReturnsImmediatelyOnNonInteractive(t *testing.T) {
	p := nonTerminalPrompter(t)
	withTimeout(t, func() {
		_, err := p.Text("URL:", "", nil)
		if err != ErrNonInteractive {
			t.Errorf("Text err = %v, want ErrNonInteractive", err)
		}
	})
}

func TestMaskedReturnsImmediatelyOnNonInteractive(t *testing.T) {
	p := nonTerminalPrompter(t)
	withTimeout(t, func() {
		_, err := p.Masked("Token:", nil)
		if err != ErrNonInteractive {
			t.Errorf("Masked err = %v, want ErrNonInteractive", err)
		}
	})
}

func TestConfirmReturnsImmediatelyOnNonInteractive(t *testing.T) {
	p := nonTerminalPrompter(t)
	withTimeout(t, func() {
		_, err := p.Confirm("Set as default?", false)
		if err != ErrNonInteractive {
			t.Errorf("Confirm err = %v, want ErrNonInteractive", err)
		}
	})
}

// runSelect is exercised directly with raw ANSI escape sequences, bypassing
// the real-terminal raw-mode requirement Select needs — this is the
// "scripted raw-byte-injection" way to prove arrow-key navigation works
// without an actual pty.
const (
	keyUp    = "\x1b[A"
	keyDown  = "\x1b[B"
	keyEnter = "\r"
)

func TestRunSelectArrowDownMovesSelection(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(keyDown + keyDown + keyEnter)
	got, err := runSelect(in, &out, "Provider:", []string{"a", "b", "c"}, 0)
	if err != nil {
		t.Fatalf("runSelect: %v", err)
	}
	if got != 2 {
		t.Fatalf("selected = %d, want 2 (two arrow-downs from index 0)", got)
	}
}

func TestRunSelectArrowUpWrapsAround(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(keyUp + keyEnter)
	got, err := runSelect(in, &out, "Provider:", []string{"a", "b", "c"}, 0)
	if err != nil {
		t.Fatalf("runSelect: %v", err)
	}
	if got != 2 {
		t.Fatalf("selected = %d, want 2 (arrow-up from index 0 wraps to the last option)", got)
	}
}

func TestRunSelectArrowDownWrapsAround(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(keyDown + keyDown + keyDown + keyEnter)
	got, err := runSelect(in, &out, "Provider:", []string{"a", "b", "c"}, 0)
	if err != nil {
		t.Fatalf("runSelect: %v", err)
	}
	if got != 0 {
		t.Fatalf("selected = %d, want 0 (three arrow-downs from a 3-option list wraps back to 0)", got)
	}
}

func TestRunSelectEnterAcceptsDefaultWithNoInput(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(keyEnter)
	got, err := runSelect(in, &out, "Provider:", []string{"a", "b"}, 1)
	if err != nil {
		t.Fatalf("runSelect: %v", err)
	}
	if got != 1 {
		t.Fatalf("selected = %d, want 1 (default, no navigation keys pressed)", got)
	}
}

func TestRunSelectDigitHotkeySelectsImmediately(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("2")
	got, err := runSelect(in, &out, "Provider:", []string{"a", "b", "c"}, 0)
	if err != nil {
		t.Fatalf("runSelect: %v", err)
	}
	if got != 1 {
		t.Fatalf("selected = %d, want 1 (digit \"2\" selects option index 1)", got)
	}
}

func TestRunSelectCtrlCCancels(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("\x03")
	_, err := runSelect(in, &out, "Provider:", []string{"a", "b"}, 0)
	if err != ErrCancelled {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
}

func TestRunSelectEscCancels(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("\x1bq") // Esc not followed by '[' is a bare Esc
	_, err := runSelect(in, &out, "Provider:", []string{"a", "b"}, 0)
	if err != ErrCancelled {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
}

func TestRunSelectEOFCancels(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("")
	_, err := runSelect(in, &out, "Provider:", []string{"a", "b"}, 0)
	if err != ErrCancelled {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
}

func TestIsInteractiveFalseForNilPrompter(t *testing.T) {
	var p *Prompter
	if p.IsInteractive() {
		t.Fatalf("IsInteractive = true for nil Prompter, want false")
	}
}
