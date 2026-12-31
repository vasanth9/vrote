package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSQLiteParameterizedAndJSON(t *testing.T) {
	src := `
fn main() -> int {
	let d = db_open(":memory:");
	print(db_exec(d, "CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, score INTEGER);"));
	print(db_exec_2(d, "INSERT INTO users(name, score) VALUES(?, ?);", "Ada", "100"));
	print(db_last_insert_id(d));
	// Parameterized insert safely handles quotes & SQL injection payloads.
	let evil = "O'Brien; DROP TABLE users;--";
	print(db_exec_2(d, "INSERT INTO users(name, score) VALUES(?, ?);", evil, "42"));
	print(db_changes(d));

	let rs = db_query_1(d, "SELECT id, name, score FROM users WHERE name = ?;", evil);
	if rows_next(rs) {
		print(rows_col_int(rs, 0));
		print(rows_col_str(rs, 1));
		print(rows_col_int(rs, 2));
	}
	rows_free(rs);

	print(db_to_json(d, "SELECT name, score FROM users ORDER BY id;"));
	db_close(d);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "true\ntrue\n1\ntrue\n1\n2\nO'Brien; DROP TABLE users;--\n42\n[{\"name\":\"Ada\",\"score\":100},{\"name\":\"O'Brien; DROP TABLE users;--\",\"score\":42}]\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestStructuredJSONLogging(t *testing.T) {
	src := `
fn main() -> int {
	log_info("server \"started\"");
	log_warn("slow query");
	log_error("boom");
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "logtest")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary failed: %v", err)
	}
	cmd := exec.Command(bin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 log lines, got %d: %q", len(lines), stderr.String())
	}
	wantLevels := []string{"INFO", "WARN", "ERROR"}
	wantMsgs := []string{`server "started"`, "slow query", "boom"}
	for i, line := range lines {
		var entry map[string]string
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid JSON log line %d: %q (%v)", i, line, err)
		}
		if entry["level"] != wantLevels[i] || entry["msg"] != wantMsgs[i] || entry["ts"] == "" {
			t.Fatalf("line %d unexpected entry: %#v", i, entry)
		}
	}
}

func TestHTTPClientGetAndPost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ping":
			w.WriteHeader(200)
			// Flush to trigger chunked transfer encoding on Go's net/http server.
			fmt.Fprint(w, "pong-")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			fmt.Fprint(w, "chunked")
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(201)
			w.Write(body)
		default:
			w.WriteHeader(404)
			fmt.Fprint(w, "nope")
		}
	}))
	defer srv.Close()

	src := fmt.Sprintf(`
fn main() -> int {
	let r1 = http_get(%q);
	print(http_last_status());
	print(r1);

	let r2 = http_post(%q, "application/json", "{\"ok\":true}");
	print(http_last_status());
	print(r2);

	let r3 = http_get(%q);
	print(http_last_status());
	print(r3);
	return 0;
}
`, srv.URL+"/ping", srv.URL+"/echo", srv.URL+"/missing")

	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "200\npong-chunked\n201\n{\"ok\":true}\n404\nnope\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestConcurrentHTTPServeWorkerPool(t *testing.T) {
	src := `
fn handle(req: http_req) -> void {
	http_enable_cors(req);
	http_set_header(req, "X-Powered-By", "vrote");
	sleep_ms(40);
	let res = json_obj();
	json_set_str(res, "path", http_path(req));
	json_set_int(res, "elapsed", http_elapsed_ms(req));
	http_respond_json(req, 200, json_stringify(res));
	json_free(res);
}

fn main() -> int {
	let srv = http_listen(0);
	print(http_port(srv));
	http_serve_n(srv, 4, 8, handle);
	http_close(srv);
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "pool_server")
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
		t.Fatalf("failed reading port: %v", err)
	}
	base := "http://127.0.0.1:" + strings.TrimSpace(portLine)

	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Get(fmt.Sprintf("%s/work/%d", base, id))
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				errs <- fmt.Errorf("req %d status=%d", id, resp.StatusCode)
				return
			}
			if resp.Header.Get("Access-Control-Allow-Origin") != "*" {
				errs <- fmt.Errorf("req %d missing CORS header", id)
				return
			}
			if resp.Header.Get("X-Powered-By") != "vrote" {
				errs <- fmt.Errorf("req %d missing X-Powered-By header", id)
				return
			}
			body, _ := io.ReadAll(resp.Body)
			var obj map[string]any
			if err := json.Unmarshal(body, &obj); err != nil {
				errs <- fmt.Errorf("req %d invalid json %q: %v", id, string(body), err)
				return
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	// 8 * 40ms sequentially = 320ms; with 4 workers it should finish well under 250ms.
	if elapsed >= 260*time.Millisecond {
		t.Fatalf("expected concurrent execution under 260ms, took %v", elapsed)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("server exited with error: %v", err)
	}
}

func TestSQLiteAPICompiles(t *testing.T) {
	ir, err := compileFile(filepath.Join("examples", "sqlite_api.vrote"))
	if err != nil {
		t.Fatalf("compileFile sqlite_api.vrote failed: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "sqlite_api")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary sqlite_api failed: %v", err)
	}
}
