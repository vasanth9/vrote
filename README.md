<p align="center">
  <img src="assets/vrote-logo.svg" alt="vrote (.vr) programming language" width="760" />
</p>

# vrote (`.vr`)

**vrote** (`0.9.0`, source extension `.vr`) is a statically typed, compiled programming language written in Go targeting **LLVM IR** and native machine code (via `clang -O0..-O3/-Os`). It ships with **SHA-256 cached pure-C runtimes**, a **competitive programming library**, and a **full-stack production backend runtime** — **480 built-in functions** (473 runtime + 7 compiler intrinsics).

```
source.vr [+ imports] -> Lexer -> Parser -> Type Checker -> opt/fold -> LLVM IR (.ll) -> clang -O2/-O3 -> native binary
```

## Quick Start

```bash
git clone https://github.com/vasanth9/vrote.git
cd vrote
go build -o vrote .

./vrote version                                     # compiler version
./vrote check examples/sqlite_api.vr             # fast type-check only
./vrote emit examples/hello.vr                   # print generated LLVM IR
./vrote test examples/tests.vr                   # run all test "..." blocks
./vrote build examples/fib.vr -o fib -O3         # compile native executable
./vrote run examples/sqlite_api.vr [args...]     # compile and run immediately
./vrote bench examples/fib.vr -n 5               # benchmark with -O3 (min/avg/max ms)
./vrote doc examples/language_demo.vr            # generate Markdown API docs
./vrote repl                                        # interactive native REPL
```

> Programs without runtime calls link zero runtime objects. When used, embedded C modules in `runtime/c/` are compiled once and cached by SHA-256 in `$TMPDIR/vrote-rt-cache/`. SQLite3 (`-lsqlite3`) is linked only when `db_*` / `rows_*` symbols are used.

## Documentation

| Guide | What It Covers |
| :--- | :--- |
| [Getting Started](docs/GETTING_STARTED.md) | Prerequisites, building from source, full CLI reference, REPL, `vrote test`, and running all examples |
| [Language Guide](docs/LANGUAGE_GUIDE.md) | Lexical rules, types, structs, `impl` (`self`, `mut self`, `Type::fn`), unit & tagged payload enums, lambdas, aliases, operator precedence, `defer`, intrinsics |
| [Standard Library Reference](docs/STDLIB_REFERENCE.md) | Complete signatures and C runtime symbols for all **480** built-ins (7 compiler intrinsics + 473 runtime functions across 39 sections) |
| [Full-Stack & Backend Guide](docs/FULLSTACK_AND_BACKEND.md) | HTTP/1.1 servers, `pthread` worker pools, `:param` router, JSON, SQLite3 WAL, crypto/JWT, cache, rate limiter, SSR templates, WebSockets, and the TaskFlow walkthrough |
| [Architecture & Internals](docs/ARCHITECTURE.md) | Compiler pipeline, package map, AST folding/DCE optimizer, LLVM IR layout, 9 embedded C runtime modules, and 72-test suite overview |

## Highlights

- **Core language:** `import` (relative, diamond dedup, cycle check), `const`, `type` aliases, `struct`, `impl` (static, value, `mut self`), unit & tagged payload `enum`, `match`, first-class `fn` types & anonymous lambdas, `defer` (block-safe LIFO), template strings, ternary, `loop`/`while`/`for..in`, `as` casts, `0x`/`0b`/`0o`/`_` literals, bitwise compound ops (`&=`, `|=`, `^=`, `<<=`, `>>=`), built-in `test` runner
- **Competitive programming:** fast buffered I/O, `vec` (introsort & binary search), `deque`, `minheap`/`maxheap`, `dsu`, `bit` (Fenwick), `segtree`, `lseg`, `hashmap` (SplitMix64, backward-shift delete), CSR `graph` (BFS, Dijkstra, topo sort, Kosaraju SCC, Bellman-Ford, Kruskal MST), `matrix` (`mat_pow_mod`), 64-bit word-packed `bitset`, number theory/combinatorics, KMP/Z/Manacher/rolling hash
- **Backend & full-stack:** HTTP/1.1 server & `pthread` worker pool, `:param` router, HTTP/1.1 client, SQLite3 WAL + parameterized queries, JSON builder/parser, JSONL logging, pure-C SHA-256/HMAC/Base64/HS256 JWT/CSPRNG/`secure_eq`, `hash_password` (iterated HMAC-SHA256), TTL `cache`, `ratelimit`, atomic `counter`, regex, fs/path/`exec_cmd`, XSS-safe HTML SSR templates, `.env` loader, cookies/forms/static files, raw POSIX TCP sockets, native RFC 6455 WebSockets
- **Extended stdlib:** char/ASCII, extended strings, trig/hyperbolic/lerp/clamp math, vector stats & slicing, UTC date/time, ANSI terminal colors, checksums/ciphers (`crc32`, `adler32`, `fnv1a`, `djb2`, `rot13`, `xor_cipher_hex`), OS/system info

## Examples

- [hello.vr](examples/hello.vr) — hello world
- [fib.vr](examples/fib.vr) — recursive Fibonacci
- [fizzbuzz.vr](examples/fizzbuzz.vr) — FizzBuzz
- [cp_demo.vr](examples/cp_demo.vr) — competitive programming showcase
- [features.vr](examples/features.vr) — structs, floats, bitwise, range loops
- [language_demo.vr](examples/language_demo.vr) — imports ([math_lib.vr](examples/math_lib.vr)), `const`, `impl` chaining, `enum`/`match`, arrays, `for-in`
- [tests.vr](examples/tests.vr) — built-in `vrote test` blocks
- [api_server.vr](examples/api_server.vr) — JSON REST KV API
- [sqlite_api.vr](examples/sqlite_api.vr) — multi-threaded SQLite3 REST API with CORS & JSONL logs
- [fullstack_app/](examples/fullstack_app/app.vr) — **TaskFlow**: complete full-stack SSR + Auth + SQLite3 + JSON API app written 100% in vrote

## Brand Assets

| Asset | Purpose |
| :--- | :--- |
| [vrote-logo.svg](assets/vrote-logo.svg) | Primary horizontal logo banner (cyber-fox mascot + `vrote` wordmark with fox ears + `.vr` badge) |
| [vrote-mascot.svg](assets/vrote-mascot.svg) | Standalone 512×512 cyber-fox mascot peeking over `.vr` |
| [vrote-symbol.svg](assets/vrote-symbol.svg) | Square `.VR` monogram app icon / language symbol |
| [vrote-mono.svg](assets/vrote-mono.svg) | Single-color `currentColor` glyph for light/dark themes, docs, and stickers |
