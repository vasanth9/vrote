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
	"testing"
	"time"
)

func TestBackendStringsAndConversions(t *testing.T) {
	src := `
fn main() -> int {
	print(str_starts_with("/api/users", "/api"));
	print(str_ends_with("report.json", ".json"));
	print(str_contains("hello world", "lo wo"));
	print(str_substr("vrote-lang", 6, 4));
	print(str_trim("  hi there\t\n"));
	print(str_to_lower("HeLLo"));
	print(str_to_upper("vrote"));
	print(str_replace("a-b-c", "-", "::"));
	print(str_split_count("users/42/posts", "/"));
	print(str_split_get("users/42/posts", "/", 1));
	print(int_to_str(-123) + "|" + float_to_str(2.5) + "|" + bool_to_str(true));
	print(str_to_int("9876", -1));
	print(str_to_int("bad", -1));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "true\ntrue\ntrue\nlang\nhi there\nhello\nVROTE\na::b::c\n3\n42\n-123|2.5|true\n9876\n-1\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestStrMapBackwardShiftDelete(t *testing.T) {
	src := `
fn main() -> int {
	let m = strmap_new();
	for i in 0..100 {
		strmap_set(m, "k" + int_to_str(i), "v" + int_to_str(i));
	}
	print(strmap_len(m));
	for i in 0..100 {
		if i % 2 == 0 {
			strmap_del(m, "k" + int_to_str(i));
		}
	}
	print(strmap_len(m));
	let ok = true;
	for i in 0..100 {
		let k = "k" + int_to_str(i);
		if i % 2 == 0 {
			if strmap_has(m, k) {
				ok = false;
			}
		} else {
			if strmap_get(m, k, "") != "v" + int_to_str(i) {
				ok = false;
			}
		}
	}
	print(ok);
	strmap_set(m, "k1", "updated");
	print(strmap_get(m, "k1", ""));
	strmap_free(m);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "100\n50\ntrue\nupdated\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestFileIOEnvTimeAndArgs(t *testing.T) {
	dir := t.TempDir()
	fpath := filepath.Join(dir, "note.txt")
	src := fmt.Sprintf(`
fn main() -> int {
	let p = %q;
	print(file_write(p, "line1\n"));
	print(file_append(p, "line2\n"));
	print(file_exists(p));
	print(file_read(p));
	print(file_delete(p));
	print(file_exists(p));

	print(env_get("VROTE_TEST_ENV", "fallback"));
	print(env_get("VROTE_MISSING_XYZ", "fallback"));

	let t0 = now_ms();
	sleep_ms(5);
	let t1 = now_ms();
	print(t1 >= t0 && t0 > 0);

	print(args_len());
	print(args_get(1));
	print(args_get(2));
	return 0;
}
`, fpath)

	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	bin := filepath.Join(dir, "prog")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary failed: %v", err)
	}
	cmd := exec.Command(bin, "alpha", "beta")
	cmd.Env = append(os.Environ(), "VROTE_TEST_ENV=configured")
	outBytes, err := cmd.Output()
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	out := string(outBytes)
	want := "true\ntrue\ntrue\nline1\nline2\n\ntrue\nfalse\nconfigured\nfallback\ntrue\n3\nalpha\nbeta\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestJSONBuilderAndParser(t *testing.T) {
	src := `
fn main() -> int {
	let root = json_obj();
	json_set_str(root, "name", "vrote");
	json_set_str(root, "quote", "hi \"there\"\n");
	json_set_int(root, "version", 2);
	json_set_float(root, "score", 9.5);
	json_set_bool(root, "fast", true);
	json_set_null(root, "empty");

	let arr = json_arr();
	json_push_int(arr, 10);
	json_push_int(arr, 20);
	json_push_str(arr, "ok");
	json_set(root, "items", arr);

	let s = json_stringify(root);
	let parsed = json_parse(s);
	print(json_ok(parsed));
	print(json_get_str(parsed, "name", ""));
	print(json_get_str(parsed, "quote", ""));
	print(json_get_int(parsed, "version", -1));
	print(json_get_float(parsed, "score", -1.0));
	print(json_get_bool(parsed, "fast", false));
	print(json_type(json_get(parsed, "empty")));

	let items = json_get(parsed, "items");
	print(json_len(items));
	print(json_as_int(json_at(items, 1)));
	print(json_as_str(json_at(items, 2)));

	let bad = json_parse("{not valid");
	print(json_ok(bad));

	json_free(parsed);
	json_free(root);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "true\nvrote\nhi \"there\"\n\n2\n9.5\ntrue\nnull\n3\n20\nok\nfalse\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestHTTPServerEndToEnd(t *testing.T) {
	// Server binds ephemeral port 0, prints actual port, serves 3 requests, and exits cleanly.
	src := `
fn main() -> int {
	let store = strmap_new();
	let srv = http_listen(0);
	print(http_port(srv));

	for i in 0..3 {
		let req = http_accept(srv);
		let method = http_method(req);
		let path = http_path(req);

		if method == "GET" && path == "/hello" {
			let who = http_query(req, "name");
			let tok = http_header(req, "X-Token");
			let res = json_obj();
			json_set_str(res, "greeting", "hi " + who);
			json_set_str(res, "token", tok);
			http_respond_json(req, 200, json_stringify(res));
			json_free(res);
		} else if method == "POST" && path == "/items" {
			let doc = json_parse(http_body(req));
			let k = json_get_str(doc, "key", "");
			let v = json_get_str(doc, "val", "");
			strmap_set(store, k, v);
			http_respond_json(req, 201, "{\"saved\":true}");
			json_free(doc);
		} else if method == "GET" && path == "/items" {
			let k = http_query(req, "key");
			if strmap_has(store, k) {
				http_respond_text(req, 200, strmap_get(store, k, ""));
			} else {
				http_respond_text(req, 404, "missing");
			}
		} else {
			http_respond_text(req, 404, "not found");
		}
		http_req_free(req);
	}

	http_close(srv);
	strmap_free(store);
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "server")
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

	reader := bufio.NewReader(stdout)
	portLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("failed reading port: %v", err)
	}
	port := strings.TrimSpace(portLine)
	base := "http://127.0.0.1:" + port

	client := &http.Client{Timeout: 3 * time.Second}

	// 1. GET /hello with query string (URL-decoded) and custom header
	req1, _ := http.NewRequest("GET", base+"/hello?name=vrote%20lang", nil)
	req1.Header.Set("X-Token", "secret123")
	resp1, err := client.Do(req1)
	if err != nil {
		t.Fatalf("GET /hello failed: %v", err)
	}
	b1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()
	if resp1.StatusCode != 200 || resp1.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("GET /hello unexpected status=%d ct=%q", resp1.StatusCode, resp1.Header.Get("Content-Type"))
	}
	if string(b1) != `{"greeting":"hi vrote lang","token":"secret123"}` {
		t.Fatalf("GET /hello body=%q", string(b1))
	}

	// 2. POST /items with JSON body
	resp2, err := client.Post(base+"/items", "application/json", strings.NewReader(`{"key":"lang","val":"vrote"}`))
	if err != nil {
		t.Fatalf("POST /items failed: %v", err)
	}
	b2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != 201 || string(b2) != `{"saved":true}` {
		t.Fatalf("POST /items unexpected status=%d body=%q", resp2.StatusCode, string(b2))
	}

	// 3. GET /items?key=lang reads stored value back
	resp3, err := client.Get(base + "/items?key=lang")
	if err != nil {
		t.Fatalf("GET /items failed: %v", err)
	}
	b3, _ := io.ReadAll(resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != 200 || string(b3) != "vrote" {
		t.Fatalf("GET /items unexpected status=%d body=%q", resp3.StatusCode, string(b3))
	}

	if err := cmd.Wait(); err != nil {
		t.Fatalf("server exited with error: %v", err)
	}
}

func TestAPIServerCompiles(t *testing.T) {
	ir, err := compileFile(filepath.Join("examples", "api_server.vrote"))
	if err != nil {
		t.Fatalf("compileFile api_server.vrote failed: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "api_server")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary api_server failed: %v", err)
	}
}
