package runtime

import _ "embed"

// CoreSource contains the embedded C runtime library for vrote's competitive
// programming data structures, algorithms, and fast buffered I/O.
//
//go:embed c/vrote_rt.c
var CoreSource string

// CoreExtSource contains higher-order functional combinators (vec_map, vec_filter,
// vec_reduce, vec_sort_by, strvec_map/filter), eprint, and panic.
//
//go:embed c/vrote_core_ext.c
var CoreExtSource string

// BackendSource contains the embedded C runtime library for backend development:
// strings, strmap, file I/O, env/time/args, JSON, HTTP/1.1 server & router.
//
//go:embed c/vrote_backend.c
var BackendSource string

// ProSource contains production backend extensions: structured JSON logging,
// outgoing HTTP/1.1 client, and optional SQLite3 bindings (-DVROTE_ENABLE_SQLITE).
//
//go:embed c/vrote_pro.c
var ProSource string

// SecSource contains pure-C cryptography (SHA-256, HMAC-SHA256, Base64/URL,
// CSPRNG, constant-time compare, HS256 JWT), assert, and thread-safe TTL cache.
//
//go:embed c/vrote_sec.c
var SecSource string

// FullSource contains regex, atomic counter, fs/dir/path, exec, rand, math,
// UUID v4, password hashing, HTML/URL escaping, HTTP cookies & static files.
//
//go:embed c/vrote_full.c
var FullSource string

// NetSource contains strvec, 2D matrix exponentiation, 64-bit word-packed bitset,
// raw POSIX TCP sockets, hex encode/decode, and CSV helpers.
//
//go:embed c/vrote_net.c
var NetSource string

// FullstackSource contains HTML SSR template engine, .env loader, thread-safe
// rate limiter, HTTP access logger, and RFC 6455 WebSocket server.
//
//go:embed c/vrote_fullstack.c
var FullstackSource string

// StdlibSource contains the extended standard library: char/ASCII, strings,
// math/stats, vector stats/slicing, date/time, ANSI colors, checksums & OS info.
//
//go:embed c/vrote_stdlib.c
var StdlibSource string
