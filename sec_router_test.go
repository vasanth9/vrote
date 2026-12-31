package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCryptoSHA256AndHMAC(t *testing.T) {
	wantHash := sha256.Sum256([]byte("abc"))
	wantHashHex := hex.EncodeToString(wantHash[:])

	mac := hmac.New(sha256.New, []byte("secret-key"))
	mac.Write([]byte("hello vrote"))
	wantMacHex := hex.EncodeToString(mac.Sum(nil))

	src := fmt.Sprintf(`
fn main() -> int {
	let h = sha256("abc");
	let m = hmac_sha256("secret-key", "hello vrote");
	assert(secure_eq(h, %q), "sha256 mismatch");
	assert(secure_eq(m, %q), "hmac mismatch");
	assert(!secure_eq("abc", "abd"), "secure_eq should reject diff");
	assert(!secure_eq("abc", "abcd"), "secure_eq should reject len diff");
	let tok = random_hex(16);
	assert(str_len(tok) == 32, "random_hex length");
	print("ok");
	return 0;
}
`, wantHashHex, wantMacHex)

	out, code := runVrote(t, src)
	if code != 0 || out != "ok\n" {
		t.Fatalf("got (%q, %d), want (\"ok\\n\", 0)", out, code)
	}
}

func TestBase64AndJWT(t *testing.T) {
	src := `
fn main() -> int {
	let enc = base64_encode("vrote:backend!");
	print(enc);
	print(base64_decode(enc));
	let uenc = base64url_encode("a+b/c==");
	print(base64url_decode(uenc));

	let tok = jwt_sign("{\"sub\":\"42\",\"role\":\"admin\"}", "super-secret");
	print(jwt_verify(tok, "super-secret"));
	print(jwt_verify(tok, "wrong-secret"));
	print(jwt_verify(tok + "x", "super-secret"));
	print(jwt_payload(tok, "super-secret"));
	print(jwt_payload(tok, "wrong-secret"));
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "dnJvdGU6YmFja2VuZCE=\nvrote:backend!\na+b/c==\ntrue\nfalse\nfalse\n{\"sub\":\"42\",\"role\":\"admin\"}\n\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestTTLCache(t *testing.T) {
	src := `
fn main() -> int {
	let c = cache_new();
	cache_set(c, "persist", "yes", 0);
	cache_set(c, "temp", "alive", 60);
	print(cache_len(c));
	print(cache_get(c, "temp", "gone"));
	sleep_ms(90);
	print(cache_has(c, "temp"));
	print(cache_get(c, "temp", "gone"));
	print(cache_get(c, "persist", "gone"));
	print(cache_del(c, "persist"));
	print(cache_len(c));
	cache_free(c);
	return 0;
}
`
	out, code := runVrote(t, src)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "2\nalive\nfalse\ngone\nyes\ntrue\n0\n"
	if out != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out, want)
	}
}

func TestAssertFailure(t *testing.T) {
	src := `
fn main() -> int {
	assert(1 == 2, "math broke");
	return 0;
}
`
	_, code := runVrote(t, src)
	if code == 0 {
		t.Fatal("expected non-zero exit code on failed assert")
	}
}

func TestRouterPathParamsHTMLAndRedirect(t *testing.T) {
	src := `
fn get_user_post(req: http_req) -> void {
	let uid = http_param(req, "id");
	let pid = http_param(req, "pid");
	let res = json_obj();
	json_set_str(res, "user", uid);
	json_set_str(res, "post", pid);
	http_respond_json(req, 200, json_stringify(res));
	json_free(res);
}

fn page(req: http_req) -> void {
	http_respond_html(req, 200, "<h1>vrote</h1>");
}

fn old_route(req: http_req) -> void {
	http_redirect(req, "/page", 302);
}

fn main() -> int {
	let r = router_new();
	router_add(r, "GET", "/users/:id/posts/:pid", get_user_post);
	router_add(r, "GET", "/page", page);
	router_add(r, "GET", "/old", old_route);

	let srv = http_listen(0);
	print(http_port(srv));

	for i in 0..4 {
		let req = http_accept(srv);
		if !router_dispatch(r, req) {
			http_respond_text(req, 404, "not found");
		}
		http_req_free(req);
	}

	http_close(srv);
	router_free(r);
	return 0;
}
`
	ir, err := compileSource(src)
	if err != nil {
		t.Fatalf("compileSource failed: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "router_srv")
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

	noRedirect := &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 1. /users/7/posts/99
	r1, err := noRedirect.Get(base + "/users/7/posts/99")
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(r1.Body)
	r1.Body.Close()
	if r1.StatusCode != 200 || string(b1) != `{"user":"7","post":"99"}` {
		t.Fatalf("param route got status=%d body=%q", r1.StatusCode, string(b1))
	}

	// 2. /page (HTML)
	r2, err := noRedirect.Get(base + "/page")
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != 200 || !strings.Contains(r2.Header.Get("Content-Type"), "text/html") || string(b2) != "<h1>vrote</h1>" {
		t.Fatalf("html route got status=%d ct=%q body=%q", r2.StatusCode, r2.Header.Get("Content-Type"), string(b2))
	}

	// 3. /old (302 redirect)
	r3, err := noRedirect.Get(base + "/old")
	if err != nil {
		t.Fatal(err)
	}
	r3.Body.Close()
	if r3.StatusCode != 302 || r3.Header.Get("Location") != "/page" {
		t.Fatalf("redirect route got status=%d loc=%q", r3.StatusCode, r3.Header.Get("Location"))
	}

	// 4. /unknown (404 fallback)
	r4, err := noRedirect.Get(base + "/unknown")
	if err != nil {
		t.Fatal(err)
	}
	b4, _ := io.ReadAll(r4.Body)
	r4.Body.Close()
	if r4.StatusCode != 404 || string(b4) != "not found" {
		t.Fatalf("404 fallback got status=%d body=%q", r4.StatusCode, string(b4))
	}

	if err := cmd.Wait(); err != nil {
		t.Fatalf("server exited with error: %v", err)
	}
}
