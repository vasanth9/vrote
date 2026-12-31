package main

import (
	"hash/adler32"
	"hash/crc32"
	"fmt"
	"strings"
	"testing"
)

func TestTypeAliasesAndBitwiseCompound(t *testing.T) {
	src := `
type Num = int;
type UserId = Num;
type UnaryOp = fn(Num) -> Num;

struct Account {
	id: UserId,
}

fn apply(x: UserId, f: UnaryOp) -> Num {
	return f(x);
}

fn main() -> int {
	let a = Account { id: 7 };
	print(apply(a.id, fn(n: Num) -> Num { return n * 6; }));

	let flags = 0b1010;
	flags |= 0b0101;
	print(flags);
	flags &= 0b1100;
	print(flags);
	flags ^= 0b1001;
	print(flags);
	flags <<= 2;
	print(flags);
	flags >>= 1;
	print(flags);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "42\n15\n12\n5\n20\n10\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}

	_, err := compileSource(`type A = B; type B = A; fn main() -> int { return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "cyclic type alias") {
		t.Fatalf("expected cyclic type alias error, got %v", err)
	}
}

func TestDeadCodeElimination(t *testing.T) {
	src := `
fn main() -> int {
	return 0;
	print("unreachable");
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ir, "unreachable") {
		t.Fatalf("expected dead code after return to be eliminated:\n%s", ir)
	}
}

func TestStdlibV09AllCategories(t *testing.T) {
	wantCRC := crc32.ChecksumIEEE([]byte("123456789"))
	wantAdler := adler32.Checksum([]byte("Wikipedia"))

	src := fmt.Sprintf(`
fn main() -> int {
	// 1. Char / ASCII
	assert(char_is_alpha(str_ord("A")), "is_alpha");
	assert(char_is_digit(str_ord("7")), "is_digit");
	assert(char_is_alnum(str_ord("z")), "is_alnum");
	assert(char_is_space(str_ord(" ")), "is_space");
	assert(char_is_upper(str_ord("Q")), "is_upper");
	assert(char_is_lower(str_ord("q")), "is_lower");
	assert(char_is_hex(str_ord("F")), "is_hex");
	assert(char_from_code(char_to_upper(str_ord("a"))) == "A", "to_upper");
	assert(char_from_code(char_to_lower(str_ord("Z"))) == "z", "to_lower");
	assert(str_is_empty("") && !str_is_empty("x"), "is_empty");
	assert(str_is_int("-42") && !str_is_int("42a"), "is_int");
	assert(str_is_alpha("vrote") && !str_is_alpha("vrote2"), "str_is_alpha");

	// 2. Extended Strings
	assert(str_index_of("ababa", "ba") == 1, "index_of");
	assert(str_last_index_of("ababa", "ba") == 3, "last_index_of");
	assert(str_count("aaa", "a") == 3, "count");
	assert(str_repeat("ab", 3) == "ababab", "repeat");
	assert(str_reverse("vrote") == "etorv", "reverse");
	assert(str_pad_left("7", 3, "0") == "007", "pad_left");
	assert(str_pad_right("hi", 5, ".") == "hi...", "pad_right");
	assert(str_center("x", 5, "-") == "--x--", "center");
	assert(str_trim_left("  hi") == "hi", "trim_left");
	assert(str_trim_right("hi  ") == "hi", "trim_right");
	assert(str_strip_prefix("pre_x", "pre_") == "x", "strip_prefix");
	assert(str_strip_suffix("x.vrote", ".vrote") == "x", "strip_suffix");
	assert(str_slice("abcdef", 1, -1) == "bcde", "slice");
	assert(str_capitalize("hELLO") == "Hello", "capitalize");
	assert(str_title("hello vrote lang") == "Hello Vrote Lang", "title");
	assert(str_is_blank(" \t\n") && !str_is_blank("a"), "is_blank");
	assert(str_eq_fold("VroTe", "vrote"), "eq_fold");
	assert(str_truncate("hello world", 8, "...") == "hello...", "truncate");
	let lines = str_lines("a\nb\r\nc");
	defer strvec_free(lines);
	assert(strvec_len(lines) == 3 && lines[1] == "b", "lines");
	let words = str_words("  one   two\tthree ");
	defer strvec_free(words);
	assert(strvec_len(words) == 3 && words[2] == "three", "words");

	// 3. Extended Math
	assert(math_pi() > 3.14 && math_e() > 2.71 && math_tau() > 6.28, "constants");
	assert(math_isinf(math_inf()) && !math_isnan(1.0), "inf/nan");
	assert(math_hypot(3.0, 4.0) == 5.0, "hypot");
	assert(math_cbrt(27.0) == 3.0, "cbrt");
	assert(math_log2(16.0) == 4.0 && math_log10(1000.0) == 3.0, "logs");
	assert(math_lerp(0.0, 10.0, 0.25) == 2.5, "lerp");
	assert(math_clamp_f(15.0, 0.0, 10.0) == 10.0, "clamp_f");
	assert(clamp(-5, 0, 10) == 0 && sign(-9) == -1 && pow_int(2, 10) == 1024, "int math");

	// 4. Vector Stats & Helpers
	let v = [10, 2, 8, 4, 6];
	defer vec_free(v);
	assert(vec_sum(v) == 30, "vec_sum");
	assert(vec_min(v) == 2 && vec_max(v) == 10, "vec_min/max");
	assert(vec_argmin(v) == 1 && vec_argmax(v) == 0, "argmin/argmax");
	assert(vec_mean(v) == 6.0 && vec_median(v) == 6.0, "mean/median");
	assert(vec_variance(v) == 8.0, "variance");
	assert(vec_contains(v, 8) && vec_index_of(v, 8) == 2, "contains/index_of");
	assert(vec_count_val(v, 4) == 1, "count_val");
	let sl = vec_slice(v, 1, 4);
	defer vec_free(sl);
	assert(vec_sum(sl) == 14, "vec_slice");
	let rng = vec_range(0, 10, 2);
	defer vec_free(rng);
	assert(vec_sum(rng) == 20, "vec_range");
	let cl = vec_clone(rng);
	defer vec_free(cl);
	let cat = vec_concat(cl, sl);
	defer vec_free(cat);
	assert(vec_len(cat) == 8, "vec_concat");

	// 5. Date / Time
	assert(time_unix_sec() > 1700000000 && time_year() >= 2024, "time");
	assert(time_is_leap_year(2024) && !time_is_leap_year(1900) && time_is_leap_year(2000), "leap");
	assert(time_format(0, "%%Y-%%m-%%d") == "1970-01-01", "time_format");
	assert(str_len(time_iso_utc()) == 20 && str_len(time_date_str()) == 10, "iso/date");

	// 6. ANSI colors
	assert(str_starts_with(ansi_green("ok"), char_from_code(27) + "[32m"), "ansi");
	assert(str_len(ansi_bold("x")) > 1, "ansi_bold");

	// 7. Checksums, hashes & ciphers
	assert(crc32("123456789") == %d, "crc32");
	assert(adler32("Wikipedia") == %d, "adler32");
	assert(fnv1a("vrote") == fnv1a("vrote") && djb2("a") != djb2("b"), "hashes");
	assert(rot13(rot13("Hello, Vrote!")) == "Hello, Vrote!", "rot13");
	assert(str_len(xor_cipher_hex("abc", "k")) == 6, "xor_cipher_hex");

	// 8. OS / System Info
	assert(os_name() == "macos" || os_name() == "linux", "os_name");
	assert(str_len(arch_name()) > 0 && pid() > 0 && cpu_count() >= 1, "sys info");
	assert(env_has("PATH"), "env_has");

	print("ALL_V09_STDLIB_OK");
	return 0;
}
`, wantCRC, wantAdler)

	out, code := runVrote(t, src)
	if code != 0 || out != "ALL_V09_STDLIB_OK\n" {
		t.Fatalf("got (%q, %d), want (\"ALL_V09_STDLIB_OK\\n\", 0)", out, code)
	}
}
