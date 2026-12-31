# vrote Language Guide

Complete language reference for **vrote 0.9.0**.

---

## 1. Lexical Structure

### Comments
- Line comments: `// until end of line`
- Block comments: `/* ... */` (unterminated block comments are a lex error)

### Identifiers & Keywords
Identifiers start with `_` or a Unicode letter, followed by letters, digits, or `_`.

**Language keywords:**
```
fn  struct  impl  enum  const  type  import  let  if  else  match
while  loop  for  in  test  defer  mut  as  break  continue  return
true  false
```

**Built-in type keywords:**
```
int  float  bool  string  void
vec  strvec  matrix  bitset  deque  minheap  maxheap  dsu  bit
segtree  lseg  hashmap  graph  strmap  cache  counter  ratelimit
json  http_server  http_req  router  tcp_socket  ws_conn  db  rows
```

### Numeric Literals
- **Decimal integers:** `0`, `42`, `1_000_000_007` (`_` separators allowed)
- **Hexadecimal:** `0xFF`, `0Xdead_beef`
- **Binary:** `0b1010_0101`, `0B1111`
- **Octal:** `0o755`, `0O644`
- **Floats:** `3.14`, `0.5`, `1_000.25`, scientific notation `1e9`, `2.5e-4`, `1E+3`
  - A `.` is only consumed as a decimal point when followed by a digit, so `0..10` and `0..=10` parse cleanly as range expressions.

### String & Template Literals
- **Double-quoted strings:** `"hello\nworld"`
  - Supported escapes: `\n`, `\t`, `\r`, `\\`, `\"`, `\0`
  - Raw unescaped newlines inside `"..."` are a lex error.
- **Backtick template strings:** `` `hello {name}! sum={a + b}, ok={flag}` ``
  - Embed arbitrary expressions inside `{...}`.
  - Automatically converts `int`, `float`, `bool`, and unit `enum` values to strings.
  - Escape literal delimiters with `` \` ``, `\\`, `\{`, `\}`.

---

## 2. Type System

vrote is statically typed with local type inference (`let x = 10;` infers `int`).

### Primitive Types
| Type | LLVM IR Representation | Notes |
| :--- | :--- | :--- |
| `int` | `i64` | Signed 64-bit integer |
| `float` | `double` | IEEE-754 64-bit float |
| `bool` | `i1` | Boolean (`true` / `false`) |
| `string` | `ptr` | NUL-terminated UTF-8 C string pointer |
| `void` | `void` | Absence of return value |

### Composite & Function Types
- **Structs:** `struct Point { x: float, y: float }` — value semantics, nested structs allowed.
- **Unit Enums:** `enum Dir { North, East, South, West }` — represented as `i64` discriminant.
- **Tagged Payload Enums:** `enum Result { Ok(int), Err(string) }` — represented as `{ i64, i64 }` (tag + packed payload) when *any* variant carries a payload.
- **First-Class Function Types:** `fn(T1, T2) -> R` (canonical internal form `fn(T1,T2)->R`).
- **Type Aliases:** `type UserId = int;`, `type Handler = fn(http_req) -> void;` (supports chained aliases with compile-time cycle detection).

### Opaque Runtime Handle Types (all `ptr`)
| Category | Types |
| :--- | :--- |
| Competitive Programming | `vec`, `strvec`, `matrix`, `bitset`, `deque`, `minheap`, `maxheap`, `dsu`, `bit`, `segtree`, `lseg`, `hashmap`, `graph` |
| Backend & Concurrency | `strmap`, `cache`, `counter`, `ratelimit`, `json` |
| Networking & Web | `http_server`, `http_req`, `router`, `tcp_socket`, `ws_conn` |
| Database | `db`, `rows` |

> Handle types are heap-allocated in the C runtime. Free them explicitly with `*_free(...)` / `*_close(...)` (ideally paired with `defer`), especially inside loops or long-running servers.

---

## 3. Top-Level Declarations

### Imports
```vrote
import "math_lib.vrote";
import "./sub/helpers.vrote";
```
- Paths are resolved relative to the importing file (or absolute if absolute).
- Diamond imports are deduplicated automatically.
- Cyclic imports are rejected at compile time with an error.
- Imports require compiling from a file (not supported in `compileSource` / REPL).

### Constants
```vrote
const MOD = 1_000_000_007;
const PI: float = 3.1415926535;
```
Compile-time constants are checked, folded, and can be shadowed by local variables.

### Type Aliases
```vrote
type Num = int;
type UserId = Num;
type UnaryOp = fn(Num) -> Num;
```
Cyclic aliases (e.g., `type A = B; type B = A;`) are rejected by the type checker.

### Structs & `impl` Blocks
```vrote
struct Vec2 {
    x: int,
    y: int,
}

impl Vec2 {
    // Static associated function — call as Vec2::origin()
    fn origin() -> Vec2 {
        return Vec2 { x: 0, y: 0 };
    }

    // Immutable value receiver — call as v.sum()
    fn sum(self) -> int {
        return self.x + self.y;
    }

    // Mutable pointer receiver — mutates caller in place (including nested fields!)
    fn move_by(mut self, dx: int, dy: int) -> void {
        self.x += dx;
        self.y += dy;
    }
}
```
Usage:
```vrote
let p = Vec2::origin();
p.move_by(3, 4);
print(p.sum()); // 7
```
Note: `impl` methods support chaining on value receivers (e.g. `a.add(b).scale(2.0).dot(b)`).

### Enums (Unit & Tagged Payload Unions)
Unit enum:
```vrote
enum Direction {
    North,
    East,
    South,
    West,
}
let d = Direction.East;
```
Tagged payload enum:
```vrote
enum Result {
    Ok(int),
    Err(string),
}

enum OptionF {
    Some(float),
    None,
}

fn divide(a: int, b: int) -> Result {
    if b == 0 {
        return Result::Err("division by zero");
    }
    return Result::Ok(a / b);
}

match divide(42, 6) {
    Result::Ok(val) => print(`ok={val}`);
    Result::Err(msg) => print(`err={msg}`);
}
```
Both `Enum.Variant` and `Enum::Variant` work for unit variants; payload constructors use `Enum::Variant(expr)`.

### Functions & Anonymous Lambdas
Top-level function:
```vrote
fn add(a: int, b: int) -> int {
    return a + b;
}
```
First-class function values and anonymous lambdas (no environment capturing — compiled as standalone LLVM functions passed as function pointers):
```vrote
let dbl: fn(int) -> int = fn(x: int) -> int { return x * 2; };
print(dbl(7)); // 14

let v = [1, 2, 3, 4, 5, 6];
defer vec_free(v);
let evens = vec_filter(v, fn(x: int) -> bool { return x % 2 == 0; });
defer vec_free(evens);
let total = vec_reduce(evens, 0, add); // 12
```
Built-in functions can also be passed directly by name where a matching `fn(...) -> ...` is expected (e.g., `strvec_map(sv, str_to_upper)`).

---

## 4. Operators & Precedence

From **lowest** to **highest** precedence (matching `parser/parser.go`):

| Level | Operators | Description |
| :---: | :--- | :--- |
| 1 | `cond ? a : b` | Ternary conditional |
| 2 | `\|\|` | Logical OR (short-circuiting) |
| 3 | `&&` | Logical AND (short-circuiting) |
| 4 | `\|` | Bitwise OR |
| 5 | `^` | Bitwise XOR |
| 6 | `&` | Bitwise AND |
| 7 | `==` `!=` | Equality (int, float, bool, string, enum) |
| 8 | `<` `<=` `>` `>=` | Relational comparison (int, float, string) |
| 9 | `<<` `>>` | Bitwise shift left / right |
| 10 | `+` `-` | Addition / subtraction (string `+` concatenates) |
| 11 | `*` `/` `%` | Multiplication / division / modulo |
| 12 | `expr as Type` | Explicit type cast |
| 13 | `-x` `!x` `~x` | Unary negate, logical NOT, bitwise NOT |
| 14 | `f()`, `a.b`, `a.m()`, `a[i]`, `T::f()` | Postfix calls, field access, indexing, static calls |

### Assignment & Compound Operators
- Simple assignment: `=`
- Arithmetic compound: `+=`, `-=`, `*=`, `/=`, `%=` (string `+=` appends)
- Bitwise compound: `&=`, `|=`, `^=`, `<<=`, `>>=`
- Increment/decrement statements: `i++;`, `i--;`

Valid assignment targets: variables, struct field chains (`b.pos.x`), and indexed `vec`/`strvec` elements (`nums[1] += 5;`).

### Type Casts (`as`)
```vrote
let r = (7 as float) / 2.0;  // 3.5
let n = 9.99 as int;         // 9
let i = true as int;         // 1
let f = 0 as bool;           // false
let t = 42 as bool;          // true
```

---

## 5. Statements & Control Flow

### Variable Declarations
```vrote
let x = 10;          // inferred int
let y: float = 2.5;  // explicit type
```

### Arrays & Indexing
```vrote
let nums = [10, 20, 30, 40]; // creates a vec handle
nums[1] += 5;                // vec_set/get sugar
let ch = "vrote"[0];         // byte code (int) via str_char_at
vec_free(nums);
```
`strvec` also supports `sv[i]` indexing and `for s in sv`.

### `if` / `else if` / `else`
```vrote
if x > 0 {
    print("pos");
} else if x < 0 {
    print("neg");
} else {
    print("zero");
}
```

### `match`
Supports `int`, `bool`, `string`, unit `enum`, tagged payload `enum`, and wildcard `_`:
```vrote
match d {
    Direction.North => return "north";
    Direction.East => return "east";
    _ => return "other";
}
```
Arms can be a single statement or a `{ ... }` block.

### Loops
```vrote
// Infinite loop
loop {
    if done { break; }
}

// While loop
while cond {
    if skip { continue; }
}

// Range loops (exclusive and inclusive)
for i in 0..10 { /* 0..9 */ }
for i in 0..=10 { /* 0..10 */ }

// Collection iteration (vec and strvec)
for x in nums {
    total += x;
}
```

### `defer` (LIFO Cleanup)
`defer` schedules a statement to execute in **Last-In, First-Out** order on every `return` and at the end of `void` functions:
```vrote
let rs = db_query_1(d, "SELECT id FROM tasks WHERE owner = ?;", user);
defer rows_free(rs);
```
Block-scoped safety: each `defer` is guarded by an entry-hoisted `i1` activation flag, so a `defer` inside a conditional branch only executes if control actually reached that branch.

---

## 6. Compiler Intrinsics

These **7** built-ins are handled directly by the type checker and LLVM code generator (the other **473** live in `checker/builtins.go`):

| Intrinsic | Signature | Description |
| :--- | :--- | :--- |
| `print` | `print(x) -> void` | Prints `int`, `float`, `bool`, `string`, or unit `enum` followed by `\n` to stdout. |
| `eprint` | `eprint(x) -> void` | Same types as `print`, written to stderr. |
| `to_float` | `to_float(int \| float) -> float` | Converts `int` to `float` (no-op on `float`). |
| `to_int` | `to_int(float \| int) -> int` | Truncates `float` to `int` (no-op on `int`). |
| `http_serve` | `http_serve(srv: http_server, workers: int, handler: fn(http_req) -> void) -> void` | Runs a multi-threaded `pthread` worker pool serving forever. |
| `http_serve_n` | `http_serve_n(srv: http_server, workers: int, max_reqs: int, handler: fn(http_req) -> void) -> void` | Serves `max_reqs` requests across `workers` threads, then returns. |
| `router_add` | `router_add(r: router, method: string, pattern: string, handler: fn(http_req) -> void) -> void` | Registers a route (supporting `:param` path segments) on a `router`. |
