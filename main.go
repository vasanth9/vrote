package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"vrote/ast"
	"vrote/checker"
	"vrote/codegen"
	"vrote/lexer"
	"vrote/opt"
	"vrote/parser"
	vrotert "vrote/runtime"
	"vrote/token"
)

const vroteVersion = "vrote 0.9.0 (LLVM IR native full-stack compiler)"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	cmd := os.Args[1]
	if cmd == "version" || cmd == "--version" || cmd == "-v" {
		fmt.Println(vroteVersion)
		return
	}
	if cmd == "repl" {
		runREPL()
		return
	}
	if len(os.Args) < 3 {
		usage()
		os.Exit(2)
	}

	srcPath := os.Args[2]

	switch cmd {
	case "doc":
		if err := runDoc(srcPath); err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
	case "bench":
		if err := runBench(srcPath, parseBenchRuns(os.Args[3:])); err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
	case "check":
		if _, err := loadAndCheckFile(srcPath, false); err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "ok: %s\n", srcPath)
	case "emit":
		ir, err := compileFile(srcPath)
		if err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		fmt.Print(ir)
	case "test":
		ir, nTests, err := compileTestFile(srcPath)
		if err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		if nTests == 0 {
			fmt.Fprintf(os.Stderr, "no test blocks found in %s\n", srcPath)
			return
		}
		tmpDir, err := os.MkdirTemp("", "vrote-test-*")
		if err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		defer os.RemoveAll(tmpDir)
		binPath := filepath.Join(tmpDir, "test_runner")
		if err := buildBinaryWithOpt(ir, binPath, "-O2"); err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		runCmd := exec.Command(binPath)
		runCmd.Stdin = os.Stdin
		runCmd.Stdout = os.Stdout
		runCmd.Stderr = os.Stderr
		if err := runCmd.Run(); err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				os.Exit(exitErr.ExitCode())
			}
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
	case "build":
		outPath := defaultOutPath(srcPath)
		optFlag := "-O2"
		for i := 3; i < len(os.Args); i++ {
			arg := os.Args[i]
			switch arg {
			case "-o":
				if i+1 >= len(os.Args) {
					usage()
					os.Exit(2)
				}
				i++
				outPath = os.Args[i]
			case "-O0", "-O1", "-O2", "-O3", "-Os":
				optFlag = arg
			default:
				fmt.Fprintf(os.Stderr, "error[cli]: unknown flag %q for build\n", arg)
				usage()
				os.Exit(2)
			}
		}
		ir, err := compileFile(srcPath)
		if err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		if err := buildBinaryWithOpt(ir, outPath, optFlag); err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "built %s (%s)\n", outPath, optFlag)
	case "run":
		ir, err := compileFile(srcPath)
		if err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		tmpDir, err := os.MkdirTemp("", "vrote-run-*")
		if err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
		defer os.RemoveAll(tmpDir)

		binPath := filepath.Join(tmpDir, "program")
		if err := buildBinaryWithOpt(ir, binPath, "-O2"); err != nil {
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}

		runCmd := exec.Command(binPath, os.Args[3:]...)
		runCmd.Stdin = os.Stdin
		runCmd.Stdout = os.Stdout
		runCmd.Stderr = os.Stderr
		if err := runCmd.Run(); err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				os.Exit(exitErr.ExitCode())
			}
			fmt.Fprint(os.Stderr, formatDiagnostic(err))
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "error[cli]: unknown command %q\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage:")
	fmt.Fprintln(os.Stderr, "  vrote emit <file.vr>                          print generated LLVM IR")
	fmt.Fprintln(os.Stderr, "  vrote check <file.vr>                         type-check without compiling")
	fmt.Fprintln(os.Stderr, "  vrote test <file.vr>                          run all test \"...\" blocks")
	fmt.Fprintln(os.Stderr, "  vrote build <file.vr> [-o <out>] [-O0..3|-Os] compile to native executable")
	fmt.Fprintln(os.Stderr, "  vrote run <file.vr> [args...]                 compile and run immediately")
	fmt.Fprintln(os.Stderr, "  vrote bench <file.vr> [-n <runs>]             benchmark with -O3")
	fmt.Fprintln(os.Stderr, "  vrote doc <file.vr>                           print Markdown API docs")
	fmt.Fprintln(os.Stderr, "  vrote repl                                       start interactive REPL")
	fmt.Fprintln(os.Stderr, "  vrote version                                    print version")
}

func defaultOutPath(srcPath string) string {
	base := filepath.Base(srcPath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func loadAndCheckFile(path string, testMode bool) (string, error) {
	if err := validateSourcePath(path); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	srcBytes, _ := os.ReadFile(abs)
	mainSrc := string(srcBytes)
	merged := &ast.Program{}
	state := make(map[string]int)
	if err := loadModule(abs, merged, state); err != nil {
		return "", err
	}
	if testMode {
		synthesizeTestMain(merged)
	}
	info, err := checker.Check(merged)
	if err != nil {
		return "", makeCompileError("type", path, mainSrc, err)
	}
	opt.Fold(merged, info)
	ir, err := codegen.GenerateSafe(merged, info)
	if err != nil {
		return "", makeCompileError("internal", path, mainSrc, err)
	}
	return ir, nil
}

func compileFile(path string) (string, error) {
	return loadAndCheckFile(path, false)
}

func compileTestFile(path string) (string, int, error) {
	if err := validateSourcePath(path); err != nil {
		return "", 0, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", 0, err
	}
	srcBytes, _ := os.ReadFile(abs)
	mainSrc := string(srcBytes)
	merged := &ast.Program{}
	state := make(map[string]int)
	if err := loadModule(abs, merged, state); err != nil {
		return "", 0, err
	}
	n := len(merged.Tests)
	if n == 0 {
		return "", 0, nil
	}
	synthesizeTestMain(merged)
	info, err := checker.Check(merged)
	if err != nil {
		return "", n, makeCompileError("type", path, mainSrc, err)
	}
	opt.Fold(merged, info)
	ir, err := codegen.GenerateSafe(merged, info)
	if err != nil {
		return "", n, makeCompileError("internal", path, mainSrc, err)
	}
	return ir, n, nil
}

func synthesizeTestMain(prog *ast.Program) {
	pos := token.Position{Line: 1, Col: 1}
	// Rename any existing main so test runner can provide its own entry point.
	for _, fn := range prog.Functions {
		if fn.Name == "main" {
			fn.Name = "__vrote_user_main"
		}
	}
	var stmts []ast.Stmt
	for i, td := range prog.Tests {
		fnName := fmt.Sprintf("__vrote_test_%d", i)
		prog.Functions = append(prog.Functions, &ast.FuncDecl{
			Name:       fnName,
			ReturnType: ast.TypeVoid,
			Body:       td.Body,
			Pos:        td.Pos,
		})
		stmts = append(stmts,
			&ast.ExprStmt{
				Expr: &ast.CallExpr{Callee: fnName, Pos: pos},
				Pos:  pos,
			},
			&ast.ExprStmt{
				Expr: &ast.CallExpr{
					Callee: "print",
					Args:   []ast.Expr{&ast.StringLit{Value: "PASS " + td.Name, Pos: pos}},
					Pos:    pos,
				},
				Pos: pos,
			},
		)
	}
	stmts = append(stmts, &ast.ReturnStmt{Value: &ast.IntLit{Value: 0, Pos: pos}, Pos: pos})
	prog.Tests = nil
	prog.Functions = append(prog.Functions, &ast.FuncDecl{
		Name:       "main",
		ReturnType: ast.TypeInt,
		Body:       &ast.BlockStmt{Stmts: stmts, Pos: pos},
		Pos:        pos,
	})
}

func loadModule(absPath string, merged *ast.Program, state map[string]int) error {
	if state[absPath] == 2 {
		return nil
	}
	if state[absPath] == 1 {
		return &CompileError{
			Phase: "import",
			File:  absPath,
			Msg:   fmt.Sprintf("cyclic import involving %s", absPath),
		}
	}
	state[absPath] = 1

	if err := validateSourcePath(absPath); err != nil {
		return err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return &CompileError{Phase: "io", File: absPath, Msg: err.Error()}
	}
	src := string(data)
	tokens, err := lexer.Tokenize(src)
	if err != nil {
		return makeCompileError("lex", absPath, src, err)
	}
	prog, err := parser.Parse(tokens)
	if err != nil {
		return makeCompileError("parse", absPath, src, err)
	}

	dir := filepath.Dir(absPath)
	for _, imp := range prog.Imports {
		target := imp
		if !filepath.IsAbs(target) {
			target = filepath.Join(dir, imp)
		}
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		if err := loadModule(targetAbs, merged, state); err != nil {
			return err
		}
	}

	merged.Aliases = append(merged.Aliases, prog.Aliases...)
	merged.Consts = append(merged.Consts, prog.Consts...)
	merged.Enums = append(merged.Enums, prog.Enums...)
	merged.Structs = append(merged.Structs, prog.Structs...)
	merged.Impls = append(merged.Impls, prog.Impls...)
	merged.Functions = append(merged.Functions, prog.Functions...)
	merged.Tests = append(merged.Tests, prog.Tests...)
	state[absPath] = 2
	return nil
}

func compileSource(src string) (string, error) {
	tokens, err := lexer.Tokenize(src)
	if err != nil {
		return "", makeCompileError("lex", "", src, err)
	}
	prog, err := parser.Parse(tokens)
	if err != nil {
		return "", makeCompileError("parse", "", src, err)
	}
	if len(prog.Imports) > 0 {
		return "", &CompileError{Phase: "import", Msg: "imports require compiling from a file"}
	}
	info, err := checker.Check(prog)
	if err != nil {
		return "", makeCompileError("type", "", src, err)
	}
	opt.Fold(prog, info)
	ir, err := codegen.GenerateSafe(prog, info)
	if err != nil {
		return "", makeCompileError("internal", "", src, err)
	}
	return ir, nil
}

var rtCacheMu sync.Mutex

func getCachedRuntimeObj(name, src string, extraFlags ...string) (string, error) {
	rtCacheMu.Lock()
	defer rtCacheMu.Unlock()

	h := sha256.New()
	h.Write([]byte(src))
	h.Write([]byte(strings.Join(extraFlags, "|")))
	digest := hex.EncodeToString(h.Sum(nil))[:16]

	cacheDir := filepath.Join(os.TempDir(), "vrote-rt-cache")
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", err
	}
	objPath := filepath.Join(cacheDir, fmt.Sprintf("%s-%s.o", name, digest))
	if _, err := os.Stat(objPath); err == nil {
		return objPath, nil
	}

	cPath := filepath.Join(cacheDir, fmt.Sprintf("%s-%s.c", name, digest))
	if err := os.WriteFile(cPath, []byte(src), 0644); err != nil {
		return "", err
	}
	tmpObj := objPath + fmt.Sprintf(".tmp.%d", os.Getpid())
	args := []string{"-O2", "-c"}
	args = append(args, extraFlags...)
	args = append(args, cPath, "-o", tmpObj)
	cmd := exec.Command("clang", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("runtime compile (%s) failed: %w\n%s", name, err, string(output))
	}
	if err := os.Rename(tmpObj, objPath); err != nil {
		return "", err
	}
	return objPath, nil
}

func buildBinary(ir string, outPath string) error {
	return buildBinaryWithOpt(ir, outPath, "-O2")
}

func buildBinaryWithOpt(ir string, outPath string, optFlag string) error {
	tmpDir, err := os.MkdirTemp("", "vrote-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	irPath := filepath.Join(tmpDir, "out.ll")
	if err := os.WriteFile(irPath, []byte(ir), 0644); err != nil {
		return err
	}

	args := []string{optFlag, "-x", "ir", irPath}
	if strings.Contains(ir, "@vrote_rt_") {
		rtObj, err := getCachedRuntimeObj("core", vrotert.CoreSource)
		if err != nil {
			return err
		}
		extObj, err := getCachedRuntimeObj("core_ext", vrotert.CoreExtSource)
		if err != nil {
			return err
		}
		beObj, err := getCachedRuntimeObj("backend", vrotert.BackendSource)
		if err != nil {
			return err
		}
		useSQLite := strings.Contains(ir, "@vrote_rt_db_")
		var proFlags []string
		proName := "pro"
		if useSQLite {
			proFlags = append(proFlags, "-DVROTE_ENABLE_SQLITE")
			proName = "pro_sqlite"
		}
		proObj, err := getCachedRuntimeObj(proName, vrotert.ProSource, proFlags...)
		if err != nil {
			return err
		}
		secObj, err := getCachedRuntimeObj("sec", vrotert.SecSource)
		if err != nil {
			return err
		}
		fullObj, err := getCachedRuntimeObj("full", vrotert.FullSource)
		if err != nil {
			return err
		}
		netObj, err := getCachedRuntimeObj("net", vrotert.NetSource)
		if err != nil {
			return err
		}
		fsObj, err := getCachedRuntimeObj("fullstack", vrotert.FullstackSource)
		if err != nil {
			return err
		}
		stdObj, err := getCachedRuntimeObj("stdlib", vrotert.StdlibSource)
		if err != nil {
			return err
		}
		args = append(args, "-x", "none", rtObj, extObj, beObj, proObj, secObj, fullObj, netObj, fsObj, stdObj)
		if useSQLite {
			args = append(args, "-lsqlite3")
		}
		args = append(args, "-lpthread", "-lm")
	}
	args = append(args, "-o", outPath)

	clangCmd := exec.Command("clang", args...)
	output, err := clangCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("clang failed: %w\n%s", err, string(output))
	}
	return nil
}
