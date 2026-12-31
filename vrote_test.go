package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runVrote(t *testing.T, src string) (stdout string, exitCode int) {
	t.Helper()
	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "prog")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary failed: %v\nIR:\n%s", err, ir)
	}
	cmd := exec.Command(bin)
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return string(out), exitErr.ExitCode()
		}
		t.Fatalf("running binary failed: %v", err)
	}
	return string(out), 0
}

func TestHelloAndTypes(t *testing.T) {
	src := `
fn main() -> int {
	let msg: string = "hello\twrote";
	let n: int = (2 + 3) * 4 - 6 / 2;
	let ok: bool = n == 17 && !false;
	print(msg);
	print(n);
	print(ok);
	print(msg == "hello\twrote");
	print(msg != "hello\twrote");
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	want := "hello\twrote\n17\ntrue\ntrue\nfalse\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestRecursionAndForwardCalls(t *testing.T) {
	src := `
fn main() -> int {
	print(fib(10));
	print(is_even(6));
	print(is_even(7));
	return 42;
}

fn fib(n: int) -> int {
	if n <= 1 {
		return n;
	}
	return fib(n - 1) + fib(n - 2);
}

fn is_even(n: int) -> bool {
	if n == 0 {
		return true;
	}
	return is_odd(n - 1);
}

fn is_odd(n: int) -> bool {
	if n == 0 {
		return false;
	}
	return is_even(n - 1);
}
`
	out, code := runVrote(t, src)
	if code != 42 {
		t.Fatalf("expected exit code 42, got %d", code)
	}
	want := "55\ntrue\nfalse\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestWhileBreakContinueAndShadowing(t *testing.T) {
	src := `
fn main() -> int {
	let i: int = 0;
	let sum: int = 0;
	while i < 10 {
		i = i + 1;
		if i == 3 {
			continue;
		}
		if i == 7 {
			break;
		}
		let sum: int = i * 10;
		print(sum);
	}
	print(sum);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	want := "10\n20\n40\n50\n60\n0\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestShortCircuit(t *testing.T) {
	src := `
fn boom(x: int) -> bool {
	print("should not run");
	let zero = 0;
	return x / zero == 0;
}

fn main() -> int {
	if false && boom(1) {
		print("bad");
	}
	if true || boom(1) {
		print("good");
	}
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	want := "good\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestParamNamedArg(t *testing.T) {
	src := `
fn identity(arg: int) -> int {
	let arg2: int = arg + 1;
	return arg2;
}

fn main() -> int {
	print(identity(5));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if out != "6\n" {
		t.Fatalf("got %q, want %q", out, "6\n")
	}
}

func TestTypeErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "type mismatch let",
			src:  `fn main() -> int { let x: int = "hi"; return 0; }`,
			want: "cannot assign string to variable \"x\" of type int",
		},
		{
			name: "missing return",
			src:  `fn f(n: int) -> int { if n > 0 { return 1; } } fn main() -> int { return f(1); }`,
			want: "may reach end without returning int",
		},
		{
			name: "break outside loop",
			src:  `fn main() -> int { break; return 0; }`,
			want: "'break' outside of loop",
		},
		{
			name: "non-bool condition",
			src:  `fn main() -> int { if 1 { return 0; } return 0; }`,
			want: "if condition must be bool",
		},
		{
			name: "missing main",
			src:  `fn helper() -> int { return 1; }`,
			want: "missing required entry point",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileSource(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %q", tc.want, err.Error())
			}
		})
	}
}

func TestExamples(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("examples", "fizzbuzz.vr"))
	if err != nil {
		t.Fatal(err)
	}
	out, code := runVrote(t, string(data))
	if code != 0 {
		t.Fatalf("fizzbuzz exited %d", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 15 || lines[2] != "Fizz" || lines[4] != "Buzz" || lines[14] != "FizzBuzz" {
		t.Fatalf("unexpected fizzbuzz output:\n%s", out)
	}
}
