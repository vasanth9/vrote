package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runVroteFile(t *testing.T, path string) (string, int) {
	t.Helper()
	ir, err := compileFile(path)
	if err != nil {
		t.Fatalf("compileFile(%s) failed: %v", path, err)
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

func TestConsts(t *testing.T) {
	src := `
const BASE = 100;
const SHIFTED = (1 << 4) + BASE;
const GREET = "hi, " + "vrote";
const NEG = -42;

fn main() -> int {
	print(SHIFTED);
	print(GREET);
	print(NEG);
	// Local variable may shadow a global const.
	let BASE = 7;
	print(BASE);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "116\nhi, vrote\n-42\n7\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestArrayLiteralsIndexingAndForEach(t *testing.T) {
	src := `
fn main() -> int {
	let a = [1, 2, 3, 4, 5];
	a[0] = 10;
	a[2] += 7;
	a[4] *= 3;
	let sum = 0;
	for x in a {
		if x == 2 {
			continue;
		}
		sum += x;
	}
	print(sum);
	print(a[2]);
	print("abc"[1]);
	let empty = [];
	print(vec_len(empty));
	vec_free(empty);
	vec_free(a);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "39\n10\n98\n0\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestImplMethodsAndChaining(t *testing.T) {
	src := `
struct Counter {
	val: int,
}

impl Counter {
	fn add(self, n: int) -> Counter {
		return Counter { val: self.val + n };
	}

	fn mul(self, k: int) -> Counter {
		return Counter { val: self.val * k };
	}

	fn get(self) -> int {
		return self.val;
	}
}

fn main() -> int {
	let c = Counter { val: 3 };
	print(c.add(2).mul(5).get());
	print(c.get());
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "25\n3\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestEnumsAndMatch(t *testing.T) {
	src := `
enum State {
	Idle,
	Running,
	Done,
}

fn describe(s: State) -> string {
	match s {
		State.Idle => return "idle";
		State.Running => { return "running"; }
		_ => return "done";
	}
}

fn classify(n: int) -> string {
	match n {
		0 => return "zero";
		1 => return "one";
		_ => return "many";
	}
}

fn main() -> int {
	print(describe(State.Idle));
	print(describe(State.Running));
	print(describe(State.Done));
	print(State.Running == State.Running);
	print(State.Idle != State.Done);
	print(classify(0));
	print(classify(1));
	print(classify(9));
	let word = "yes";
	match word {
		"no" => print(0);
		"yes" => print(1);
		_ => print(-1);
	}
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "idle\nrunning\ndone\ntrue\ntrue\nzero\none\nmany\n1\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestImportsDiamondAndCycle(t *testing.T) {
	dir := t.TempDir()
	// Diamond: main -> {a, b} -> shared
	os.WriteFile(filepath.Join(dir, "shared.vrote"), []byte(`const SHARED = 40;`), 0644)
	os.WriteFile(filepath.Join(dir, "a.vrote"), []byte("import \"shared.vrote\";\nfn fa() -> int { return SHARED + 1; }\n"), 0644)
	os.WriteFile(filepath.Join(dir, "b.vrote"), []byte("import \"shared.vrote\";\nfn fb() -> int { return SHARED + 2; }\n"), 0644)
	mainPath := filepath.Join(dir, "main.vrote")
	os.WriteFile(mainPath, []byte("import \"a.vrote\";\nimport \"b.vrote\";\nfn main() -> int { print(fa() + fb()); return 0; }\n"), 0644)

	out, code := runVroteFile(t, mainPath)
	if code != 0 || out != "83\n" {
		t.Fatalf("diamond import got (%q, %d), want (\"83\\n\", 0)", out, code)
	}

	// Cycle detection: x -> y -> x
	xPath := filepath.Join(dir, "x.vrote")
	yPath := filepath.Join(dir, "y.vrote")
	os.WriteFile(xPath, []byte("import \"y.vrote\";\nfn main() -> int { return 0; }\n"), 0644)
	os.WriteFile(yPath, []byte("import \"x.vrote\";\n"), 0644)
	_, err := compileFile(xPath)
	if err == nil || !strings.Contains(err.Error(), "cyclic import") {
		t.Fatalf("expected cyclic import error, got %v", err)
	}
}

func TestAdvancedTypeErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "assign to const",
			src:  `const X = 5; fn main() -> int { X = 6; return 0; }`,
			want: "cannot assign to constant \"X\"",
		},
		{
			name: "cyclic const",
			src:  `const A = B + 1; const B = A + 1; fn main() -> int { return 0; }`,
			want: "cyclic constant",
		},
		{
			name: "write to string index",
			src:  `fn main() -> int { let s = "hi"; s[0] = 65; return 0; }`,
			want: "index assignment requires vec",
		},
		{
			name: "enum mismatch",
			src:  `enum A { X } enum B { Y } fn main() -> int { let ok = A.X == B.Y; return 0; }`,
			want: "cannot compare A and B",
		},
		{
			name: "duplicate match default",
			src:  `fn main() -> int { match 1 { _ => print(1); _ => print(2); } return 0; }`,
			want: "duplicate default '_'",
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

func TestLanguageDemoExample(t *testing.T) {
	out, code := runVroteFile(t, filepath.Join("examples", "language_demo.vrote"))
	if code != 0 {
		t.Fatalf("language_demo exited %d", code)
	}
	want := "1000000007\n72\neast\n105\n118\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}
