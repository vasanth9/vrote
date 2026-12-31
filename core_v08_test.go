package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNumericBasesUnderscoresAndAsCast(t *testing.T) {
	src := `
const MOD = 1_000_000_007;

fn main() -> int {
	let hex = 0xFF;
	let bin = 0b1010_0101;
	let oct = 0o755;
	print(MOD);
	print(hex);
	print(bin);
	print(oct);
	print((7 as float) / 2.0);
	print(9.99 as int);
	print(true as int);
	print(0 as bool);
	print(42 as bool);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "1000000007\n255\n165\n493\n3.5\n9\n1\nfalse\ntrue\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestFirstClassFunctionsAndLambdas(t *testing.T) {
	src := `
fn add(a: int, b: int) -> int {
	return a + b;
}

fn apply_twice(x: int, f: fn(int) -> int) -> int {
	return f(f(x));
}

fn main() -> int {
	let dbl: fn(int) -> int = fn(x: int) -> int { return x * 2; };
	print(dbl(7));
	print(apply_twice(3, dbl));

	// Higher-order combinators on vec
	let v = [1, 2, 3, 4, 5, 6];
	defer vec_free(v);
	let evens = vec_filter(v, fn(x: int) -> bool { return x % 2 == 0; });
	defer vec_free(evens);
	let doubled = vec_map(evens, fn(x: int) -> int { return x * 10; });
	defer vec_free(doubled);
	vec_print(doubled);
	print(vec_reduce(doubled, 0, add));
	print(vec_any(v, fn(x: int) -> bool { return x > 5; }));
	print(vec_all(evens, fn(x: int) -> bool { return x % 2 == 0; }));

	// Custom comparator sort (descending)
	vec_sort_by(v, fn(a: int, b: int) -> bool { return a > b; });
	vec_print(v);

	// Higher-order combinators on strvec
	let sv = strvec_split("a,bb,ccc,dddd", ",");
	defer strvec_free(sv);
	let long = strvec_filter(sv, fn(s: string) -> bool { return str_len(s) >= 2; });
	defer strvec_free(long);
	let upper = strvec_map(long, str_to_upper);
	defer strvec_free(upper);
	print(strvec_join(upper, "|"));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "14\n12\n20 40 60\n120\ntrue\ntrue\n6 5 4 3 2 1\nBB|CCC|DDDD\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestMutSelfMethods(t *testing.T) {
	src := `
struct Vec2 {
	x: int,
	y: int,
}

impl Vec2 {
	fn move_by(mut self, dx: int, dy: int) -> void {
		self.x += dx;
		self.y += dy;
	}

	fn scale(mut self, k: int) -> void {
		self.x *= k;
		self.y *= k;
	}
}

struct Box {
	pos: Vec2,
}

fn main() -> int {
	let p = Vec2 { x: 2, y: 3 };
	p.move_by(4, -1);
	p.scale(10);
	print(` + "`" + `{p.x},{p.y}` + "`" + `);

	// Nested field mutation via mut self
	let b = Box { pos: Vec2 { x: 1, y: 2 } };
	b.pos.move_by(9, 8);
	print(` + "`" + `{b.pos.x},{b.pos.y}` + "`" + `);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "60,20\n10,10\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestTaggedPayloadEnums(t *testing.T) {
	src := `
enum Result {
	Ok(int),
	Err(string),
}

enum OptionF {
	Some(float),
	None,
}

fn divide(a: int, b: int) -> Result {
	if b == 0 {
		return Result::Err("division by zero");
	}
	return Result::Ok(a / b);
}

fn unwrap_or_zero(opt: OptionF) -> float {
	match opt {
		OptionF::Some(v) => return v;
		OptionF::None => return 0.0;
		_ => return 0.0;
	}
}

fn main() -> int {
	match divide(42, 6) {
		Result::Ok(val) => print(` + "`" + `ok={val}` + "`" + `);
		Result::Err(msg) => print(` + "`" + `err={msg}` + "`" + `);
	}
	match divide(10, 0) {
		Result::Ok(val) => print(` + "`" + `ok={val}` + "`" + `);
		Result::Err(msg) => print(` + "`" + `err={msg}` + "`" + `);
	}
	print(unwrap_or_zero(OptionF::Some(3.25)));
	print(unwrap_or_zero(OptionF.None));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "ok=7\nerr=division by zero\n3.25\n0\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestConstantFoldingIR(t *testing.T) {
	src := `
fn main() -> int {
	let x = (2 + 3) * 4 - 6;
	let y = x + 0;
	let z = y * 1;
	let b = true && (z == 14);
	let s = "hel" + "lo";
	print(s);
	print(b);
	print(z);
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatal(err)
	}
	// Verify AST constant folding actually emitted folded literal 14 & "hello" before clang!
	if !strings.Contains(ir, "store i64 14, ptr") {
		t.Fatalf("expected constant-folded store i64 14 in IR:\n%s", ir)
	}
	if !strings.Contains(ir, `c"hello\00"`) {
		t.Fatalf("expected constant-folded \"hello\" in IR:\n%s", ir)
	}
	out, code := runVrote(t, src)
	if code != 0 || out != "hello\ntrue\n14\n" {
		t.Fatalf("got (%q, %d)", out, code)
	}
}

func TestEprintAndPanic(t *testing.T) {
	src := `
fn main() -> int {
	eprint("err-msg");
	eprint(123);
	panic("kaboom");
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "panic_bin")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err == nil {
		t.Fatal("expected non-zero exit from panic")
	}
	got := stderr.String()
	if !strings.Contains(got, "err-msg\n123\nvrote panic: kaboom\n") {
		t.Fatalf("unexpected stderr: %q", got)
	}
}
