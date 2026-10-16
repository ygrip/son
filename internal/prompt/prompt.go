// Package prompt implements minimal interactive terminal prompts (select,
// text, masked, confirm) for Son's interactive commands. Every prompt method
// checks whether In/Out are actually a terminal first and returns
// ErrNonInteractive immediately when they are not — Son must never hang
// waiting on stdin when invoked non-interactively (CI, scripts, agents).
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

var (
	ErrCancelled      = errors.New("cancelled")
	ErrNonInteractive = errors.New("not a terminal")
)

// Prompter drives interactive prompts against In/Out.
type Prompter struct {
	In  *os.File
	Out *os.File
}

// New builds a Prompter over in/out.
func New(in, out *os.File) *Prompter {
	return &Prompter{In: in, Out: out}
}

// IsInteractive reports whether both In and Out are terminals.
func (p *Prompter) IsInteractive() bool {
	if p == nil || p.In == nil || p.Out == nil {
		return false
	}
	return term.IsTerminal(int(p.In.Fd())) && term.IsTerminal(int(p.Out.Fd()))
}

// Select presents options and lets the user pick one with the up/down arrow
// keys (Enter confirms, Ctrl-C/Esc cancels); typing a digit 1-9 also jumps
// straight to that option as a fallback. Returns the chosen index.
func (p *Prompter) Select(label string, options []string, def int) (int, error) {
	if !p.IsInteractive() {
		return 0, ErrNonInteractive
	}
	fd := int(p.In.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return 0, err
	}
	defer term.Restore(fd, oldState)
	return runSelect(p.In, p.Out, label, options, def)
}

// runSelect drives the arrow-key selection loop against in/out. It assumes
// in delivers raw bytes one at a time with no line buffering or echo —
// Select's caller puts a real terminal into that mode via term.MakeRaw;
// tests instead feed runSelect a plain io.Reader containing raw ANSI escape
// sequences directly, so the navigation/cancel/redraw logic is fully
// unit-testable without a real pty.
func runSelect(in io.Reader, out io.Writer, label string, options []string, def int) (int, error) {
	selected := def
	if selected < 0 || selected >= len(options) {
		selected = 0
	}
	redraw := func(first bool) {
		if !first {
			fmt.Fprintf(out, "\x1b[%dA", len(options)+1)
		}
		fmt.Fprintf(out, "\r\x1b[K%s\r\n", label)
		for i, option := range options {
			marker := "  "
			if i == selected {
				marker = "> "
			}
			fmt.Fprintf(out, "\r\x1b[K  %s%s\r\n", marker, option)
		}
	}
	redraw(true)

	reader := bufio.NewReader(in)
	for {
		b, err := reader.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, ErrCancelled
			}
			return 0, err
		}
		switch {
		case b == '\r' || b == '\n':
			fmt.Fprint(out, "\r\n")
			return selected, nil
		case b == 3: // Ctrl-C
			fmt.Fprint(out, "\r\n")
			return 0, ErrCancelled
		case b == 27: // Esc, or the start of an ANSI escape sequence
			b2, err := reader.ReadByte()
			if err != nil || b2 != '[' {
				fmt.Fprint(out, "\r\n")
				return 0, ErrCancelled
			}
			b3, err := reader.ReadByte()
			if err != nil {
				return 0, err
			}
			switch b3 {
			case 'A': // up
				selected = (selected - 1 + len(options)) % len(options)
				redraw(false)
			case 'B': // down
				selected = (selected + 1) % len(options)
				redraw(false)
			}
		case b >= '1' && b <= '9':
			if n := int(b - '1'); n < len(options) {
				selected = n
				fmt.Fprint(out, "\r\n")
				return selected, nil
			}
		}
	}
}

// Text prompts for a free-form line, applying validate (if non-nil) until it
// passes, def is used when the user presses enter without typing anything.
func (p *Prompter) Text(label, def string, validate func(string) error) (string, error) {
	if !p.IsInteractive() {
		return "", ErrNonInteractive
	}
	reader := bufio.NewReader(p.In)
	for {
		fmt.Fprintln(p.Out, label)
		fmt.Fprintf(p.Out, "> ")
		line, err := readLine(reader)
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			line = def
		}
		if validate != nil {
			if err := validate(line); err != nil {
				fmt.Fprintln(p.Out, err.Error())
				continue
			}
		}
		return line, nil
	}
}

// Masked prompts for a line without echoing input to the terminal.
func (p *Prompter) Masked(label string, validate func(string) error) (string, error) {
	if !p.IsInteractive() {
		return "", ErrNonInteractive
	}
	for {
		fmt.Fprintln(p.Out, label)
		fmt.Fprintf(p.Out, "> ")
		data, err := term.ReadPassword(int(p.In.Fd()))
		fmt.Fprintln(p.Out)
		if err != nil {
			return "", err
		}
		value := strings.TrimSpace(string(data))
		if validate != nil {
			if err := validate(value); err != nil {
				fmt.Fprintln(p.Out, err.Error())
				continue
			}
		}
		return value, nil
	}
}

// Confirm asks a yes/no question.
func (p *Prompter) Confirm(label string, defaultYes bool) (bool, error) {
	if !p.IsInteractive() {
		return false, ErrNonInteractive
	}
	suffix := "[y/N]"
	if defaultYes {
		suffix = "[Y/n]"
	}
	reader := bufio.NewReader(p.In)
	fmt.Fprintf(p.Out, "%s %s\n> ", label, suffix)
	line, err := readLine(reader)
	if err != nil {
		return false, err
	}
	line = strings.TrimSpace(strings.ToLower(line))
	switch line {
	case "":
		return defaultYes, nil
	case "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	default:
		return defaultYes, nil
	}
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if err != nil && line == "" {
		return "", ErrCancelled
	}
	return line, nil
}
