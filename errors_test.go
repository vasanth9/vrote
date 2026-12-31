package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileTimeSafetyChecks(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "int division by literal zero",
			src:  `fn main() -> int { let x = 10; return x / 0; }`,
			want: "division by zero",
		},
		{
			name: "int modulo by literal zero",
			src:  `fn main() -> int { let x = 10; return x % 0; }`,
			want: "modulo by zero",
		},
		{
			name: "compound slash assign zero",
			src:  `fn main() -> int { let x = 10; x /= 0; return x; }`,
			want: "division by zero",
		},
		{
			name: "compound percent assign zero",
			src:  `fn main() -> int { let x = 10; x %= 0; return x; }`,
			want: "division by zero",
		},
		{
			name: "shift left out of range",
			src:  `fn main() -> int { let x = 1; return x << 64; }`,
			want: "shift count 64 out of range",
		},
		{
			name: "shift right negative",
			src:  `fn main() -> int { let x = 8; return x >> -1; }`,
			want: "shift count -1 out of range",
		},
		{
			name: "compound shift out of range",
			src:  `fn main() -> int { let x = 1; x <<= 70; return x; }`,
			want: "shift count 70 out of range",
		},
		{
			name: "duplicate int match arm",
			src:  `fn main() -> int { match 1 { 1 => print(1); 1 => print(2); _ => print(0); } return 0; }`,
			want: "duplicate match arm for 1",
		},
		{
			name: "duplicate bool match arm",
			src:  `fn main() -> int { match true { true => print(1); true => print(2); false => print(0); } return 0; }`,
			want: "duplicate match arm for true",
		},
		{
			name: "duplicate string match arm",
			src:  `fn main() -> int { match "a" { "a" => print(1); "a" => print(2); _ => print(0); } return 0; }`,
			want: `duplicate match arm for "a"`,
		},
		{
			name: "duplicate unit enum match arm",
			src: `enum Color { Red, Green, Blue }
fn main() -> int {
	match Color.Red {
		Color.Red => print(1);
		Color.Red => print(2);
		_ => print(0);
	}
	return 0;
}`,
			want: "duplicate match arm for Color.Red",
		},
		{
			name: "duplicate payload enum match arm",
			src: `enum Opt { Some(int), None }
fn main() -> int {
	let o = Opt::Some(5);
	match o {
		Opt::Some(a) => print(a);
		Opt::Some(b) => print(b);
		_ => print(0);
	}
	return 0;
}`,
			want: "duplicate match arm for Opt::Some",
		},
		{
			name: "unreachable arm after default",
			src:  `fn main() -> int { match 1 { _ => print(0); 1 => print(1); } return 0; }`,
			want: "unreachable match arm after default '_'",
		},
		{
			name: "non-exhaustive enum match",
			src: `enum Light { Red, Yellow, Green }
fn main() -> int {
	match Light.Red {
		Light.Red => print(1);
	}
	return 0;
}`,
			want: "non-exhaustive match on enum \"Light\" (missing: Green, Yellow",
		},
		{
			name: "unknown cast target type",
			src:  `fn main() -> int { let x = 5 as NotAType; return 0; }`,
			want: `unknown cast target type "NotAType"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileSource(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %q, want substring %q", err.Error(), tc.want)
			}
		})
	}

	// Exhaustive enum match without '_' should compile cleanly.
	okSrc := `enum Light { Red, Yellow, Green }
fn main() -> int {
	match Light.Green {
		Light.Red => return 1;
		Light.Yellow => return 2;
		Light.Green => return 0;
	}
}`
	if _, err := compileSource(okSrc); err != nil {
		t.Fatalf("expected exhaustive enum match to compile, got %v", err)
	}
}

func TestDidYouMeanSuggestions(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "typo in print intrinsic",
			src:  `fn main() -> int { prnit("hi"); return 0; }`,
			want: `did you mean "print"?`,
		},
		{
			name: "typo in runtime builtin",
			src:  `fn main() -> int { let v = vec_new(); vec_psuh(v, 1); return 0; }`,
			want: `did you mean "vec_push"?`,
		},
		{
			name: "typo in variable",
			src:  `fn main() -> int { let total_hits = 10; return totl_hits; }`,
			want: `did you mean "total_hits"?`,
		},
		{
			name: "typo in struct field",
			src: `struct Point { x: int, y_coord: int }
fn main() -> int { let p = Point { x: 1, y_coord: 2 }; return p.y_cord; }`,
			want: `did you mean "y_coord"?`,
		},
		{
			name: "typo in struct literal name",
			src: `struct Point { x: int }
fn main() -> int { let p = Pionts { x: 1 }; return p.x; }`,
			want: `did you mean "Point"?`,
		},
		{
			name: "typo in method",
			src: `struct Box { val: int }
impl Box { fn get_value(self) -> int { return self.val; } }
fn main() -> int { let b = Box { val: 7 }; return b.get_valeu(); }`,
			want: `did you mean "get_value"?`,
		},
		{
			name: "typo in enum variant",
			src: `enum Status { Active, Inactive }
fn main() -> int { let s = Status.Actve; return 0; }`,
			want: `did you mean "Active"?`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileSource(tc.src)
			if err == nil {
				t.Fatalf("expected error with %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestFormattedDiagnosticsAndIOErrors(t *testing.T) {
	src := "fn main() -> int {\n    prnit(\"hi\");\n    return 0;\n}\n"
	tmp := t.TempDir()
	badFile := filepath.Join(tmp, "typo.vr")
	if err := os.WriteFile(badFile, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := compileFile(badFile)
	if err == nil {
		t.Fatal("expected compile error")
	}
	t.Setenv("NO_COLOR", "1")
	diag := formatDiagnostic(err)
	for _, want := range []string{
		"error[type]: undefined function \"prnit\"",
		"--> " + badFile + ":2:5",
		"prnit(\"hi\");",
		"^",
		"hint: did you mean \"print\"?",
	} {
		if !strings.Contains(diag, want) {
			t.Fatalf("diagnostic missing %q:\n%s", want, diag)
		}
	}

	// Build CLI binary and verify graceful missing file & directory errors.
	bin := filepath.Join(tmp, "vrote")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	missingOut, err := exec.Command(bin, "check", filepath.Join(tmp, "does_not_exist.vr")).CombinedOutput()
	if err == nil || !strings.Contains(string(missingOut), "error[io]: file not found") {
		t.Fatalf("expected graceful missing-file error, got err=%v out=%s", err, missingOut)
	}
	dirOut, err := exec.Command(bin, "check", tmp).CombinedOutput()
	if err == nil || !strings.Contains(string(dirOut), "expected a .vr source file, got a directory") {
		t.Fatalf("expected graceful directory error, got err=%v out=%s", err, dirOut)
	}
}
