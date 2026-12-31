# Getting Started with vrote

**vrote** (`0.9.0`) is a statically typed, compiled programming language written in Go that compiles source files to **LLVM IR** and native executables via `clang`, backed by 9 embedded pure-C runtime modules cached by SHA-256.

---

## Prerequisites

- **Go** `1.22+` (to build the `vrote` compiler binary; `go.mod` specifies `go 1.22`)
- **Clang** (LLVM toolchain with opaque-pointer textual IR support, e.g., Apple Clang / Clang 15+)
- **POSIX threads & math libs** (`-lpthread`, `-lm` — standard on macOS and Linux)
- **SQLite3 development headers & library** (`sqlite3.h`, `-lsqlite3`) — *only required* when compiling programs that call `db_*` / `rows_*` functions

---

## Build the Compiler

```bash
git clone https://github.com/vasanth9/vrote.git
cd vrote
go build -o vrote .
./vrote version
# vrote 0.9.0 (LLVM IR native full-stack compiler)
```

Verify the test suite (72 tests across 12 test files):

```bash
go test -v -timeout 90s ./...
```

---

## Global Install (`vrote` & `vr` Everywhere)

Install symlinks into `~/.local/bin` (on `PATH` in every directory):

```bash
./scripts/install.sh
# or: make install
```

This creates both `vrote` and the short `vr` alias as symlinks to the repo's compiled `vrote` binary, so you can compile `.vr` files from any folder:

```bash
cd /tmp
vr run hello.vr
vrote build app.vr -o app -O3
```

Because they are symlinks directly to `<repo>/vrote`, rebuilding in the repo immediately updates the global `vrote` and `vr` commands everywhere:

```bash
./scripts/install.sh --pull   # pull + rebuild
# or: make update             # pull + test + rebuild
```

To remove the global symlinks later: `make uninstall`.

---

## Your First Program

Create `hello.vr`:

```vrote
fn main() -> int {
    let name = "vrote";
    print(`Hello from {name}!`);
    return 0;
}
```

Run it immediately:

```bash
./vrote run hello.vr
```

Or compile to a standalone native binary:

```bash
./vrote build hello.vr -o hello -O3
./hello
```

Every executable program must define `fn main() -> int` (except files run purely with `vrote test`, where the compiler synthesizes a test runner `main`).

---

## CLI Reference

| Command | Description |
| :--- | :--- |
| `vrote version` (also `--version`, `-v`) | Print compiler version (`vrote 0.9.0 (LLVM IR native full-stack compiler)`). |
| `vrote check <file.vr>` | Parse, resolve imports, type-check, and run AST folding without invoking `clang`. Prints `ok: <file.vr>` on stderr. |
| `vrote emit <file.vr>` | Print the generated textual LLVM IR to stdout. |
| `vrote test <file.vr>` | Compile and execute all `test "..." { ... }` blocks (including imported ones). |
| `vrote build <file.vr> [-o <out>] [-O0\|-O1\|-O2\|-O3\|-Os]` | Compile to a native executable. Default output name strips the extension from `<file.vr>`; default optimization is `-O2`. |
| `vrote run <file.vr> [args...]` | Compile with `-O2` into a temp directory, execute with forwarded CLI arguments (`args_len()` / `args_get(i)`), and propagate its exit code. |
| `vrote bench <file.vr> [-n <runs>]` | Compile with `-O3`, run the binary `n` times (default `5`), and report compile, min, avg, and max times in milliseconds. |
| `vrote doc <file.vr>` | Generate Markdown API documentation for constants, enums, structs, `impl` methods, and functions. |
| `vrote repl` | Start the interactive native-compiling REPL. |

### Zero-Overhead Linking & Caching

- Programs that **do not** reference any runtime built-in (`@vrote_rt_*` symbols in the generated IR) are compiled and linked with **zero runtime object files**.
- When runtime built-ins are used, each embedded C module in `runtime/c/` is compiled once with `clang -O2 -c` and cached by a 16-hex-char SHA-256 prefix of `(source + flags)` in `$TMPDIR/vrote-rt-cache/` (e.g., `/tmp/vrote-rt-cache/`).
- `-DVROTE_ENABLE_SQLITE` and `-lsqlite3` are enabled **only** when `@vrote_rt_db_` symbols appear in the generated IR.
- `argc`/`argv` capture (`@vrote_rt_set_args`) is emitted in `@main` **only** when `args_len` or `args_get` is used.

---

## Interactive REPL

Launch with `./vrote repl`. Each expression or statement is compiled to native code with `-O1` and executed.

| REPL Command | Action |
| :--- | :--- |
| `:help` | Show available commands and usage hint. |
| `:ir` | Print the generated LLVM IR for the current REPL session. |
| `:reset` | Clear all accumulated declarations and statements. |
| `:quit` (also `:q`, `:exit`) | Exit the REPL. |

- Lines starting with `fn `, `struct `, `impl `, `enum `, or `const ` are stored as top-level declarations (and rolled back if they fail to compile).
- Expressions without a trailing `;` or `}` are automatically wrapped in `print(...);` when valid.
- Statements like `let ...` or assignments persist in subsequent REPL evaluations.

---

## Built-in Test Runner

Write unit tests directly in `.vr` files using `test "description" { ... }` blocks and `assert(cond, "message")`:

```vrote
test "math sanity" {
    assert(gcd(12, 18) == 6, "gcd failed");
    assert(fib_mod(50, 1_000_000_007) == 586268941, "fib_mod failed");
}
```

Run them with:

```bash
./vrote test examples/tests.vr
```

During `vrote test`:
- Any existing `main` function in the file (or imported files) is renamed to `__vrote_user_main`.
- Each `test` block is compiled as a `void` function and executed sequentially, printing `PASS <name>` after each passing test.
- A failing `assert` prints an error and terminates with a non-zero exit code.

---

## Running the Examples

| Example | Command | Highlights |
| :--- | :--- | :--- |
| `examples/hello.vr` | `./vrote run examples/hello.vr` | Minimal program |
| `examples/fib.vr` | `./vrote bench examples/fib.vr -n 5` | Recursive Fibonacci benchmark |
| `examples/fizzbuzz.vr` | `./vrote run examples/fizzbuzz.vr` | Control flow & modulo |
| `examples/cp_demo.vr` | `./vrote run examples/cp_demo.vr` | `vec`, introsort, `segtree`, `dsu`, Dijkstra, `mod_pow`, `is_prime`, KMP |
| `examples/features.vr` | `./vrote run examples/features.vr` | Structs, floats, bitwise ops, range loops |
| `examples/language_demo.vr` | `./vrote run examples/language_demo.vr` | Imports (`math_lib.vr`), `const`, `impl` chaining, `enum`/`match`, arrays, `for-in` |
| `examples/tests.vr` | `./vrote test examples/tests.vr` | Built-in test runner, templates, ternary, `loop`, `lseg`, regex |
| `examples/api_server.vr` | `./vrote run examples/api_server.vr` | Single-threaded JSON REST KV API server |
| `examples/sqlite_api.vr` | `./vrote run examples/sqlite_api.vr` | Multi-threaded SQLite3 (WAL) REST API with CORS & JSONL logs |
| `examples/fullstack_app/` | `cd examples/fullstack_app && ../../vrote run app.vr` | **TaskFlow**: SSR templates, auth, cookies, SQLite3, rate limiting, REST API |
