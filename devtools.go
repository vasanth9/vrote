package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"vrote/ast"
	"vrote/checker"
	"vrote/lexer"
	"vrote/parser"
)

func runDoc(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	merged := &ast.Program{}
	if err := loadModule(abs, merged, make(map[string]int)); err != nil {
		return err
	}
	if _, err := checker.Check(merged); err != nil && !strings.Contains(err.Error(), "missing required entry point") {
		return err
	}

	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n", filepath.Base(path))

	if len(merged.Consts) > 0 {
		out.WriteString("## Constants\n\n")
		for _, c := range merged.Consts {
			if c.Type != "" {
				fmt.Fprintf(&out, "- `const %s: %s`\n", c.Name, c.Type)
			} else {
				fmt.Fprintf(&out, "- `const %s`\n", c.Name)
			}
		}
		out.WriteString("\n")
	}

	if len(merged.Enums) > 0 {
		out.WriteString("## Enums\n\n")
		for _, e := range merged.Enums {
			var vnames []string
			for _, v := range e.Variants {
				if v.PayloadType != "" {
					vnames = append(vnames, fmt.Sprintf("%s(%s)", v.Name, v.PayloadType))
				} else {
					vnames = append(vnames, v.Name)
				}
			}
			fmt.Fprintf(&out, "- `enum %s { %s }`\n", e.Name, strings.Join(vnames, ", "))
		}
		out.WriteString("\n")
	}

	if len(merged.Structs) > 0 {
		out.WriteString("## Structs\n\n")
		for _, s := range merged.Structs {
			var fields []string
			for _, f := range s.Fields {
				fields = append(fields, fmt.Sprintf("%s: %s", f.Name, f.Type))
			}
			fmt.Fprintf(&out, "- `struct %s { %s }`\n", s.Name, strings.Join(fields, ", "))
		}
		out.WriteString("\n")
	}

	if len(merged.Impls) > 0 {
		out.WriteString("## Methods\n\n")
		for _, im := range merged.Impls {
			for _, m := range im.Methods {
				var params []string
				for _, p := range m.Params {
					params = append(params, fmt.Sprintf("%s: %s", p.Name, p.Type))
				}
				fmt.Fprintf(&out, "- `impl %s`: `fn %s(%s) -> %s`\n", im.TypeName, m.Name, strings.Join(params, ", "), m.ReturnType)
			}
		}
		out.WriteString("\n")
	}

	if len(merged.Functions) > 0 {
		out.WriteString("## Functions\n\n")
		for _, fn := range merged.Functions {
			var params []string
			for _, p := range fn.Params {
				params = append(params, fmt.Sprintf("%s: %s", p.Name, p.Type))
			}
			fmt.Fprintf(&out, "- `fn %s(%s) -> %s`\n", fn.Name, strings.Join(params, ", "), fn.ReturnType)
		}
	}

	fmt.Print(out.String())
	return nil
}

func runBench(path string, runs int) error {
	if runs < 1 {
		runs = 5
	}
	ir, err := compileFile(path)
	if err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "vrote-bench-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	binPath := filepath.Join(tmpDir, "bench_bin")
	tComp := time.Now()
	if err := buildBinaryWithOpt(ir, binPath, "-O3"); err != nil {
		return err
	}
	compDur := time.Since(tComp)

	var minD, maxD, totalD time.Duration
	for i := 0; i < runs; i++ {
		t0 := time.Now()
		cmd := exec.Command(binPath)
		cmd.Stdout = nil
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		d := time.Since(t0)
		if i == 0 || d < minD {
			minD = d
		}
		if d > maxD {
			maxD = d
		}
		totalD += d
	}
	avgD := totalD / time.Duration(runs)
	fmt.Printf("bench %s (-O3, %d runs)\n", path, runs)
	fmt.Printf("  compile: %.2f ms\n", float64(compDur.Microseconds())/1000.0)
	fmt.Printf("  min:     %.2f ms\n", float64(minD.Microseconds())/1000.0)
	fmt.Printf("  avg:     %.2f ms\n", float64(avgD.Microseconds())/1000.0)
	fmt.Printf("  max:     %.2f ms\n", float64(maxD.Microseconds())/1000.0)
	return nil
}

func parseBenchRuns(args []string) int {
	for i := 0; i < len(args); i++ {
		if args[i] == "-n" && i+1 < len(args) {
			if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 5
}

func runREPL() {
	fmt.Println(vroteVersion + " — interactive REPL (:help for commands)")
	scanner := bufio.NewScanner(os.Stdin)

	var decls []string
	var stmts []string

	buildSrc := func(extraStmt string) string {
		var b strings.Builder
		for _, d := range decls {
			b.WriteString(d)
			b.WriteByte('\n')
		}
		b.WriteString("fn main() -> int {\n")
		for _, s := range stmts {
			b.WriteString("  ")
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if extraStmt != "" {
			b.WriteString("  ")
			b.WriteString(extraStmt)
			b.WriteByte('\n')
		}
		b.WriteString("  return 0;\n}\n")
		return b.String()
	}

	isTopDecl := func(line string) bool {
		for _, kw := range []string{"fn ", "struct ", "impl ", "enum ", "const "} {
			if strings.HasPrefix(line, kw) {
				return true
			}
		}
		return false
	}

	for {
		fmt.Print("vrote> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch line {
		case ":quit", ":q", ":exit":
			return
		case ":reset":
			decls = nil
			stmts = nil
			fmt.Println("(state reset)")
			continue
		case ":help":
			fmt.Println("Commands: :help, :ir, :reset, :quit")
			fmt.Println("Enter expressions (auto-printed), statements, or fn/struct/enum/const declarations.")
			continue
		case ":ir":
			ir, err := compileSource(buildSrc(""))
			if err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
			} else {
				fmt.Print(ir)
			}
			continue
		}

		// Handle top-level declarations.
		if isTopDecl(line) {
			decls = append(decls, line)
			if _, err := compileSource(buildSrc("")); err != nil {
				decls = decls[:len(decls)-1]
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
			}
			continue
		}

		// Try as an auto-printed expression first if it doesn't start with let/if/while/for/loop/match/defer or end with ';'
		candidate := line
		isExpr := !strings.HasSuffix(line, ";") && !strings.HasSuffix(line, "}")
		if isExpr {
			tokens, err := lexer.Tokenize(line)
			if err == nil {
				if _, err := parser.Parse(tokens); err != nil {
					candidate = "print(" + line + ");"
				}
			}
		}
		ir, err := compileSource(buildSrc(candidate))
		if err != nil && candidate != line {
			// Fall back to trying as a statement with ';'
			candidate = line + ";"
			ir, err = compileSource(buildSrc(candidate))
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
		}

		tmpDir, err := os.MkdirTemp("", "vrote-repl-*")
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
		}
		bin := filepath.Join(tmpDir, "repl_run")
		if err := buildBinaryWithOpt(ir, bin, "-O1"); err != nil {
			os.RemoveAll(tmpDir)
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
		}
		cmd := exec.Command(bin)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "runtime error: %v\n", err)
		}
		os.RemoveAll(tmpDir)

		// Persist non-print statements (like let/assign) in REPL state.
		if strings.HasPrefix(line, "let ") || (!isExpr && !strings.HasPrefix(line, "print(")) {
			stmts = append(stmts, candidate)
		}
	}
}
