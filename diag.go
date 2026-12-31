package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// CompileError wraps a compiler error with phase, source file, and optional snippet context.
type CompileError struct {
	Phase  string // "lex", "parse", "type", "io", "import", "internal"
	File   string
	Line   int
	Col    int
	Msg    string
	Hint   string
	Source string
}

func (e *CompileError) Error() string {
	if e.Line > 0 {
		if e.File != "" {
			return fmt.Sprintf("%s: %s error: %d:%d: %s%s", e.File, e.Phase, e.Line, e.Col, e.Msg, e.hintSuffix())
		}
		return fmt.Sprintf("%s error: %d:%d: %s%s", e.Phase, e.Line, e.Col, e.Msg, e.hintSuffix())
	}
	if e.File != "" {
		return fmt.Sprintf("%s: %s error: %s%s", e.File, e.Phase, e.Msg, e.hintSuffix())
	}
	return fmt.Sprintf("%s error: %s%s", e.Phase, e.Msg, e.hintSuffix())
}

func (e *CompileError) hintSuffix() string {
	if e.Hint == "" {
		return ""
	}
	return " (did you mean " + e.Hint + "?)"
}

var posErrRe = regexp.MustCompile(`^(\d+):(\d+):\s*(.*)$`)
var didYouMeanRe = regexp.MustCompile(`^(.*?)\s*\(did you mean ("[^"]+")\?\)$`)

func makeCompileError(phase, file, src string, raw error) *CompileError {
	msg := raw.Error()
	ce := &CompileError{
		Phase:  phase,
		File:   file,
		Msg:    msg,
		Source: src,
	}
	if m := posErrRe.FindStringSubmatch(msg); m != nil {
		ce.Line, _ = strconv.Atoi(m[1])
		ce.Col, _ = strconv.Atoi(m[2])
		ce.Msg = m[3]
	}
	if m := didYouMeanRe.FindStringSubmatch(ce.Msg); m != nil {
		ce.Msg = strings.TrimSpace(m[1])
		ce.Hint = m[2]
	}
	return ce
}

func useColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stderr.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// formatDiagnostic renders a clean Rust/Clang-style compiler diagnostic with source line and caret.
func formatDiagnostic(err error) string {
	ce, ok := err.(*CompileError)
	if !ok {
		return fmt.Sprintf("vrote: %v\n", err)
	}

	color := useColor()
	cRed, cCyan, cBlue, cYellow, cBold, cReset := "", "", "", "", "", ""
	if color {
		cRed = "\033[31;1m"
		cCyan = "\033[36m"
		cBlue = "\033[34;1m"
		cYellow = "\033[33;1m"
		cBold = "\033[1m"
		cReset = "\033[0m"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%serror[%s]%s%s: %s%s\n", cRed, ce.Phase, cReset, cBold, ce.Msg, cReset)

	if ce.File != "" {
		if ce.Line > 0 {
			fmt.Fprintf(&b, "  %s-->%s %s:%d:%d\n", cBlue, cReset, ce.File, ce.Line, ce.Col)
		} else {
			fmt.Fprintf(&b, "  %s-->%s %s\n", cBlue, cReset, ce.File)
		}
	}

	if ce.Source != "" && ce.Line > 0 {
		lines := strings.Split(ce.Source, "\n")
		if ce.Line <= len(lines) {
			lineText := strings.ReplaceAll(lines[ce.Line-1], "\t", " ")
			numStr := strconv.Itoa(ce.Line)
			pad := strings.Repeat(" ", len(numStr))
			fmt.Fprintf(&b, "  %s%s |%s\n", cBlue, pad, cReset)
			fmt.Fprintf(&b, "  %s%s |%s %s\n", cBlue, numStr, cReset, lineText)
			col := ce.Col
			if col < 1 {
				col = 1
			}
			if col > len(lineText)+1 {
				col = len(lineText) + 1
			}
			fmt.Fprintf(&b, "  %s%s |%s %s%s^%s\n", cBlue, pad, cReset, strings.Repeat(" ", col-1), cRed, cReset)
		}
	}

	if ce.Hint != "" {
		fmt.Fprintf(&b, "  %s= %shint:%s did you mean %s%s%s?\n", cBlue, cYellow, cReset, cCyan, ce.Hint, cReset)
	}
	return b.String()
}

func validateSourcePath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &CompileError{
				Phase: "io",
				File:  path,
				Msg:   fmt.Sprintf("file not found: %s", path),
			}
		}
		return &CompileError{
			Phase: "io",
			File:  path,
			Msg:   err.Error(),
		}
	}
	if info.IsDir() {
		return &CompileError{
			Phase: "io",
			File:  path,
			Msg:   "expected a .vr source file, got a directory",
		}
	}
	return nil
}
