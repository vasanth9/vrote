package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypeInferenceAndCompoundAssign(t *testing.T) {
	src := `
fn main() -> int {
	let x = 10;
	x += 5;
	x -= 3;
	x *= 2;
	x /= 4;
	x %= 4;
	print(x);
	let f = 2.5;
	f += 1.5;
	f *= 2.0;
	f /= 4.0;
	f -= 0.5;
	print(f);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "2\n1.5\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestForRangeLoops(t *testing.T) {
	src := `
fn main() -> int {
	let end = 5;
	let s = 0;
	for i in 0..end {
		// Mutating end inside the body must not affect the captured bound.
		end = 100;
		if i == 2 {
			continue;
		}
		s += i;
	}
	print(s);

	let s2 = 0;
	for j in 1..=10 {
		if j == 6 {
			break;
		}
		s2 += j;
	}
	print(s2);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "8\n15\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestFloatsAndConversions(t *testing.T) {
	src := `
fn main() -> int {
	let a = 1.5;
	let b = 2.25;
	let c = -a + b * 2.0;
	print(c);
	print(c == 3.0);
	print(a < b);
	print(to_float(7) / 2.0);
	print(to_int(9.87));
	let sci = 1.5e2;
	print(sci);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "3\ntrue\ntrue\n3.5\n9\n150\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestBitwiseOperators(t *testing.T) {
	src := `
fn main() -> int {
	print(6 & 3);
	print(6 | 3);
	print(6 ^ 3);
	print(1 << 5);
	print(64 >> 3);
	print(~0);
	print(1 | 2 & 0);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "2\n7\n5\n32\n8\n-1\n1\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestStringConcatAndOrdering(t *testing.T) {
	src := `
fn main() -> int {
	let s = "hello";
	s += " ";
	s += "world";
	print(s);
	print(s == "hello world");
	print("abc" < "abd");
	print("abd" <= "abd");
	print("z" > "a");
	print("a" >= "b");
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "hello world\ntrue\ntrue\ntrue\ntrue\nfalse\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestStructsAndNestedFields(t *testing.T) {
	src := `
struct Point {
	x: int,
	y: int,
}

struct Rect {
	origin: Point,
	size: Point,
}

fn make_point(x: int, y: int) -> Point {
	return Point { x: x, y: y };
}

fn main() -> int {
	let r = Rect {
		origin: make_point(1, 2),
		size: Point { x: 10, y: 20 },
	};
	r.origin.x += 4;
	r.size.y = 30;
	print(r.origin.x);
	print(r.origin.y);
	print(r.size.x * r.size.y);
	print(make_point(7, 8).y);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "5\n2\n300\n8\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestNewTypeErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "recursive struct cycle",
			src:  `struct A { b: B } struct B { a: A } fn main() -> int { return 0; }`,
			want: "recursive struct",
		},
		{
			name: "missing struct field",
			src:  `struct P { x: int, y: int } fn main() -> int { let p = P { x: 1 }; return 0; }`,
			want: "missing field \"y\"",
		},
		{
			name: "assign to rvalue field",
			src:  `struct P { x: int } fn mk() -> P { return P { x: 1 }; } fn main() -> int { mk().x = 2; return 0; }`,
			want: "invalid assignment target",
		},
		{
			name: "float modulo disallowed",
			src:  `fn main() -> int { let x = 3.5 % 1.0; return 0; }`,
			want: "requires int operands",
		},
		{
			name: "non-int for range",
			src:  `fn main() -> int { for i in 0..3.5 { print(i); } return 0; }`,
			want: "for range end must be int",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileSource(tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestFeaturesExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("examples", "features.vrote"))
	if err != nil {
		t.Fatal(err)
	}
	out, code := runVrote(t, string(data))
	if code != 0 {
		t.Fatalf("features exited %d", code)
	}
	want := "odd sum 1..=10:\n25\n12.56636\n3\n10\n2\n0\nhello, vrote!\ntrue\n3.5\n1.5\n27.5\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}
