package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runVroteWithStdin(t *testing.T, src, stdin string) (stdout string, exitCode int) {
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
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			if stderr.Len() > 0 {
				t.Logf("stderr: %s", stderr.String())
			}
			return out.String(), exitErr.ExitCode()
		}
		t.Fatalf("running binary failed: %v", err)
	}
	return out.String(), 0
}

func TestVecAlgorithms(t *testing.T) {
	src := `
fn main() -> int {
	let v: vec = vec_new();
	let i: int = 40;
	while i >= 1 {
		vec_push(v, i % 10);
		i = i - 1;
	}
	vec_sort(v);
	print(vec_len(v));
	print(vec_lower_bound(v, 5));
	print(vec_upper_bound(v, 5));
	print(vec_binary_search(v, 9));
	print(vec_binary_search(v, 10));
	let u: int = vec_unique(v);
	print(u);
	vec_print(v);
	vec_sort_desc(v);
	print(vec_get(v, 0));
	vec_reverse(v);
	print(vec_get(v, 0));
	let p: vec = vec_prefix_sum(v);
	print(vec_get(p, 10));
	vec_free(p);
	vec_free(v);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "40\n20\n24\ntrue\nfalse\n10\n0 1 2 3 4 5 6 7 8 9\n9\n0\n45\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestDequeAndHeaps(t *testing.T) {
	src := `
fn main() -> int {
	let d: deque = deque_new();
	let i: int = 0;
	while i < 20 {
		if i % 2 == 0 {
			deque_push_back(d, i);
		} else {
			deque_push_front(d, i);
		}
		i = i + 1;
	}
	print(deque_len(d));
	print(deque_front(d));
	print(deque_back(d));
	print(deque_pop_front(d));
	print(deque_pop_back(d));
	print(deque_get(d, 0));
	deque_free(d);

	let v: vec = vec_new();
	vec_push(v, 7);
	vec_push(v, 1);
	vec_push(v, 9);
	vec_push(v, 3);
	vec_push(v, 5);

	let mn: minheap = minheap_from_vec(v);
	minheap_push(mn, 0);
	while !minheap_empty(mn) {
		print(minheap_pop(mn));
	}
	minheap_free(mn);

	let mx: maxheap = maxheap_from_vec(v);
	print(maxheap_top(mx));
	print(maxheap_pop(mx));
	print(maxheap_top(mx));
	maxheap_free(mx);
	vec_free(v);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "20\n19\n18\n19\n18\n17\n0\n1\n3\n5\n7\n9\n9\n9\n7\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestDSUBITSegTree(t *testing.T) {
	src := `
fn main() -> int {
	// DSU
	let d: dsu = dsu_new(6);
	print(dsu_union(d, 0, 1));
	print(dsu_union(d, 1, 2));
	print(dsu_union(d, 0, 2));
	print(dsu_same(d, 0, 2));
	print(dsu_same(d, 0, 3));
	print(dsu_size(d, 2));
	print(dsu_components(d));
	dsu_free(d);

	// BIT (0-based public API)
	let a: vec = vec_new();
	vec_push(a, 1);
	vec_push(a, 2);
	vec_push(a, 3);
	vec_push(a, 4);
	vec_push(a, 5);
	let b: bit = bit_from_vec(a);
	print(bit_range_sum(b, 1, 3));
	print(bit_lower_bound(b, 6));
	bit_add(b, 2, 10);
	print(bit_range_sum(b, 1, 3));
	bit_free(b);

	// Segment trees (sum, min, max)
	let ssum: segtree = segtree_sum_from_vec(a);
	let smin: segtree = segtree_min_from_vec(a);
	let smax: segtree = segtree_max_from_vec(a);
	print(segtree_query(ssum, 1, 4));
	print(segtree_query(smin, 1, 3));
	print(segtree_query(smax, 0, 3));
	segtree_add(ssum, 2, 7);
	segtree_set(smin, 2, -5);
	segtree_set(smax, 1, 99);
	print(segtree_query(ssum, 1, 4));
	print(segtree_query(smin, 1, 3));
	print(segtree_query(smax, 0, 3));
	segtree_free(ssum);
	segtree_free(smin);
	segtree_free(smax);
	vec_free(a);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "true\ntrue\nfalse\ntrue\nfalse\n3\n4\n9\n2\n19\n14\n2\n4\n21\n-5\n99\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestHashMapBackwardShiftDelete(t *testing.T) {
	src := `
fn main() -> int {
	let m: hashmap = hashmap_new();
	let i: int = 0;
	while i < 200 {
		hashmap_set(m, i * 1000003, i);
		i = i + 1;
	}
	print(hashmap_len(m));

	// Delete every even key and verify odd keys remain intact
	i = 0;
	while i < 200 {
		if i % 2 == 0 {
			hashmap_del(m, i * 1000003);
		}
		i = i + 1;
	}
	print(hashmap_len(m));

	let ok: bool = true;
	i = 0;
	while i < 200 {
		let k: int = i * 1000003;
		if i % 2 == 0 {
			if hashmap_has(m, k) {
				ok = false;
			}
		} else {
			if hashmap_get(m, k, -1) != i {
				ok = false;
			}
		}
		i = i + 1;
	}
	print(ok);
	print(hashmap_inc(m, 42, 5));
	print(hashmap_inc(m, 42, 3));
	hashmap_free(m);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "200\n100\ntrue\n5\n8\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestGraphAlgorithms(t *testing.T) {
	src := `
fn main() -> int {
	let g: graph = graph_new(5, 6);
	graph_add_edge(g, 0, 1, 10);
	graph_add_edge(g, 0, 2, 3);
	graph_add_edge(g, 2, 1, 1);
	graph_add_edge(g, 1, 3, 2);
	graph_add_edge(g, 2, 3, 8);
	graph_add_edge(g, 3, 4, 1);

	let bfs: vec = graph_bfs(g, 0);
	vec_print(bfs);
	let dij: vec = graph_dijkstra(g, 0);
	vec_print(dij);
	let topo: vec = graph_topo_sort(g);
	print(vec_len(topo));
	vec_free(bfs);
	vec_free(dij);
	vec_free(topo);
	graph_free(g);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "0 1 1 2 3\n0 4 3 6 7\n5\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestMathStringsAndFastIO(t *testing.T) {
	src := `
fn main() -> int {
	print(abs(-17));
	print(min(9, 3));
	print(max(9, 3));
	print(popcount(255));
	print(ctz(8));
	print(gcd(48, 18));
	print(lcm(12, 18));
	print(mod_pow(2, 10, 1000000007));
	let inv: int = mod_inv(3, 1000000007);
	print((3 * inv) % 1000000007);
	print(is_prime(1000000007));
	print(is_prime(1000000009));
	print(is_prime(1000000008));

	let primes: vec = sieve(100);
	print(vec_len(primes));
	print(vec_back(primes));
	vec_free(primes);

	print(str_len("ababa"));
	print(str_char_at("abc", 1));
	print(str_kmp_search("abxabcabcaby", "abcaby"));
	print(str_kmp_count("ababa", "aba"));
	let z: vec = str_z_array("aabxaabx");
	vec_print(z);
	vec_free(z);

	// Fast I/O
	let sum: int = 0;
	let word: string = read_word();
	print(word);
	while has_next() {
		sum = sum + read_int();
	}
	print(sum);
	return 0;
}
`
	out, code := runVroteWithStdin(t, src, "  vrote  10 -3 25\n  8  ")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "17\n3\n9\n8\n3\n6\n36\n1024\n1\ntrue\ntrue\nfalse\n25\n97\n5\n98\n6\n2\n8 1 0 0 4 1 0 0\nvrote\n40\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestHandleTypeSafety(t *testing.T) {
	_, err := compileSource(`
fn main() -> int {
	let d: dsu = dsu_new(5);
	vec_push(d, 1);
	return 0;
}
`)
	if err == nil || !strings.Contains(err.Error(), "expects vec, got dsu") {
		t.Fatalf("expected handle type error, got %v", err)
	}

	_, err = compileSource(`
fn main() -> int {
	let v: vec = vec_new();
	print(v);
	return 0;
}
`)
	if err == nil || !strings.Contains(err.Error(), "cannot print vec") {
		t.Fatalf("expected print handle error, got %v", err)
	}
}

func TestCPDemoExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("examples", "cp_demo.vrote"))
	if err != nil {
		t.Fatal(err)
	}
	out, code := runVrote(t, string(data))
	if code != 0 {
		t.Fatalf("cp_demo exited %d", code)
	}
	want := "3\ntrue\n1 2 5 9\n2\n5\ntrue\n3\n3\n0 3 1 4\n1024\ntrue\n2\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}
