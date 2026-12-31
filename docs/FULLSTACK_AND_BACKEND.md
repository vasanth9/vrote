# Full-Stack & Backend Guide

**vrote** includes an embedded C runtime with everything needed to build standalone native REST APIs, real-time WebSocket services, and full-stack server-side rendered (SSR) web applications — with zero external JS/Node frameworks.

---

## 1. HTTP/1.1 Server

### Single-Threaded Accept Loop
Useful for simple APIs, custom request-level middleware, or exact `MAX_REQS` control (see [api_server.vrote](../examples/api_server.vrote)):

```vrote
fn main() -> int {
    let srv = http_listen(8080); // pass 0 for ephemeral port
    defer http_close(srv);
    print(`Listening on http://127.0.0.1:{http_port(srv)}`);

    loop {
        let req = http_accept(srv);
        let method = http_method(req);
        let path = http_path(req);
        if method == "GET" && path == "/health" {
            http_respond_json(req, 200, "{\"status\":\"ok\"}");
        } else {
            http_respond_json(req, 404, "{\"error\":\"not found\"}");
        }
        http_req_free(req);
    }
    return 0;
}
```
> **Important:** `defer` executes on function exit, **not** at the end of a loop iteration. Always call `http_req_free(req)` explicitly at the end of a manual `http_accept` loop.

### Multi-Threaded `pthread` Worker Pool
For production concurrency, use `http_serve` (or `http_serve_n` for bounded runs / tests) with a `fn(http_req) -> void` handler (see [sqlite_api.vrote](../examples/sqlite_api.vrote)):

```vrote
fn handle(req: http_req) -> void {
    http_enable_cors(req);
    http_set_header(req, "X-Powered-By", "vrote");
    if http_method(req) == "OPTIONS" {
        http_respond_text(req, 204, "");
        return;
    }
    http_respond_json(req, 200, "{\"ok\":true}");
}

fn main() -> int {
    let srv = http_listen(8080);
    defer http_close(srv);
    http_serve(srv, 4, handle); // 4 worker threads
    return 0;
}
```
Worker threads automatically free each `http_req` after the handler returns.

---

## 2. Declarative Router (`:param`)

Register parameterized routes with `router_add` and dispatch them inside your handler:

```vrote
fn get_user(req: http_req) -> void {
    let id = http_param(req, "id");
    let res = json_obj();
    defer json_free(res);
    json_set_str(res, "id", id);
    http_respond_json(req, 200, json_stringify(res));
}

let r = router_new();
router_add(r, "GET", "/users/:id", get_user);

// Inside request handler:
if !router_dispatch(r, req) {
    http_respond_json(req, 404, "{\"error\":\"not found\"}");
}
```

### Request & Response Helpers
- **Request inspection:** `http_method(req)`, `http_path(req)`, `http_param(req, name)`, `http_query(req, name)`, `http_header(req, name)`, `http_cookie(req, name)`, `http_form(req, field)`, `http_body(req)`, `http_client_ip(req)`, `http_elapsed_ms(req)`
- **Response headers & cookies:** `http_set_header(req, k, v)`, `http_enable_cors(req)`, `http_set_cookie(req, name, val, max_age_sec)`
- **Responses:** `http_respond(req, status, content_type, body)`, `http_respond_json(...)`, `http_respond_text(...)`, `http_respond_html(...)`, `http_redirect(req, url, status)`, `http_serve_file(req, filepath)`
- **Access logging:** `http_log_request(req, status)`

---

## 3. JSON Building & Parsing

```vrote
// Parse incoming JSON
let doc = json_parse(http_body(req));
if !json_ok(doc) {
    http_respond_json(req, 400, "{\"error\":\"invalid json\"}");
    return;
}
let name = json_get_str(doc, "name", "");
let age = json_get_int(doc, "age", 0);
json_free(doc);

// Build outgoing JSON
let res = json_obj();
defer json_free(res);
json_set_str(res, "name", name);
json_set_int(res, "age", age);
json_set_bool(res, "active", true);
http_respond_json(req, 200, json_stringify(res));
```
Also supported: `json_arr`, `json_push*`, `json_has`, `json_len`, `json_get`, `json_at`, `json_type`, `json_as_*`, and `json_keys(doc) -> strvec`.

---

## 4. SQLite3 Embedded Database (WAL Mode)

Any program calling `db_*` or `rows_*` automatically compiles `vrote_pro.c` with `-DVROTE_ENABLE_SQLITE` and links `-lsqlite3`.

```vrote
let d = db_open("app.db");
defer db_close(d);

db_exec(d, "CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, role TEXT NOT NULL);");

// Parameterized writes (prevents SQL injection)
let ok = db_exec_2(d, "INSERT INTO users(name, role) VALUES(?, ?);", name, role);
let new_id = db_last_insert_id(d);

// Parameterized reads
let rs = db_query_1(d, "SELECT id, name FROM users WHERE role = ?;", "admin");
defer rows_free(rs);
while rows_next(rs) {
    let id = rows_col_int(rs, 0);
    let uname = rows_col_str(rs, 1);
}

// Or serialize a whole SELECT straight to JSON:
let json_rows = db_to_json(d, "SELECT id, name, role FROM users ORDER BY id;");
```

---

## 5. Security, Auth, Sessions & Rate Limiting

All cryptographic primitives live in pure C (`runtime/c/vrote_sec.c` and `vrote_full.c`) with zero OpenSSL dependency:

- **Hashing & MAC:** `sha256(s)`, `hmac_sha256(key, msg)`
- **Encoding:** `base64_encode`/`base64_decode`, `base64url_encode`/`base64url_decode`, `hex_encode`/`hex_decode`, `url_encode`/`url_decode`, `html_escape`
- **HS256 JWT:** `jwt_sign(payload_json, secret)`, `jwt_verify(token, secret)`, `jwt_payload(token, secret)`
- **CSPRNG & constant-time compare:** `random_hex(bytes)`, `uuid_v4()`, `secure_eq(a, b)`
- **Password hashing:** `hash_password(password, salt, iterations)` — iterated HMAC-SHA256 stretching (note: **not** RFC 2898 PBKDF2)
- **Thread-safe TTL session cache:** `cache_new()`, `cache_set(c, key, val, ttl_ms)`, `cache_get(c, key, fallback)`, `cache_has(c, key)`, `cache_del(c, key)`, `cache_len(c)`, `cache_free(c)`
- **Thread-safe rate limiter:** `rl_new(max_reqs, window_ms)`, `rl_allow(rl, key)`, `rl_free(rl)`
- **Lock-free atomic counter:** `counter_new()`, `counter_inc(c, delta)`, `counter_get(c)`, `counter_set(c, val)`, `counter_free(c)`

---

## 6. Outgoing HTTP/1.1 Client & Logging

```vrote
let body = http_get("http://127.0.0.1:8080/health");
let status = http_last_status(); // thread-local

let resp = http_post("http://127.0.0.1:8080/users", "application/json", "{\"name\":\"Ada\"}");
```
Structured thread-safe JSONL logging to stderr:
```vrote
log_info("server started");
log_warn("rate limit near threshold");
log_error("db insert failed");
```

---

## 7. SSR HTML Templates & `.env` Config

Load environment config from a `.env` file:
```vrote
let cfg = dotenv_load(".env");
defer strmap_free(cfg);
let port = strmap_get(cfg, "PORT", "8080");
```

Render XSS-safe HTML templates (`tmpl_render(tmpl_str, data)` or `tmpl_render_file(path, data)`):
- `{{var}}` — HTML-escaped substitution
- `{{{raw}}}` — unescaped raw HTML (use only for trusted/already-escaped markup)
- `{{#if key}}...{{else}}...{{/if}}` — conditional block (truthy when key exists and is non-empty and not `"false"`/`"0"`)

---

## 8. Native RFC 6455 WebSockets

Handle WebSocket upgrades directly inside an HTTP handler:

```vrote
if ws_is_upgrade(req) {
    let ws = ws_accept(req);
    defer ws_close(ws);
    while ws_is_open(ws) {
        let msg = ws_recv_text(ws);
        if msg == "" { break; }
        ws_send_text(ws, `echo: {msg}`);
    }
    return;
}
```

---

## 9. Walkthrough: TaskFlow Full-Stack App

[examples/fullstack_app/](../examples/fullstack_app/app.vrote) is a complete SSR + Auth + SQLite3 + JSON API app written 100% in vrote:

```bash
cd examples/fullstack_app
../../vrote run app.vrote
# Open http://127.0.0.1:8080
```

| Route | Behavior |
| :--- | :--- |
| `GET /health` | JSON health check with `status`, `uptime_ms`, and atomic `requests` count |
| `GET /static/style.css` | Static asset served via `http_serve_file` |
| `GET /` | SSR page rendered with `tmpl_render_file("templates/index.html", data)` |
| `POST /signup` | Form parsing (`http_form`), random salt, `hash_password`, SQLite3 insert, session cookie |
| `POST /login` | Parameterized lookup, `secure_eq` verification, TTL session in `cache` |
| `POST /logout` | Deletes session from `cache` and expires cookie (`max_age = 0`) |
| `POST /tasks` | Creates authenticated user task in SQLite3 |
| `POST /tasks/:id/toggle` | Toggles task completion (`done = 1 - done`) scoped to `owner` |
| `GET /api/tasks` | Returns authenticated user's tasks as JSON array (401 if unauthenticated) |

Environment variables supported by TaskFlow: `PORT` (default `8080`), `DB_PATH` (`taskflow.db`), `TMPL_PATH` (`templates/index.html`), `CSS_PATH` (`public/style.css`), `MAX_REQS` (`0` = unlimited).
