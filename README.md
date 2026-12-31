# vrote

A statically typed compiled programming language written in Go targeting **LLVM IR** and native machine code (via `clang -O0..-O3`), with **SHA-256 cached C runtimes**, a **competitive programming library**, and a **full-stack production backend runtime**.

## Pipeline

```
source.vrote [+ imports] -> Lexer -> Parser -> Type Checker -> LLVM IR (.ll) [+ cached runtime .o] -> clang -O2/-O3 -> native binary
```

## CLI

```bash
cd /Users/vasanth/Desktop/programming/vrote
go build -o vrote .

./vrote version                                     # compiler version
./vrote check examples/sqlite_api.vrote             # fast type-check only
./vrote emit examples/hello.vrote                   # print generated LLVM IR
./vrote test examples/tests.vrote                   # run all test "..." blocks
./vrote build examples/fib.vrote -o fib -O3         # compile with optimization level
./vrote run examples/sqlite_api.vrote [args...]     # compile and run immediately
./vrote bench examples/fib.vrote -n 5               # benchmark with -O3 (min/avg/max ms)
./vrote doc examples/language_demo.vrote            # generate Markdown API docs
./vrote repl                                        # interactive native REPL
```

> Programs that don't call runtime built-ins compile with zero runtime objects linked. Runtime C modules are compiled once and cached by SHA-256 in `/tmp/vrote-rt-cache/`. SQLite3 (`-lsqlite3`) is linked only when `db_*` functions are used.

## Language Features

- **Modules:** `import "path.vrote";` with relative resolution, diamond deduplication, and cycle detection
- **Constants:** compile-time `const MOD = 1000000007;` with constant folding and shadowing
- **Types:** `int` (`i64`), `float` (`double`), `bool` (`i1`), `string` (`ptr`), `void`, `fn(T...) -> R` (first-class functions), `struct` (nested, value semantics), `enum` (unit variants **and tagged payload unions** like `Result::Ok(int)` / `Result::Err(string)`)
- **First-class functions & lambdas:** `let f = fn(x: int) -> int { return x * 2; };`, indirect calls `f(5)`, `vec_map`, `vec_filter`, `vec_reduce`, `vec_for_each`, `vec_any`, `vec_all`, `vec_sort_by`, `strvec_map`, `strvec_filter`
- **Methods:** `impl Struct { fn origin() -> Struct; fn method(self, ...); fn move(mut self, ...); }` — static (`Struct::origin()`), immutable chaining, and zero-copy in-place `mut self` mutation
- **Type aliases:** `type UserId = int;`, `type Handler = fn(http_req) -> void;` (with cycle detection)
- **Optimizer pass:** AST constant folding, algebraic simplification, and dead-code elimination after `return`/`break`/`continue` ([fold.go](file:///Users/vasanth/Desktop/programming/vrote/opt/fold.go))
- **Extended Stdlib ([vrote_stdlib.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_stdlib.c)):** 100+ additional functions — char/ASCII, extended strings (`str_slice`/`lines`/`words`/`pad_*`/`title`/`truncate`/`eq_fold`), math/trig/hyperbolic/lerp/clamp, vector stats (`vec_sum`/`min`/`max`/`mean`/`median`/`variance`/`slice`/`range`/`concat`), UTC date/time, ANSI terminal colors, checksums (`crc32`, `adler32`, `fnv1a`, `djb2`, `rot13`, `xor_cipher_hex`), and OS info (`os_name`, `arch_name`, `pid`, `hostname`, `cpu_count`, `env_has`)
- **Bitwise compound assignments:** `&=`, `|=`, `^=`, `<<=`, `>>=`
- **Literals & casts:** `0xFF`, `0b1010_0101`, `0o755`, `1_000_000_007`, and `expr as Type` casts
- **Diagnostics:** `print`, `eprint` (stderr), `assert`, `panic`
- **Cleanup:** `defer stmt;` (LIFO execution on every `return` and `void` function exit)
- **Type inference:** `let x = 10;` and explicit `let x: int = 10;`
- **Template strings:** `` `hello {name}! sum={a + b}, ok={flag}` `` (auto-converts `int`, `float`, `bool`, `enum`)
- **Arrays & indexing:** `[1, 2, 3]` literals (`vec`), `v[i]` / `sv[i]` / `s[i]`, indexed `=` & compound assignment, `for x in v` / `for s in sv`
- **Operators:** arithmetic (`+ - * / %`), bitwise (`& | ^ ~ << >>`), comparisons (`== != < <= > >=`), short-circuit `&& || !`, ternary `cond ? a : b`, string `+`/`+=`/ordering, compound assignments (`+= -= *= /= %=`), `i++;` / `i--;`
- **Control flow:** `if / else if / else`, `match` (`int`, `bool`, `string`, `enum`, `_`), `loop`, `while`, `for i in a..b`, `for i in a..=b`, `for x in v`, `break`, `continue`
- **Built-in test runner:** `test "description" { assert(cond, "msg"); }` executed via `vrote test`
- **Conversions & I/O:** `to_float`, `to_int`, `print` (`int`, `float`, `bool`, `string`, `enum`)
- **Typed handles:** `vec`, `strvec`, `matrix`, `bitset`, `deque`, `minheap`, `maxheap`, `dsu`, `bit`, `segtree`, `lseg`, `hashmap`, `graph`, `strmap`, `cache`, `counter`, `ratelimit`, `json`, `http_server`, `http_req`, `router`, `tcp_socket`, `ws_conn`, `db`, `rows`

## Competitive Programming Library ([vrote_rt.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_rt.c))

- **Fast I/O:** `read_int`, `read_word`, `has_next` (64 KiB buffered `fread`)
- **`vec` + Sort/Search:** contiguous `i64`, **Introsort** (`vec_sort`, `vec_sort_desc`), `vec_unique`, `vec_reverse`, `vec_lower_bound`, `vec_upper_bound`, `vec_binary_search`, `vec_prefix_sum`, `vec_print`
- **`deque`:** power-of-2 ring buffer, $O(1)$ ends + `deque_get`
- **`minheap` / `maxheap`:** flat binary heap with Floyd's $O(n)$ `*_from_vec`
- **`dsu`:** single negative-size array, iterative path halving + union by size
- **`bit` (Fenwick):** $O(n)$ build, $O(\log n)$ `bit_add`, `bit_prefix_sum`, `bit_range_sum`, binary-lifting `bit_lower_bound`
- **`segtree`:** iterative bottom-up `sum`/`min`/`max` (exact $2n$ memory)
- **`lseg` (Lazy SegTree):** `lseg_sum`, `lseg_sum_from_vec`, `lseg_add(l, r, d)`, `lseg_query(l, r)`
- **`hashmap` (`int -> int`):** SplitMix64, split arrays (17 B/slot), tombstone-free backward-shift delete
- **`graph` (CSR / forward-star):** `graph_bfs`, `graph_dijkstra`, `graph_topo_sort`, iterative Kosaraju `graph_scc`, `graph_bellman_ford`, Kruskal `graph_mst`
- **Math / Combinatorics:** `abs`, `min`, `max`, `popcount`, `ctz`, `clz`, `gcd`, `lcm`, `ext_gcd`, `mod_pow`, `mod_inv`, `nck`, `euler_phi`, `divisors`, `prime_factors`, `isqrt`, `fib_mod`, Miller-Rabin `is_prime`, bit-packed odd-only `sieve(n)` ($n/16$ bytes)
- **Strings:** `str_len`, `str_char_at`, `str_kmp_search`, `str_kmp_count`, `str_z_array`, `str_manacher`, `str_rolling_hash` (mod $2^{61}-1$)

## Backend, Security & Systems Libraries

- **HTTP/1.1 Server & Router ([vrote_backend.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_backend.c)):** `http_listen`, `http_port`, `http_accept`, multi-threaded `pthread` worker pool (`http_serve`, `http_serve_n`), `:param` `router` (`router_new`, `router_add`, `router_dispatch`, `http_param`), `http_query`, `http_header`, `http_body`, `http_set_header`, `http_enable_cors`, `http_elapsed_ms`, `http_respond*` (`json`/`text`/`html`/`redirect`)
- **HTTP Client, SQLite3 & Logging ([vrote_pro.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_pro.c)):** `http_get`, `http_post`, `http_last_status` (chunked support, thread-local), SQLite3 WAL + parameterized `db_exec*`/`db_query*`/`db_to_json`/`rows_*`, thread-safe JSONL `log_info`/`log_warn`/`log_error`
- **Crypto, JWT & TTL Cache ([vrote_sec.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_sec.c)):** `sha256`, `hmac_sha256`, `base64_*`, `base64url_*`, `jwt_sign`/`jwt_verify`/`jwt_payload` (HS256), `random_hex`, `secure_eq`, `assert`, mutex-protected TTL `cache`
- **Regex, Atomic Counter, FS, Math & Web Utils ([vrote_full.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_full.c)):** `regex_match`/`regex_find`/`regex_replace`, lock-free `counter`, `dir_list`/`dir_mkdir`/`path_join`/`path_base`/`path_ext`/`file_size`/`cwd`, `exec_cmd`, `rand_int`, `uptime_ms`, `math_*`, `uuid_v4`, `hash_password`, `html_escape`, `url_encode`/`url_decode`, `http_cookie`/`http_set_cookie`/`http_serve_file`
- **StringVec, Matrix, Bitset, TCP & CSV ([vrote_net.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_net.c)):** `strvec` (`strvec_split`/`join`/`sort`, `sv[i]`, `for s in sv`), `matrix` (`mat_new`, `mat_mul_mod`, `mat_pow_mod`), 64-bit word-packed `bitset` (`bitset_or_shl_into`, hardware `bitset_count`), raw POSIX `tcp_socket` (`tcp_listen`/`accept`/`connect`/`send`/`recv`/`close`), `hex_encode`/`hex_decode`, `csv_escape`/`csv_get`
- **Full-Stack Web Runtime ([vrote_fullstack.c](file:///Users/vasanth/Desktop/programming/vrote/runtime/c/vrote_fullstack.c)):** XSS-safe HTML SSR templates (`tmpl_render`, `tmpl_render_file`: `{{var}}`, `{{{raw}}}`, `{{#if k}}...{{else}}...{{/if}}`), `http_form`, `http_client_ip`, `http_log_request`, `dotenv_load`, `strmap_keys`, `json_keys`, thread-safe `ratelimit` (`rl_new`, `rl_allow`, `rl_free`), and native **RFC 6455 WebSockets** (`ws_is_upgrade`, `ws_accept`, `ws_send_text`, `ws_recv_text`, `ws_is_open`, `ws_close`)

## Examples

- [hello.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/hello.vrote) — hello world
- [fib.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/fib.vrote) — recursive Fibonacci
- [fizzbuzz.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/fizzbuzz.vrote) — FizzBuzz
- [cp_demo.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/cp_demo.vrote) — competitive programming showcase
- [features.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/features.vrote) — structs, floats, bitwise, range loops
- [language_demo.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/language_demo.vrote) — imports, `const`, `impl` chaining, `enum`/`match`, arrays, `for-in`
- [tests.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/tests.vrote) — built-in `vrote test` blocks
- [api_server.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/api_server.vrote) — JSON REST KV API
- [sqlite_api.vrote](file:///Users/vasanth/Desktop/programming/vrote/examples/sqlite_api.vrote) — multi-threaded SQLite3 REST API with CORS & JSONL logs
- [fullstack_app/](file:///Users/vasanth/Desktop/programming/vrote/examples/fullstack_app/app.vrote) — **TaskFlow**: complete full-stack SSR + Auth + SQLite3 + JSON API app written 100% in **vrote** (zero JS frameworks!)
