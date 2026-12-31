package main

import (
	"bufio"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeferLIFO(t *testing.T) {
	src := `
fn compute() -> int {
	defer print("first-in-last-out: 1");
	defer print("first-in-last-out: 2");
	let x = 40;
	defer print(` + "`" + `closing x={x}` + "`" + `);
	print("body");
	return x + 2;
}

fn void_fn() -> void {
	defer print("void-defer-1");
	defer print("void-defer-2");
	print("void-body");
}

fn main() -> int {
	print(compute());
	void_fn();
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "body\nclosing x=40\nfirst-in-last-out: 2\nfirst-in-last-out: 1\n42\nvoid-body\nvoid-defer-2\nvoid-defer-1\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}

	_, err := compileSource(`fn main() -> int { defer return 1; return 0; }`)
	if err == nil || !strings.Contains(err.Error(), "not allowed inside defer") {
		t.Fatalf("expected defer return error, got %v", err)
	}
}

func TestStaticImplMethods(t *testing.T) {
	src := `
struct Point {
	x: float,
	y: float,
}

impl Point {
	fn origin() -> Point {
		return Point { x: 0.0, y: 0.0 };
	}

	fn new(x: float, y: float) -> Point {
		return Point { x: x, y: y };
	}

	fn dist2(self, other: Point) -> float {
		let dx = self.x - other.x;
		let dy = self.y - other.y;
		return dx * dx + dy * dy;
	}
}

fn main() -> int {
	let o = Point::origin();
	let p = Point::new(3.0, 4.0);
	print(o.dist2(p));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 || out != "25\n" {
		t.Fatalf("got (%q, %d), want (\"25\\n\", 0)", out, code)
	}
}

func TestStrVecIndexingAndForEach(t *testing.T) {
	src := `
fn main() -> int {
	let sv = strvec_split("pear,apple,mango", ",");
	defer strvec_free(sv);
	sv[1] += "-pie";
	strvec_sort(sv);
	for s in sv {
		print(s);
	}
	print(strvec_join(sv, "|"));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "apple-pie\nmango\npear\napple-pie|mango|pear\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestMatrixExponentiationAndBitsetKnapsack(t *testing.T) {
	src := `
fn main() -> int {
	// Fibonacci via 2x2 matrix exponentiation mod 1e9+7
	let m = mat_new(2, 2, 0);
	defer mat_free(m);
	mat_set(m, 0, 0, 1);
	mat_set(m, 0, 1, 1);
	mat_set(m, 1, 0, 1);
	let p = mat_pow_mod(m, 50, 1000000007);
	defer mat_free(p);
	print(mat_get(p, 0, 1));

	// Subset-sum DP in O(n * S / 64) using word-packed bitset
	let weights = [3, 5, 11];
	defer vec_free(weights);
	let dp = bitset_new(32);
	defer bitset_free(dp);
	bitset_set(dp, 0);
	for w in weights {
		bitset_or_shl_into(dp, dp, w);
	}
	print(bitset_test(dp, 8));
	print(bitset_test(dp, 14));
	print(bitset_test(dp, 7));
	print(bitset_count(dp));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	// Subset sums of {3, 5, 11}: 0, 3, 5, 8, 11, 14, 16, 19 => 8 reachable sums
	want := "586268941\ntrue\ntrue\nfalse\n8\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestRawTCPSocketsAndHexCSV(t *testing.T) {
	// Hex & CSV
	src := `
fn main() -> int {
	let h = hex_encode("vrote!");
	print(h);
	print(hex_decode(h));

	let esc = csv_escape("a, \"b\"");
	print(esc);
	let row = "id," + esc + ",ok";
	print(csv_get(row, 0));
	print(csv_get(row, 1));
	print(csv_get(row, 2));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "76726f746521\nvrote!\n\"a, \"\"b\"\"\"\nid\na, \"b\"\nok\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}

	// Live TCP echo round-trip
	tcpSrvSrc := `
fn main() -> int {
	let srv = tcp_listen(0);
	defer tcp_close(srv);
	print(tcp_port(srv));
	let client = tcp_accept(srv);
	defer tcp_close(client);
	let msg = tcp_recv(client, 1024);
	tcp_send(client, "echo:" + msg);
	return 0;
}
`
	ir, err := compileSource(tcpSrvSrc)
	if err != nil {
		t.Fatal(err)
	}
	srvBin := filepath.Join(t.TempDir(), "tcp_srv")
	if err := buildBinary(ir, srvBin); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(srvBin)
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
	port := strings.TrimSpace(portLine)

	// Connect with a compiled vrote TCP client!
	clientSrc := fmt.Sprintf(`
fn main() -> int {
	let s = tcp_connect("127.0.0.1", %s);
	defer tcp_close(s);
	tcp_send(s, "ping");
	print(tcp_recv(s, 1024));
	return 0;
}
`, port)
	// Small race safety in case accept hasn't started yet
	time.Sleep(15 * time.Millisecond)
	cout, ccode := runVrote(t, clientSrc)
	if ccode != 0 || cout != "echo:ping\n" {
		t.Fatalf("tcp client got (%q, %d), want (\"echo:ping\\n\", 0)", cout, ccode)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("tcp server error: %v", err)
	}
}

func TestREPLDocAndBench(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "vrote_cli")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	// vrote doc
	docOut, err := exec.Command(bin, "doc", filepath.Join("examples", "language_demo.vrote")).CombinedOutput()
	if err != nil {
		t.Fatalf("doc failed: %s (%v)", string(docOut), err)
	}
	if !strings.Contains(string(docOut), "struct Vec2") || !strings.Contains(string(docOut), "enum Direction") {
		t.Fatalf("unexpected doc output:\n%s", string(docOut))
	}

	// vrote bench
	benchOut, err := exec.Command(bin, "bench", filepath.Join("examples", "fib.vrote"), "-n", "2").CombinedOutput()
	if err != nil {
		t.Fatalf("bench failed: %s (%v)", string(benchOut), err)
	}
	if !strings.Contains(string(benchOut), "avg:") {
		t.Fatalf("unexpected bench output:\n%s", string(benchOut))
	}

	// vrote repl (piped session)
	replCmd := exec.Command(bin, "repl")
	replCmd.Stdin = strings.NewReader("let x = 20\nx + 22\n:quit\n")
	replOut, err := replCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("repl failed: %s (%v)", string(replOut), err)
	}
	if !strings.Contains(string(replOut), "42") {
		t.Fatalf("expected 42 in repl output:\n%s", string(replOut))
	}
}
