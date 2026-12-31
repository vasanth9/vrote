package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTemplateEngineAndXSS(t *testing.T) {
	src := `
fn main() -> int {
	let data = strmap_new();
	defer strmap_free(data);
	strmap_set(data, "name", "<script>alert(1)</script>");
	strmap_set(data, "raw", "<b>safe</b>");
	strmap_set(data, "show", "true");
	strmap_set(data, "hide", "false");

	let tpl = "<h1>{{name}}</h1>{{{raw}}}|{{#if show}}YES{{else}}NO{{/if}}|{{#if hide}}BAD{{else}}GOOD{{/if}}";
	print(tmpl_render(tpl, data));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "<h1>&lt;script&gt;alert(1)&lt;/script&gt;</h1><b>safe</b>|YES|GOOD\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestFormParserDotEnvAndKeys(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	os.WriteFile(envPath, []byte("# comment\nPORT=9090\nSECRET=\"top secret\"\n"), 0644)

	src := fmt.Sprintf(`
fn main() -> int {
	let env = dotenv_load(%q);
	defer strmap_free(env);
	print(strmap_get(env, "PORT", ""));
	print(strmap_get(env, "SECRET", ""));
	let sk = strmap_keys(env);
	defer strvec_free(sk);
	strvec_sort(sk);
	print(strvec_join(sk, ","));

	let doc = json_parse("{\"b\":2,\"a\":1}");
	defer json_free(doc);
	let jk = json_keys(doc);
	defer strvec_free(jk);
	strvec_sort(jk);
	print(strvec_join(jk, ","));
	return 0;
}
`, envPath)
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "9090\ntop secret\nPORT,SECRET\na,b\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestRateLimiter(t *testing.T) {
	src := `
fn main() -> int {
	let rl = rl_new(2, 70);
	defer rl_free(rl);
	print(rl_allow(rl, "1.2.3.4"));
	print(rl_allow(rl, "1.2.3.4"));
	print(rl_allow(rl, "1.2.3.4"));
	print(rl_allow(rl, "5.6.7.8"));
	sleep_ms(90);
	print(rl_allow(rl, "1.2.3.4"));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "true\ntrue\nfalse\ntrue\ntrue\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestWebSocketRFC6455EndToEnd(t *testing.T) {
	src := `
fn main() -> int {
	let srv = http_listen(0);
	defer http_close(srv);
	print(http_port(srv));

	let req = http_accept(srv);
	if ws_is_upgrade(req) {
		let ws = ws_accept(req);
		defer ws_close(ws);
		while ws_is_open(ws) {
			let msg = ws_recv_text(ws);
			if !ws_is_open(ws) {
				break;
			}
			ws_send_text(ws, "ws-echo:" + msg);
		}
	} else {
		http_respond_text(req, 400, "not ws");
	}
	http_req_free(req);
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "ws_srv")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatal(err)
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
	addr := "127.0.0.1:" + strings.TrimSpace(portLine)

	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// RFC 6455 handshake
	wsKey := "dGhlIHNhbXBsZSBub25jZQ=="
	fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", addr, wsKey)
	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil || !strings.Contains(status, "101") {
		t.Fatalf("expected 101 Switching Protocols, got %q (%v)", status, err)
	}
	var acceptHdr string
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if line == "\r\n" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "sec-websocket-accept:") {
			acceptHdr = strings.TrimSpace(strings.SplitN(line, ":", 2)[1])
		}
	}
	h := sha1.Sum([]byte(wsKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	wantAccept := base64.StdEncoding.EncodeToString(h[:])
	if acceptHdr != wantAccept {
		t.Fatalf("Sec-WebSocket-Accept got %q, want %q", acceptHdr, wantAccept)
	}

	// Helper to send a masked client frame
	sendMasked := func(opcode byte, payload []byte) {
		mask := [4]byte{0x12, 0x34, 0x56, 0x78}
		hdr := []byte{0x80 | opcode, 0x80 | byte(len(payload))}
		hdr = append(hdr, mask[:]...)
		for i, b := range payload {
			hdr = append(hdr, b^mask[i&3])
		}
		conn.Write(hdr)
	}
	readFrame := func() (byte, []byte) {
		hdr := make([]byte, 2)
		if _, err := io.ReadFull(br, hdr); err != nil {
			t.Fatal(err)
		}
		n := int(hdr[1] & 0x7F)
		if n == 126 {
			ext := make([]byte, 2)
			io.ReadFull(br, ext)
			n = int(binary.BigEndian.Uint16(ext))
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(br, payload); err != nil {
			t.Fatal(err)
		}
		return hdr[0] & 0x0F, payload
	}

	// Send Ping -> expect Pong
	sendMasked(0x9, []byte("hi"))
	op, data := readFrame()
	if op != 0xA || string(data) != "hi" {
		t.Fatalf("expected pong 'hi', got op=%d data=%q", op, string(data))
	}

	// Send Text -> expect echo
	sendMasked(0x1, []byte("hello-vrote"))
	op, data = readFrame()
	if op != 0x1 || string(data) != "ws-echo:hello-vrote" {
		t.Fatalf("expected text echo, got op=%d data=%q", op, string(data))
	}

	// Send Close -> server closes cleanly
	sendMasked(0x8, nil)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("ws server error: %v", err)
	}
}

func TestFullStackAppEndToEnd(t *testing.T) {
	appDir := filepath.Join("examples", "fullstack_app")
	ir, err := compileFile(filepath.Join(appDir, "app.vrote"))
	if err != nil {
		t.Fatalf("compileFile app.vrote failed: %v", err)
	}
	tmpDir := t.TempDir()
	bin := filepath.Join(tmpDir, "taskflow")
	if err := buildBinary(ir, bin); err != nil {
		t.Fatalf("buildBinary app.vrote failed: %v", err)
	}

	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"PORT=0",
		"MAX_REQS=7",
		"DB_PATH="+filepath.Join(tmpDir, "test.db"),
		"TMPL_PATH="+filepath.Join(appDir, "templates", "index.html"),
		"CSS_PATH="+filepath.Join(appDir, "public", "style.css"),
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()

	banner, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	// Banner format: "TaskFlow listening on http://127.0.0.1:<port>\n"
	idx := strings.LastIndex(banner, ":")
	base := "http://127.0.0.1:" + strings.TrimSpace(banner[idx+1:])

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	// 1. /health
	r1, err := client.Get(base + "/health")
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(r1.Body)
	r1.Body.Close()
	if r1.StatusCode != 200 || !strings.Contains(string(b1), `"status":"ok"`) {
		t.Fatalf("health unexpected: %d %q", r1.StatusCode, string(b1))
	}

	// 2. /static/style.css
	r2, err := client.Get(base + "/static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != 200 || !strings.Contains(r2.Header.Get("Content-Type"), "text/css") {
		t.Fatalf("css unexpected: %d %q", r2.StatusCode, r2.Header.Get("Content-Type"))
	}

	// 3. POST /signup (follows 302 -> GET / = reqs #3 and #4)
	r3, err := client.PostForm(base+"/signup", url.Values{"username": {"ada"}, "password": {"secret123"}})
	if err != nil {
		t.Fatal(err)
	}
	b3, _ := io.ReadAll(r3.Body)
	r3.Body.Close()
	if r3.StatusCode != 200 || !strings.Contains(string(b3), "Signed in as <strong>ada</strong>") {
		t.Fatalf("signup unexpected: %d %q", r3.StatusCode, string(b3))
	}

	// 4. POST /tasks with XSS payload (follows 302 -> GET / = reqs #5 and #6)
	r4, err := client.PostForm(base+"/tasks", url.Values{"title": {"Ship <vrote> 1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	b4, _ := io.ReadAll(r4.Body)
	r4.Body.Close()
	if !strings.Contains(string(b4), "Ship &lt;vrote&gt; 1.0") {
		t.Fatalf("expected XSS-escaped task in SSR HTML:\n%s", string(b4))
	}

	// 5. GET /api/tasks (req #7)
	r5, err := client.Get(base + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	b5, _ := io.ReadAll(r5.Body)
	r5.Body.Close()
	var tasks []map[string]any
	if err := json.Unmarshal(b5, &tasks); err != nil || len(tasks) != 1 || tasks[0]["title"] != "Ship <vrote> 1.0" {
		t.Fatalf("api/tasks unexpected: %d %q (%v)", r5.StatusCode, string(b5), err)
	}

	if err := cmd.Wait(); err != nil {
		t.Fatalf("taskflow exited with error: %v", err)
	}
}
