# Compiler Architecture & Runtime Internals

**vrote** is a compact, self-contained native compiler (~17.4k LOC total across Go compiler packages and 9 embedded pure-C runtime modules) targeting textual **LLVM IR** with opaque pointers (`ptr`).

---

## 1. Compilation Pipeline

```
source.vrote [+ imports]
   │
   ▼
lexer/lexer.go          Token stream (line/col tracked)
   │
   ▼
parser/parser.go        Recursive-descent AST parser
   │
   ▼
main.go (loadModule)    Relative import resolution, diamond dedup, cycle detection
   │
   ▼
checker/checker.go      Static type checker, alias resolution, method/lambda/enum checking
   │  (+ builtins.go)   473 runtime built-ins + 7 compiler intrinsics = 480 total
   ▼
opt/fold.go             AST constant folding, algebraic identities, dead-code elimination
   │
   ▼
codegen/llvm.go         Textual LLVM IR (opaque ptr, entry-hoisted allocas & defer flags)
   │
   ▼
clang -O0..-O3/-Os      Native binary (+ SHA-256 cached runtime .o files if used)
```

---

## 2. Package Map

| File / Package | Responsibility |
| :--- | :--- |
| [main.go](../main.go) | CLI dispatch (`emit`, `check`, `test`, `build`, `run`, `version`), module loader, test harness synthesizer, SHA-256 runtime `.o` cache, `clang` invocation |
| [devtools.go](../devtools.go) | `vrote doc` Markdown generator, `vrote bench` (`-O3` timer), and `vrote repl` |
| [token/token.go](../token/token.go) | Token definitions, keyword lookup table, source `Position` |
| [lexer/lexer.go](../lexer/lexer.go) | Hand-written lexer (comments, `0x`/`0b`/`0o` & `_` ints, scientific floats, escapes, backtick templates) |
| [ast/ast.go](../ast/ast.go) | AST nodes, `Type` helpers (`IsHandle`, `IsFunc`, `MakeFuncType`, `ParseFuncType`) |
| [parser/parser.go](../parser/parser.go) | Recursive-descent parser with 14 precedence levels, struct/enum/impl/alias/lambda parsing |
| [checker/checker.go](../checker/checker.go) | Type checking, inference, type-alias cycle detection, `impl` method & `mut self` validation, `test` & intrinsic checking |
| [checker/builtins.go](../checker/builtins.go) | Static signatures and C symbol mappings for all 473 runtime built-ins |
| [opt/fold.go](../opt/fold.go) | AST constant folding, algebraic simplification, and dead-code elimination |
| [codegen/llvm.go](../codegen/llvm.go) | Textual LLVM IR emitter (`ptr` opaque pointers) |
| [runtime/embed.go](../runtime/embed.go) | `//go:embed` bindings for the 9 C runtime files in `runtime/c/` |

---

## 3. Optimizer Pass ([opt/fold.go](../opt/fold.go))

Before LLVM IR emission (and before `clang`'s own optimizer), `opt.Fold` runs over every function, `impl` method, and anonymous lambda:

- **Constant folding:**
  - Integer unary (`-`, `~`) and binary (`+ - * / % & | ^ << >> == != < <= > >=`), guarding against division/modulo by zero
  - Float unary (`-`)
  - Boolean unary (`!`) and binary (`&&`, `||`, `==`, `!=`)
  - String literal concatenation (`"hel" + "lo"` → `"hello"`)
  - Ternary with constant bool condition (`true ? a : b` → `a`)
- **Algebraic identities:**
  - Double negation/inversion (`!!x`, `--x`, `~~x` → `x`)
  - Integer identities (`x + 0`, `x - 0`, `0 + x`, `x * 1`, `1 * x`, `x * 0`, `0 * x`)
  - Boolean short-circuit identities (`false && x`, `true && x`, `true || x`, `false || x`)
- **Dead-code elimination:**
  - Drops unreachable statements in any block after `return`, `break`, or `continue`.

---

## 4. LLVM IR Representation ([codegen/llvm.go](../codegen/llvm.go))

- **Entry wrapper:** User `fn main() -> int` returns `i64`; the compiler emits `define i32 @main()` (or `i32 @main(i32 %argc, ptr %argv)` calling `@vrote_rt_set_args` only when `args_len`/`args_get` are used) and truncates the return code to `i32`.
- **Name hygiene:** Parameters use `%p.N` and local allocas use `%v.<name>.<count>` to prevent SSA register collisions.
- **Calling conventions & ABI:**
  - Runtime bool-returning C functions return `int64_t` (`0` or `1`); codegen emits `icmp ne i64 %raw, 0` to yield `i1`.
  - Structs are passed/returned by value; `mut self` receivers pass a `ptr` directly to the caller's struct/field storage (`isMutPtr: true`) for zero-copy in-place mutation.
  - Unit-only enums lower to `i64`. Enums with any payload variant lower to `{ i64, i64 }` (tag + packed payload).
  - First-class functions and anonymous lambdas lower to plain LLVM function pointers (`ptr`) — no closure environment allocation.
- **Block-safe LIFO `defer`:** Every `defer` allocates an `i1` activation flag hoisted to the function entry block (initialized to `false`, set to `true` only when control reaches the `defer` statement) along with a snapshot of the lexical scope. On every `return` (and `void` function fallthrough), deferred statements run in reverse order only if their flag is `true`.

---

## 5. Embedded C Runtime Modules (`runtime/c/`)

All 9 modules are embedded into the `vrote` binary via `//go:embed` in [runtime/embed.go](../runtime/embed.go) and compile cleanly with `clang -O2 -Wall -Wextra -DVROTE_ENABLE_SQLITE -fsyntax-only`.

| Module | Lines | Contents |
| :--- | ---: | :--- |
| [vrote_rt.c](../runtime/c/vrote_rt.c) | 1,777 | Fast buffered I/O, `vec` (introsort/search), `deque`, `minheap`/`maxheap`, `dsu`, `bit`, `segtree`, `lseg`, `hashmap` (SplitMix64, backward-shift delete), CSR `graph` (BFS, Dijkstra, topo sort, Kosaraju SCC, Bellman-Ford, Kruskal MST), number theory/combinatorics, KMP/Z/Manacher/rolling hash |
| [vrote_core_ext.c](../runtime/c/vrote_core_ext.c) | 162 | `panic` and higher-order combinators (`vec_map`/`filter`/`reduce`/`for_each`/`any`/`all`/`sort_by`, `strvec_map`/`filter`) |
| [vrote_backend.c](../runtime/c/vrote_backend.c) | 1,596 | Strings, `strmap`, file I/O, env/time/sleep/args, JSON builder & parser, HTTP/1.1 server, `pthread` worker pool, `:param` `router`, CORS/headers |
| [vrote_pro.c](../runtime/c/vrote_pro.c) | 507 | Outgoing HTTP/1.1 client (chunked support, thread-local status), structured JSONL logging, optional SQLite3 WAL + parameterized bindings (`-DVROTE_ENABLE_SQLITE`) |
| [vrote_sec.c](../runtime/c/vrote_sec.c) | 587 | `assert`, pure-C SHA-256, HMAC-SHA256, Base64/URL, HS256 JWT, CSPRNG `random_hex`, constant-time `secure_eq`, mutex-protected TTL `cache` |
| [vrote_full.c](../runtime/c/vrote_full.c) | 509 | Regex, lock-free atomic `counter`, fs/dir/path, `exec_cmd`, `rand_int`, `uptime_ms`, `math_*`, `uuid_v4`, `hash_password` (iterated HMAC-SHA256), HTML/URL escaping, HTTP cookies & static files |
| [vrote_net.c](../runtime/c/vrote_net.c) | 548 | `strvec`, 2D `matrix` (`mat_mul_mod`/`mat_pow_mod`), 64-bit word-packed `bitset`, raw POSIX `tcp_socket`, hex encode/decode, CSV helpers |
| [vrote_fullstack.c](../runtime/c/vrote_fullstack.c) | 584 | XSS-safe HTML SSR templates, `http_form`, `http_client_ip`, `http_log_request`, `dotenv_load`, `strmap_keys`, `json_keys`, thread-safe `ratelimit`, RFC 6455 WebSockets |
| [vrote_stdlib.c](../runtime/c/vrote_stdlib.c) | 656 | Char/ASCII, extended strings, extended math/trig/hyperbolic/lerp/clamp, vector stats/slicing, UTC date/time, ANSI terminal colors, checksums (`crc32`/`adler32`/`fnv1a`/`djb2`/`rot13`/`xor_cipher_hex`), OS/system info |

---

## 6. Test Suite Overview

72 Go test functions across 12 test files verify every layer end-to-end (lexing, parsing, type checking, IR emission, `clang` compilation, native execution, HTTP/WebSocket sockets, SQLite3, and CLI tools):

- [vrote_test.go](../vrote_test.go) — core compiler, loops, recursion, examples
- [stdlib_test.go](../stdlib_test.go) — competitive programming DS&A
- [features_test.go](../features_test.go) — structs, floats, type inference, bitwise, strings
- [advanced_test.go](../advanced_test.go) — imports, `const`, `enum`, `match`, `impl`, arrays, `for-in`
- [backend_test.go](../backend_test.go) — JSON, `strmap`, file I/O, HTTP/1.1 server
- [pro_test.go](../pro_test.go) — worker pool, SQLite3, HTTP client, JSONL logs
- [sec_router_test.go](../sec_router_test.go) — router, crypto, JWT, TTL cache, `assert`
- [full_extend_test.go](../full_extend_test.go) — templates, ternary, `loop`, `vrote test`, `lseg`, SCC, MST, regex, fs/math
- [v06_test.go](../v06_test.go) — `defer`, static `impl`, REPL/doc/bench, `strvec`, `matrix`, `bitset`, TCP, hex/CSV
- [fullstack_test.go](../fullstack_test.go) — SSR templates, forms, `.env`, `ratelimit`, WebSockets, TaskFlow
- [core_v08_test.go](../core_v08_test.go) — bases/casts, lambdas & combinators, `mut self`, tagged enums, constant folding, `eprint`/`panic`
- [stdlib_v09_test.go](../stdlib_v09_test.go) — type aliases, bitwise compound ops, dead-code elimination, extended stdlib
