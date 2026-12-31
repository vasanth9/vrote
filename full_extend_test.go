package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTemplateStringsTernaryLoopIncDec(t *testing.T) {
	src := `
fn main() -> int {
	let name = "vrote";
	let x = 3;
	let y = 8;
	let mx = x > y ? x : y;
	print(` + "`" + `hi {name}: max={mx}, ok={mx == 8}, f={1.5}` + "`" + `);

	let i = 0;
	let j = 5;
	loop {
		i++;
		j--;
		if i == 3 {
			break;
		}
	}
	print(` + "`" + `{i},{j}` + "`" + `);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "hi vrote: max=8, ok=true, f=1.5\n3,2\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestAdvancedCPAlgorithms(t *testing.T) {
	src := `
fn main() -> int {
	// Lazy segment tree: range add + range sum
	let a = [1, 2, 3, 4, 5];
	let st = lseg_sum_from_vec(a);
	print(lseg_query(st, 0, 4));
	lseg_add(st, 1, 3, 10);
	print(lseg_query(st, 0, 4));
	print(lseg_query(st, 2, 4));
	lseg_free(st);
	vec_free(a);

	// Graph SCC (Kosaraju): 0<->1, 1->2, 2->3<->2 => 2 SCCs
	let g = graph_new(4, 5);
	graph_add_edge(g, 0, 1, 1);
	graph_add_edge(g, 1, 0, 1);
	graph_add_edge(g, 1, 2, 1);
	graph_add_edge(g, 2, 3, 1);
	graph_add_edge(g, 3, 2, 1);
	let scc = graph_scc(g);
	print(scc[0] == scc[1]);
	print(scc[2] == scc[3]);
	print(scc[0] != scc[2]);
	vec_free(scc);
	graph_free(g);

	// Bellman-Ford (handles negative edges)
	let g2 = graph_new(3, 3);
	graph_add_edge(g2, 0, 1, 5);
	graph_add_edge(g2, 1, 2, -3);
	graph_add_edge(g2, 0, 2, 10);
	let bf = graph_bellman_ford(g2, 0);
	vec_print(bf);
	vec_free(bf);
	graph_free(g2);

	// Kruskal MST
	let g3 = graph_new(4, 10);
	graph_add_undirected(g3, 0, 1, 1);
	graph_add_undirected(g3, 1, 2, 2);
	graph_add_undirected(g3, 2, 3, 3);
	graph_add_undirected(g3, 0, 3, 10);
	graph_add_undirected(g3, 0, 2, 5);
	print(graph_mst(g3));
	graph_free(g3);

	// Combinatorics & number theory
	print(nck(10, 3, 1000000007));
	let eg = ext_gcd(35, 15);
	print(35 * eg[1] + 15 * eg[2] == eg[0]);
	vec_free(eg);
	print(euler_phi(12));
	let divs = divisors(12);
	vec_print(divs);
	vec_free(divs);
	let pf = prime_factors(60);
	vec_print(pf);
	vec_free(pf);
	print(isqrt(1000000000000));
	print(fib_mod(50, 1000000007));

	// Extra string algorithms
	print(str_manacher("forgeeksskeegfor"));
	print(str_rolling_hash("vrote") == str_rolling_hash("vrote"));
	print(str_rolling_hash("vrote") != str_rolling_hash("wrote"));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "15\n45\n32\ntrue\ntrue\ntrue\n0 5 2\n6\n120\ntrue\n4\n1 2 3 4 6 12\n2 2 3 5\n1000000\n586268941\n10\ntrue\ntrue\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestRegexCounterFSAndUtilities(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "sub", "deep")
	src := fmt.Sprintf(`
fn main() -> int {
	// Regex
	print(regex_match("^[a-z]+-[0-9]+$", "api-42"));
	print(regex_match("^[a-z]+$", "api-42"));
	print(regex_find("[0-9]+", "port=8080/tcp"));
	print(regex_replace("[0-9]+", "a1b22c333", "#"));

	// Lock-free atomic counter
	let c = counter_new();
	print(counter_inc(c, 5));
	print(counter_inc(c, -2));
	counter_set(c, 99);
	print(counter_get(c));
	counter_free(c);

	// Filesystem & paths
	let d = %q;
	print(dir_mkdir(d));
	let f = path_join(d, "hello.json");
	file_write(f, "{}");
	print(file_size(f));
	print(path_base(f));
	print(path_ext(f));
	print(dir_list(d));
	print(str_len(cwd()) > 0);

	// Exec, rand, uptime, math
	print(str_trim(exec_cmd("echo vrote-exec")));
	let r = rand_int(10, 20);
	print(r >= 10 && r <= 20);
	print(uptime_ms() >= 0);
	print(math_sqrt(16.0));
	print(math_pow(2.0, 5.0));
	print(math_floor(3.9));
	print(math_ceil(3.1));
	print(math_fabs(-2.5));

	// UUID v4 & password hashing
	let u = uuid_v4();
	print(regex_match("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$", u));
	let h1 = hash_password("pw", "salt", 100);
	let h2 = hash_password("pw", "salt", 100);
	let h3 = hash_password("pw2", "salt", 100);
	print(secure_eq(h1, h2) && !secure_eq(h1, h3) && str_len(h1) == 64);

	// HTML & URL escaping
	print(html_escape("<a href=\"x\">'&'</a>"));
	let enc = url_encode("hello world&x=1");
	print(url_decode(enc));
	return 0;
}
`, nested)

	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "true\nfalse\n8080\na#b#c#\n5\n3\n99\ntrue\n2\nhello.json\n.json\nhello.json\ntrue\nvrote-exec\ntrue\ntrue\n4\n32\n3\n4\n2.5\ntrue\ntrue\n&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;\nhello world&x=1\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestCookiesStaticFileAndTraversalGuard(t *testing.T) {
	dir := t.TempDir()
	asset := filepath.Join(dir, "index.html")
	os.WriteFile(asset, []byte("<h1>static ok</h1>"), 0644)

	src := fmt.Sprintf(`
fn main() -> int {
	let srv = http_listen(0);
	print(http_port(srv));

	for i in 0..3 {
		let req = http_accept(srv);
		let p = http_path(req);
		if p == "/cookie" {
			let sid = http_cookie(req, "session");
			http_set_cookie(req, "seen", "yes", 60);
			http_respond_text(req, 200, sid);
		} else if p == "/static" {
			if !http_serve_file(req, %q) {
				http_respond_text(req, 404, "missing");
			}
		} else {
			if !http_serve_file(req, "../secret.txt") {
				http_respond_text(req, 403, "blocked");
			}
		}
		http_req_free(req);
	}
	http_close(srv);
	return 0;
}
`, asset)

	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	bin := filepath.Join(dir, "cookie_srv")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary failed: %v", err)
	}

	cmd := exec.Command(bin)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()

	portLine, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	base := "http://127.0.0.1:" + strings.TrimSpace(portLine)
	client := &http.Client{Timeout: 3 * time.Second}

	// 1. Cookie read + Set-Cookie
	r1, _ := http.NewRequest("GET", base+"/cookie", nil)
	r1.AddCookie(&http.Cookie{Name: "session", Value: "abc123"})
	resp1, err := client.Do(r1)
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()
	if string(b1) != "abc123" || !strings.Contains(resp1.Header.Get("Set-Cookie"), "seen=yes") {
		t.Fatalf("cookie test failed: body=%q set-cookie=%q", string(b1), resp1.Header.Get("Set-Cookie"))
	}

	// 2. Static file served with text/html MIME
	resp2, err := client.Get(base + "/static")
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != 200 || !strings.Contains(resp2.Header.Get("Content-Type"), "text/html") || string(b2) != "<h1>static ok</h1>" {
		t.Fatalf("static failed: status=%d ct=%q body=%q", resp2.StatusCode, resp2.Header.Get("Content-Type"), string(b2))
	}

	// 3. Traversal blocked
	resp3, err := client.Get(base + "/bad")
	if err != nil {
		t.Fatal(err)
	}
	b3, _ := io.ReadAll(resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != 403 || string(b3) != "blocked" {
		t.Fatalf("traversal guard failed: status=%d body=%q", resp3.StatusCode, string(b3))
	}

	if err := cmd.Wait(); err != nil {
		t.Fatalf("server failed: %v", err)
	}
}

func TestAtomicCounterUnderConcurrency(t *testing.T) {
	src := `
fn main() -> int {
	let c = counter_new();
	let srv = http_listen(0);
	print(http_port(srv));
	http_close(srv);
	// Sanity-check atomic counter with repeated calls
	for i in 0..1000 {
		counter_inc(c, 1);
	}
	print(counter_get(c));
	counter_free(c);
	return 0;
}
`
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		out, code := runVrote(t, src)
		if code != 0 || !strings.HasSuffix(out, "\n1000\n") {
			t.Errorf("unexpected counter output (%d): %q", code, out)
		}
	}()
	wg.Wait()
}

func TestCLISubcommands(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "vrote_cli")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	// vrote version
	vOut, err := exec.Command(bin, "version").Output()
	if err != nil || !strings.Contains(string(vOut), "vrote") {
		t.Fatalf("version failed: %q (%v)", string(vOut), err)
	}

	// vrote check
	cOut, err := exec.Command(bin, "check", filepath.Join("examples", "sqlite_api.vrote")).CombinedOutput()
	if err != nil || !strings.Contains(string(cOut), "ok:") {
		t.Fatalf("check failed: %q (%v)", string(cOut), err)
	}

	// vrote test
	tOut, err := exec.Command(bin, "test", filepath.Join("examples", "tests.vrote")).CombinedOutput()
	if err != nil {
		t.Fatalf("test failed: %s (%v)", string(tOut), err)
	}
	if strings.Count(string(tOut), "PASS ") != 4 {
		t.Fatalf("expected 4 PASS lines, got:\n%s", string(tOut))
	}

	// vrote build -O3
	outExe := filepath.Join(t.TempDir(), "fib_o3")
	bOut, err := exec.Command(bin, "build", filepath.Join("examples", "fib.vrote"), "-o", outExe, "-O3").CombinedOutput()
	if err != nil || !strings.Contains(string(bOut), "-O3") {
		t.Fatalf("build -O3 failed: %q (%v)", string(bOut), err)
	}
}
