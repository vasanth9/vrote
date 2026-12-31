# vrote Standard Library & Built-in Reference

Complete reference for all **480** built-in functions in **vrote 0.9.0** (**7** compiler intrinsics + **473** runtime built-ins declared in [checker/builtins.go](../checker/builtins.go)).

## Table of Contents

- [Compiler Intrinsics (7)](#compiler-intrinsics-7)
- [Fast buffered I/O (3)](#fast-buffered-io-3)
- [Dynamic array (vec) + sorting & searching algorithms (23)](#dynamic-array-vec-sorting-searching-algorithms-23)
- [Ring-buffer deque (12)](#ring-buffer-deque-12)
- [Binary heaps (minheap / maxheap) (18)](#binary-heaps-minheap-maxheap-18)
- [Disjoint Set Union (dsu) (7)](#disjoint-set-union-dsu-7)
- [Fenwick Tree / Binary Indexed Tree (bit) (7)](#fenwick-tree-binary-indexed-tree-bit-7)
- [Iterative bottom-up Segment Tree (2*n memory) (11)](#iterative-bottom-up-segment-tree-2n-memory-11)
- [Open-addressing Hash Map (i64 -> i64, SplitMix64, backward-shift delete) (10)](#open-addressing-hash-map-i64---i64-splitmix64-backward-shift-delete-10)
- [Forward-star Graph & algorithms (7)](#forward-star-graph-algorithms-7)
- [Math, bit manipulation & number theory (12)](#math-bit-manipulation-number-theory-12)
- [String algorithms (5)](#string-algorithms-5)
- [Backend string utilities & conversions (14)](#backend-string-utilities-conversions-14)
- [String hash map (string -> string) (8)](#string-hash-map-string---string-8)
- [File I/O, environment, time, sleep, process & CLI arguments (11)](#file-io-environment-time-sleep-process-cli-arguments-11)
- [JSON builder & parser (30)](#json-builder-parser-30)
- [HTTP/1.1 Server (19)](#http11-server-19)
- [Declarative HTTP Router (3)](#declarative-http-router-3)
- [Assertions, Crypto, Encoding & JWT (HS256) (12)](#assertions-crypto-encoding-jwt-hs256-12)
- [Thread-safe TTL Cache (string -> string) (7)](#thread-safe-ttl-cache-string---string-7)
- [Advanced CP: Lazy Segment Tree, SCC, Bellman-Ford, MST, Combinatorics, Strings (17)](#advanced-cp-lazy-segment-tree-scc-bellman-ford-mst-combinatorics-strings-17)
- [Regex, Lock-Free Atomic Counter, Filesystem/Path, System, Math, Escaping & Cookies (37)](#regex-lock-free-atomic-counter-filesystempath-system-math-escaping-cookies-37)
- [Dynamic String Vector (strvec) (11)](#dynamic-string-vector-strvec-11)
- [2D Matrix + Fast Modular Matrix Exponentiation (9)](#2d-matrix-fast-modular-matrix-exponentiation-9)
- [64-bit Word-Packed Bitset (64x compact DP/graph bitset) (11)](#64-bit-word-packed-bitset-64x-compact-dpgraph-bitset-11)
- [Raw POSIX TCP Sockets (7)](#raw-posix-tcp-sockets-7)
- [Hex & CSV utilities (4)](#hex-csv-utilities-4)
- [Full-Stack Web App Runtime: SSR Templates, Forms, .env, Rate Limiter, WebSockets, Keys (17)](#full-stack-web-app-runtime-ssr-templates-forms-env-rate-limiter-websockets-keys-17)
- [Higher-order functional combinators (first-class fn pointers) & panic (10)](#higher-order-functional-combinators-first-class-fn-pointers-panic-10)
- [1. Char / ASCII (14)](#1-char-ascii-14)
- [2. Extended Strings (20)](#2-extended-strings-20)
- [3. Extended Math (24)](#3-extended-math-24)
- [4. Vector Stats & Helpers (16)](#4-vector-stats-helpers-16)
- [5. Date / Time (12)](#5-date-time-12)
- [6. ANSI Colors (8)](#6-ansi-colors-8)
- [7. Checksums, Classic Hashes & Simple Ciphers (6)](#7-checksums-classic-hashes-simple-ciphers-6)
- [8. OS / System Info (6)](#8-os-system-info-6)
- [Outgoing HTTP/1.1 client (thread-local status) (3)](#outgoing-http11-client-thread-local-status-3)
- [Structured JSON logging (thread-safe stderr JSONL) (3)](#structured-json-logging-thread-safe-stderr-jsonl-3)
- [SQLite3 embedded database (linked with -lsqlite3 only when used) (19)](#sqlite3-embedded-database-linked-with--lsqlite3-only-when-used-19)

---

## Compiler Intrinsics (7)

Handled directly by [checker/checker.go](../checker/checker.go) and [codegen/llvm.go](../codegen/llvm.go):

| Function | Signature | Description |
| :--- | :--- | :--- |
| `print` | `print(int \| float \| bool \| string \| enum) -> void` | Write value + newline to stdout. |
| `eprint` | `eprint(int \| float \| bool \| string \| enum) -> void` | Write value + newline to stderr. |
| `to_float` | `to_float(int \| float) -> float` | Convert integer to 64-bit float. |
| `to_int` | `to_int(float \| int) -> int` | Truncate float to 64-bit integer. |
| `http_serve` | `http_serve(http_server, int, fn(http_req) -> void) -> void` | Run multi-threaded HTTP worker pool indefinitely. |
| `http_serve_n` | `http_serve_n(http_server, int, int, fn(http_req) -> void) -> void` | Serve a fixed number of HTTP requests across workers. |
| `router_add` | `router_add(router, string, string, fn(http_req) -> void) -> void` | Register a route (supports `:param` segments). |

## Fast buffered I/O (3)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `has_next` | `has_next() -> bool` | `vrote_rt_has_next` |
| `read_int` | `read_int() -> int` | `vrote_rt_read_int` |
| `read_word` | `read_word() -> string` | `vrote_rt_read_word` |

## Dynamic array (vec) + sorting & searching algorithms (23)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `vec_new` | `vec_new() -> vec` | `vrote_rt_vec_new` |
| `vec_with_cap` | `vec_with_cap(int) -> vec` | `vrote_rt_vec_with_cap` |
| `vec_with_size` | `vec_with_size(int, int) -> vec` | `vrote_rt_vec_with_size` |
| `vec_free` | `vec_free(vec) -> void` | `vrote_rt_vec_free` |
| `vec_len` | `vec_len(vec) -> int` | `vrote_rt_vec_len` |
| `vec_cap` | `vec_cap(vec) -> int` | `vrote_rt_vec_cap` |
| `vec_reserve` | `vec_reserve(vec, int) -> void` | `vrote_rt_vec_reserve` |
| `vec_clear` | `vec_clear(vec) -> void` | `vrote_rt_vec_clear` |
| `vec_push` | `vec_push(vec, int) -> void` | `vrote_rt_vec_push` |
| `vec_pop` | `vec_pop(vec) -> int` | `vrote_rt_vec_pop` |
| `vec_get` | `vec_get(vec, int) -> int` | `vrote_rt_vec_get` |
| `vec_set` | `vec_set(vec, int, int) -> void` | `vrote_rt_vec_set` |
| `vec_back` | `vec_back(vec) -> int` | `vrote_rt_vec_back` |
| `vec_swap` | `vec_swap(vec, int, int) -> void` | `vrote_rt_vec_swap` |
| `vec_sort` | `vec_sort(vec) -> void` | `vrote_rt_vec_sort` |
| `vec_sort_desc` | `vec_sort_desc(vec) -> void` | `vrote_rt_vec_sort_desc` |
| `vec_reverse` | `vec_reverse(vec) -> void` | `vrote_rt_vec_reverse` |
| `vec_unique` | `vec_unique(vec) -> int` | `vrote_rt_vec_unique` |
| `vec_lower_bound` | `vec_lower_bound(vec, int) -> int` | `vrote_rt_vec_lower_bound` |
| `vec_upper_bound` | `vec_upper_bound(vec, int) -> int` | `vrote_rt_vec_upper_bound` |
| `vec_binary_search` | `vec_binary_search(vec, int) -> bool` | `vrote_rt_vec_binary_search` |
| `vec_prefix_sum` | `vec_prefix_sum(vec) -> vec` | `vrote_rt_vec_prefix_sum` |
| `vec_print` | `vec_print(vec) -> void` | `vrote_rt_vec_print` |

## Ring-buffer deque (12)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `deque_new` | `deque_new() -> deque` | `vrote_rt_deque_new` |
| `deque_free` | `deque_free(deque) -> void` | `vrote_rt_deque_free` |
| `deque_len` | `deque_len(deque) -> int` | `vrote_rt_deque_len` |
| `deque_empty` | `deque_empty(deque) -> bool` | `vrote_rt_deque_empty` |
| `deque_clear` | `deque_clear(deque) -> void` | `vrote_rt_deque_clear` |
| `deque_push_back` | `deque_push_back(deque, int) -> void` | `vrote_rt_deque_push_back` |
| `deque_push_front` | `deque_push_front(deque, int) -> void` | `vrote_rt_deque_push_front` |
| `deque_pop_back` | `deque_pop_back(deque) -> int` | `vrote_rt_deque_pop_back` |
| `deque_pop_front` | `deque_pop_front(deque) -> int` | `vrote_rt_deque_pop_front` |
| `deque_front` | `deque_front(deque) -> int` | `vrote_rt_deque_front` |
| `deque_back` | `deque_back(deque) -> int` | `vrote_rt_deque_back` |
| `deque_get` | `deque_get(deque, int) -> int` | `vrote_rt_deque_get` |

## Binary heaps (minheap / maxheap) (18)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `minheap_new` | `minheap_new() -> minheap` | `vrote_rt_minheap_new` |
| `minheap_from_vec` | `minheap_from_vec(vec) -> minheap` | `vrote_rt_minheap_from_vec` |
| `minheap_free` | `minheap_free(minheap) -> void` | `vrote_rt_minheap_free` |
| `minheap_len` | `minheap_len(minheap) -> int` | `vrote_rt_minheap_len` |
| `minheap_empty` | `minheap_empty(minheap) -> bool` | `vrote_rt_minheap_empty` |
| `minheap_clear` | `minheap_clear(minheap) -> void` | `vrote_rt_minheap_clear` |
| `minheap_push` | `minheap_push(minheap, int) -> void` | `vrote_rt_minheap_push` |
| `minheap_pop` | `minheap_pop(minheap) -> int` | `vrote_rt_minheap_pop` |
| `minheap_top` | `minheap_top(minheap) -> int` | `vrote_rt_minheap_top` |
| `maxheap_new` | `maxheap_new() -> maxheap` | `vrote_rt_maxheap_new` |
| `maxheap_from_vec` | `maxheap_from_vec(vec) -> maxheap` | `vrote_rt_maxheap_from_vec` |
| `maxheap_free` | `maxheap_free(maxheap) -> void` | `vrote_rt_maxheap_free` |
| `maxheap_len` | `maxheap_len(maxheap) -> int` | `vrote_rt_maxheap_len` |
| `maxheap_empty` | `maxheap_empty(maxheap) -> bool` | `vrote_rt_maxheap_empty` |
| `maxheap_clear` | `maxheap_clear(maxheap) -> void` | `vrote_rt_maxheap_clear` |
| `maxheap_push` | `maxheap_push(maxheap, int) -> void` | `vrote_rt_maxheap_push` |
| `maxheap_pop` | `maxheap_pop(maxheap) -> int` | `vrote_rt_maxheap_pop` |
| `maxheap_top` | `maxheap_top(maxheap) -> int` | `vrote_rt_maxheap_top` |

## Disjoint Set Union (dsu) (7)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `dsu_new` | `dsu_new(int) -> dsu` | `vrote_rt_dsu_new` |
| `dsu_free` | `dsu_free(dsu) -> void` | `vrote_rt_dsu_free` |
| `dsu_find` | `dsu_find(dsu, int) -> int` | `vrote_rt_dsu_find` |
| `dsu_union` | `dsu_union(dsu, int, int) -> bool` | `vrote_rt_dsu_union` |
| `dsu_same` | `dsu_same(dsu, int, int) -> bool` | `vrote_rt_dsu_same` |
| `dsu_size` | `dsu_size(dsu, int) -> int` | `vrote_rt_dsu_size` |
| `dsu_components` | `dsu_components(dsu) -> int` | `vrote_rt_dsu_components` |

## Fenwick Tree / Binary Indexed Tree (bit) (7)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `bit_new` | `bit_new(int) -> bit` | `vrote_rt_bit_new` |
| `bit_from_vec` | `bit_from_vec(vec) -> bit` | `vrote_rt_bit_from_vec` |
| `bit_free` | `bit_free(bit) -> void` | `vrote_rt_bit_free` |
| `bit_add` | `bit_add(bit, int, int) -> void` | `vrote_rt_bit_add` |
| `bit_prefix_sum` | `bit_prefix_sum(bit, int) -> int` | `vrote_rt_bit_prefix_sum` |
| `bit_range_sum` | `bit_range_sum(bit, int, int) -> int` | `vrote_rt_bit_range_sum` |
| `bit_lower_bound` | `bit_lower_bound(bit, int) -> int` | `vrote_rt_bit_lower_bound` |

## Iterative bottom-up Segment Tree (2*n memory) (11)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `segtree_sum` | `segtree_sum(int) -> segtree` | `vrote_rt_segtree_sum` |
| `segtree_min` | `segtree_min(int) -> segtree` | `vrote_rt_segtree_min` |
| `segtree_max` | `segtree_max(int) -> segtree` | `vrote_rt_segtree_max` |
| `segtree_sum_from_vec` | `segtree_sum_from_vec(vec) -> segtree` | `vrote_rt_segtree_sum_from_vec` |
| `segtree_min_from_vec` | `segtree_min_from_vec(vec) -> segtree` | `vrote_rt_segtree_min_from_vec` |
| `segtree_max_from_vec` | `segtree_max_from_vec(vec) -> segtree` | `vrote_rt_segtree_max_from_vec` |
| `segtree_free` | `segtree_free(segtree) -> void` | `vrote_rt_segtree_free` |
| `segtree_get` | `segtree_get(segtree, int) -> int` | `vrote_rt_segtree_get` |
| `segtree_set` | `segtree_set(segtree, int, int) -> void` | `vrote_rt_segtree_set` |
| `segtree_add` | `segtree_add(segtree, int, int) -> void` | `vrote_rt_segtree_add` |
| `segtree_query` | `segtree_query(segtree, int, int) -> int` | `vrote_rt_segtree_query` |

## Open-addressing Hash Map (i64 -> i64, SplitMix64, backward-shift delete) (10)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `hashmap_new` | `hashmap_new() -> hashmap` | `vrote_rt_hashmap_new` |
| `hashmap_with_cap` | `hashmap_with_cap(int) -> hashmap` | `vrote_rt_hashmap_with_cap` |
| `hashmap_free` | `hashmap_free(hashmap) -> void` | `vrote_rt_hashmap_free` |
| `hashmap_len` | `hashmap_len(hashmap) -> int` | `vrote_rt_hashmap_len` |
| `hashmap_clear` | `hashmap_clear(hashmap) -> void` | `vrote_rt_hashmap_clear` |
| `hashmap_set` | `hashmap_set(hashmap, int, int) -> void` | `vrote_rt_hashmap_set` |
| `hashmap_get` | `hashmap_get(hashmap, int, int) -> int` | `vrote_rt_hashmap_get` |
| `hashmap_has` | `hashmap_has(hashmap, int) -> bool` | `vrote_rt_hashmap_has` |
| `hashmap_inc` | `hashmap_inc(hashmap, int, int) -> int` | `vrote_rt_hashmap_inc` |
| `hashmap_del` | `hashmap_del(hashmap, int) -> bool` | `vrote_rt_hashmap_del` |

## Forward-star Graph & algorithms (7)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `graph_new` | `graph_new(int, int) -> graph` | `vrote_rt_graph_new` |
| `graph_free` | `graph_free(graph) -> void` | `vrote_rt_graph_free` |
| `graph_add_edge` | `graph_add_edge(graph, int, int, int) -> void` | `vrote_rt_graph_add_edge` |
| `graph_add_undirected` | `graph_add_undirected(graph, int, int, int) -> void` | `vrote_rt_graph_add_undirected` |
| `graph_bfs` | `graph_bfs(graph, int) -> vec` | `vrote_rt_graph_bfs` |
| `graph_dijkstra` | `graph_dijkstra(graph, int) -> vec` | `vrote_rt_graph_dijkstra` |
| `graph_topo_sort` | `graph_topo_sort(graph) -> vec` | `vrote_rt_graph_topo_sort` |

## Math, bit manipulation & number theory (12)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `abs` | `abs(int) -> int` | `vrote_rt_abs` |
| `min` | `min(int, int) -> int` | `vrote_rt_min` |
| `max` | `max(int, int) -> int` | `vrote_rt_max` |
| `popcount` | `popcount(int) -> int` | `vrote_rt_popcount` |
| `ctz` | `ctz(int) -> int` | `vrote_rt_ctz` |
| `clz` | `clz(int) -> int` | `vrote_rt_clz` |
| `gcd` | `gcd(int, int) -> int` | `vrote_rt_gcd` |
| `lcm` | `lcm(int, int) -> int` | `vrote_rt_lcm` |
| `mod_pow` | `mod_pow(int, int, int) -> int` | `vrote_rt_mod_pow` |
| `mod_inv` | `mod_inv(int, int) -> int` | `vrote_rt_mod_inv` |
| `is_prime` | `is_prime(int) -> bool` | `vrote_rt_is_prime` |
| `sieve` | `sieve(int) -> vec` | `vrote_rt_sieve` |

## String algorithms (5)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `str_len` | `str_len(string) -> int` | `vrote_rt_str_len` |
| `str_char_at` | `str_char_at(string, int) -> int` | `vrote_rt_str_char_at` |
| `str_kmp_search` | `str_kmp_search(string, string) -> int` | `vrote_rt_str_kmp_search` |
| `str_kmp_count` | `str_kmp_count(string, string) -> int` | `vrote_rt_str_kmp_count` |
| `str_z_array` | `str_z_array(string) -> vec` | `vrote_rt_str_z_array` |

## Backend string utilities & conversions (14)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `str_starts_with` | `str_starts_with(string, string) -> bool` | `vrote_rt_str_starts_with` |
| `str_ends_with` | `str_ends_with(string, string) -> bool` | `vrote_rt_str_ends_with` |
| `str_contains` | `str_contains(string, string) -> bool` | `vrote_rt_str_contains` |
| `str_substr` | `str_substr(string, int, int) -> string` | `vrote_rt_str_substr` |
| `str_trim` | `str_trim(string) -> string` | `vrote_rt_str_trim` |
| `str_to_lower` | `str_to_lower(string) -> string` | `vrote_rt_str_to_lower` |
| `str_to_upper` | `str_to_upper(string) -> string` | `vrote_rt_str_to_upper` |
| `str_replace` | `str_replace(string, string, string) -> string` | `vrote_rt_str_replace` |
| `str_split_count` | `str_split_count(string, string) -> int` | `vrote_rt_str_split_count` |
| `str_split_get` | `str_split_get(string, string, int) -> string` | `vrote_rt_str_split_get` |
| `int_to_str` | `int_to_str(int) -> string` | `vrote_rt_int_to_str` |
| `float_to_str` | `float_to_str(float) -> string` | `vrote_rt_float_to_str` |
| `bool_to_str` | `bool_to_str(bool) -> string` | `vrote_rt_bool_to_str` |
| `str_to_int` | `str_to_int(string, int) -> int` | `vrote_rt_str_to_int` |

## String hash map (string -> string) (8)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `strmap_new` | `strmap_new() -> strmap` | `vrote_rt_strmap_new` |
| `strmap_free` | `strmap_free(strmap) -> void` | `vrote_rt_strmap_free` |
| `strmap_len` | `strmap_len(strmap) -> int` | `vrote_rt_strmap_len` |
| `strmap_clear` | `strmap_clear(strmap) -> void` | `vrote_rt_strmap_clear` |
| `strmap_set` | `strmap_set(strmap, string, string) -> void` | `vrote_rt_strmap_set` |
| `strmap_get` | `strmap_get(strmap, string, string) -> string` | `vrote_rt_strmap_get` |
| `strmap_has` | `strmap_has(strmap, string) -> bool` | `vrote_rt_strmap_has` |
| `strmap_del` | `strmap_del(strmap, string) -> bool` | `vrote_rt_strmap_del` |

## File I/O, environment, time, sleep, process & CLI arguments (11)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `file_read` | `file_read(string) -> string` | `vrote_rt_file_read` |
| `file_write` | `file_write(string, string) -> bool` | `vrote_rt_file_write` |
| `file_append` | `file_append(string, string) -> bool` | `vrote_rt_file_append` |
| `file_exists` | `file_exists(string) -> bool` | `vrote_rt_file_exists` |
| `file_delete` | `file_delete(string) -> bool` | `vrote_rt_file_delete` |
| `env_get` | `env_get(string, string) -> string` | `vrote_rt_env_get` |
| `now_ms` | `now_ms() -> int` | `vrote_rt_now_ms` |
| `sleep_ms` | `sleep_ms(int) -> void` | `vrote_rt_sleep_ms` |
| `exit_code` | `exit_code(int) -> void` | `vrote_rt_exit_code` |
| `args_len` | `args_len() -> int` | `vrote_rt_args_len` |
| `args_get` | `args_get(int) -> string` | `vrote_rt_args_get` |

## JSON builder & parser (30)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `json_obj` | `json_obj() -> json` | `vrote_rt_json_obj` |
| `json_arr` | `json_arr() -> json` | `vrote_rt_json_arr` |
| `json_free` | `json_free(json) -> void` | `vrote_rt_json_free` |
| `json_parse` | `json_parse(string) -> json` | `vrote_rt_json_parse` |
| `json_ok` | `json_ok(json) -> bool` | `vrote_rt_json_ok` |
| `json_type` | `json_type(json) -> string` | `vrote_rt_json_type` |
| `json_stringify` | `json_stringify(json) -> string` | `vrote_rt_json_stringify` |
| `json_set` | `json_set(json, string, json) -> void` | `vrote_rt_json_set` |
| `json_set_null` | `json_set_null(json, string) -> void` | `vrote_rt_json_set_null` |
| `json_set_bool` | `json_set_bool(json, string, bool) -> void` | `vrote_rt_json_set_bool` |
| `json_set_int` | `json_set_int(json, string, int) -> void` | `vrote_rt_json_set_int` |
| `json_set_float` | `json_set_float(json, string, float) -> void` | `vrote_rt_json_set_float` |
| `json_set_str` | `json_set_str(json, string, string) -> void` | `vrote_rt_json_set_str` |
| `json_push` | `json_push(json, json) -> void` | `vrote_rt_json_push` |
| `json_push_bool` | `json_push_bool(json, bool) -> void` | `vrote_rt_json_push_bool` |
| `json_push_int` | `json_push_int(json, int) -> void` | `vrote_rt_json_push_int` |
| `json_push_float` | `json_push_float(json, float) -> void` | `vrote_rt_json_push_float` |
| `json_push_str` | `json_push_str(json, string) -> void` | `vrote_rt_json_push_str` |
| `json_has` | `json_has(json, string) -> bool` | `vrote_rt_json_has` |
| `json_len` | `json_len(json) -> int` | `vrote_rt_json_len` |
| `json_get` | `json_get(json, string) -> json` | `vrote_rt_json_get` |
| `json_at` | `json_at(json, int) -> json` | `vrote_rt_json_at` |
| `json_as_str` | `json_as_str(json) -> string` | `vrote_rt_json_as_str` |
| `json_as_int` | `json_as_int(json) -> int` | `vrote_rt_json_as_int` |
| `json_as_float` | `json_as_float(json) -> float` | `vrote_rt_json_as_float` |
| `json_as_bool` | `json_as_bool(json) -> bool` | `vrote_rt_json_as_bool` |
| `json_get_str` | `json_get_str(json, string, string) -> string` | `vrote_rt_json_get_str` |
| `json_get_int` | `json_get_int(json, string, int) -> int` | `vrote_rt_json_get_int` |
| `json_get_float` | `json_get_float(json, string, float) -> float` | `vrote_rt_json_get_float` |
| `json_get_bool` | `json_get_bool(json, string, bool) -> bool` | `vrote_rt_json_get_bool` |

## HTTP/1.1 Server (19)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `http_listen` | `http_listen(int) -> http_server` | `vrote_rt_http_listen` |
| `http_port` | `http_port(http_server) -> int` | `vrote_rt_http_port` |
| `http_close` | `http_close(http_server) -> void` | `vrote_rt_http_close` |
| `http_accept` | `http_accept(http_server) -> http_req` | `vrote_rt_http_accept` |
| `http_method` | `http_method(http_req) -> string` | `vrote_rt_http_method` |
| `http_path` | `http_path(http_req) -> string` | `vrote_rt_http_path` |
| `http_query` | `http_query(http_req, string) -> string` | `vrote_rt_http_query` |
| `http_header` | `http_header(http_req, string) -> string` | `vrote_rt_http_header` |
| `http_body` | `http_body(http_req) -> string` | `vrote_rt_http_body` |
| `http_respond` | `http_respond(http_req, int, string, string) -> void` | `vrote_rt_http_respond` |
| `http_respond_json` | `http_respond_json(http_req, int, string) -> void` | `vrote_rt_http_respond_json` |
| `http_respond_text` | `http_respond_text(http_req, int, string) -> void` | `vrote_rt_http_respond_text` |
| `http_respond_html` | `http_respond_html(http_req, int, string) -> void` | `vrote_rt_http_respond_html` |
| `http_redirect` | `http_redirect(http_req, string, int) -> void` | `vrote_rt_http_redirect` |
| `http_param` | `http_param(http_req, string) -> string` | `vrote_rt_http_param` |
| `http_req_free` | `http_req_free(http_req) -> void` | `vrote_rt_http_req_free` |
| `http_set_header` | `http_set_header(http_req, string, string) -> void` | `vrote_rt_http_set_header` |
| `http_enable_cors` | `http_enable_cors(http_req) -> void` | `vrote_rt_http_enable_cors` |
| `http_elapsed_ms` | `http_elapsed_ms(http_req) -> int` | `vrote_rt_http_elapsed_ms` |

## Declarative HTTP Router (3)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `router_new` | `router_new() -> router` | `vrote_rt_router_new` |
| `router_free` | `router_free(router) -> void` | `vrote_rt_router_free` |
| `router_dispatch` | `router_dispatch(router, http_req) -> bool` | `vrote_rt_router_dispatch` |

## Assertions, Crypto, Encoding & JWT (HS256) (12)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `assert` | `assert(bool, string) -> void` | `vrote_rt_assert` |
| `secure_eq` | `secure_eq(string, string) -> bool` | `vrote_rt_secure_eq` |
| `random_hex` | `random_hex(int) -> string` | `vrote_rt_random_hex` |
| `sha256` | `sha256(string) -> string` | `vrote_rt_sha256` |
| `hmac_sha256` | `hmac_sha256(string, string) -> string` | `vrote_rt_hmac_sha256` |
| `base64_encode` | `base64_encode(string) -> string` | `vrote_rt_base64_encode` |
| `base64_decode` | `base64_decode(string) -> string` | `vrote_rt_base64_decode` |
| `base64url_encode` | `base64url_encode(string) -> string` | `vrote_rt_base64url_encode` |
| `base64url_decode` | `base64url_decode(string) -> string` | `vrote_rt_base64url_decode` |
| `jwt_sign` | `jwt_sign(string, string) -> string` | `vrote_rt_jwt_sign` |
| `jwt_verify` | `jwt_verify(string, string) -> bool` | `vrote_rt_jwt_verify` |
| `jwt_payload` | `jwt_payload(string, string) -> string` | `vrote_rt_jwt_payload` |

## Thread-safe TTL Cache (string -> string) (7)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `cache_new` | `cache_new() -> cache` | `vrote_rt_cache_new` |
| `cache_free` | `cache_free(cache) -> void` | `vrote_rt_cache_free` |
| `cache_set` | `cache_set(cache, string, string, int) -> void` | `vrote_rt_cache_set` |
| `cache_get` | `cache_get(cache, string, string) -> string` | `vrote_rt_cache_get` |
| `cache_has` | `cache_has(cache, string) -> bool` | `vrote_rt_cache_has` |
| `cache_del` | `cache_del(cache, string) -> bool` | `vrote_rt_cache_del` |
| `cache_len` | `cache_len(cache) -> int` | `vrote_rt_cache_len` |

## Advanced CP: Lazy Segment Tree, SCC, Bellman-Ford, MST, Combinatorics, Strings (17)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `lseg_sum` | `lseg_sum(int) -> lseg` | `vrote_rt_lseg_sum` |
| `lseg_sum_from_vec` | `lseg_sum_from_vec(vec) -> lseg` | `vrote_rt_lseg_sum_from_vec` |
| `lseg_free` | `lseg_free(lseg) -> void` | `vrote_rt_lseg_free` |
| `lseg_add` | `lseg_add(lseg, int, int, int) -> void` | `vrote_rt_lseg_add` |
| `lseg_query` | `lseg_query(lseg, int, int) -> int` | `vrote_rt_lseg_query` |
| `graph_scc` | `graph_scc(graph) -> vec` | `vrote_rt_graph_scc` |
| `graph_bellman_ford` | `graph_bellman_ford(graph, int) -> vec` | `vrote_rt_graph_bellman_ford` |
| `graph_mst` | `graph_mst(graph) -> int` | `vrote_rt_graph_mst` |
| `nck` | `nck(int, int, int) -> int` | `vrote_rt_nck` |
| `ext_gcd` | `ext_gcd(int, int) -> vec` | `vrote_rt_ext_gcd` |
| `euler_phi` | `euler_phi(int) -> int` | `vrote_rt_euler_phi` |
| `divisors` | `divisors(int) -> vec` | `vrote_rt_divisors` |
| `prime_factors` | `prime_factors(int) -> vec` | `vrote_rt_prime_factors` |
| `isqrt` | `isqrt(int) -> int` | `vrote_rt_isqrt` |
| `fib_mod` | `fib_mod(int, int) -> int` | `vrote_rt_fib_mod` |
| `str_manacher` | `str_manacher(string) -> int` | `vrote_rt_str_manacher` |
| `str_rolling_hash` | `str_rolling_hash(string) -> int` | `vrote_rt_str_rolling_hash` |

## Regex, Lock-Free Atomic Counter, Filesystem/Path, System, Math, Escaping & Cookies (37)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `regex_match` | `regex_match(string, string) -> bool` | `vrote_rt_regex_match` |
| `regex_find` | `regex_find(string, string) -> string` | `vrote_rt_regex_find` |
| `regex_replace` | `regex_replace(string, string, string) -> string` | `vrote_rt_regex_replace` |
| `counter_new` | `counter_new() -> counter` | `vrote_rt_counter_new` |
| `counter_inc` | `counter_inc(counter, int) -> int` | `vrote_rt_counter_inc` |
| `counter_get` | `counter_get(counter) -> int` | `vrote_rt_counter_get` |
| `counter_set` | `counter_set(counter, int) -> void` | `vrote_rt_counter_set` |
| `counter_free` | `counter_free(counter) -> void` | `vrote_rt_counter_free` |
| `dir_list` | `dir_list(string) -> string` | `vrote_rt_dir_list` |
| `dir_mkdir` | `dir_mkdir(string) -> bool` | `vrote_rt_dir_mkdir` |
| `path_join` | `path_join(string, string) -> string` | `vrote_rt_path_join` |
| `path_base` | `path_base(string) -> string` | `vrote_rt_path_base` |
| `path_ext` | `path_ext(string) -> string` | `vrote_rt_path_ext` |
| `file_size` | `file_size(string) -> int` | `vrote_rt_file_size` |
| `cwd` | `cwd() -> string` | `vrote_rt_cwd` |
| `exec_cmd` | `exec_cmd(string) -> string` | `vrote_rt_exec_cmd` |
| `rand_int` | `rand_int(int, int) -> int` | `vrote_rt_rand_int` |
| `uptime_ms` | `uptime_ms() -> int` | `vrote_rt_uptime_ms` |
| `math_sqrt` | `math_sqrt(float) -> float` | `vrote_rt_math_sqrt` |
| `math_pow` | `math_pow(float, float) -> float` | `vrote_rt_math_pow` |
| `math_sin` | `math_sin(float) -> float` | `vrote_rt_math_sin` |
| `math_cos` | `math_cos(float) -> float` | `vrote_rt_math_cos` |
| `math_tan` | `math_tan(float) -> float` | `vrote_rt_math_tan` |
| `math_log` | `math_log(float) -> float` | `vrote_rt_math_log` |
| `math_exp` | `math_exp(float) -> float` | `vrote_rt_math_exp` |
| `math_floor` | `math_floor(float) -> float` | `vrote_rt_math_floor` |
| `math_ceil` | `math_ceil(float) -> float` | `vrote_rt_math_ceil` |
| `math_round` | `math_round(float) -> float` | `vrote_rt_math_round` |
| `math_fabs` | `math_fabs(float) -> float` | `vrote_rt_math_fabs` |
| `uuid_v4` | `uuid_v4() -> string` | `vrote_rt_uuid_v4` |
| `hash_password` | `hash_password(string, string, int) -> string` | `vrote_rt_hash_password` |
| `html_escape` | `html_escape(string) -> string` | `vrote_rt_html_escape` |
| `url_encode` | `url_encode(string) -> string` | `vrote_rt_url_encode` |
| `url_decode` | `url_decode(string) -> string` | `vrote_rt_url_decode` |
| `http_cookie` | `http_cookie(http_req, string) -> string` | `vrote_rt_http_cookie` |
| `http_set_cookie` | `http_set_cookie(http_req, string, string, int) -> void` | `vrote_rt_http_set_cookie` |
| `http_serve_file` | `http_serve_file(http_req, string) -> bool` | `vrote_rt_http_serve_file` |

## Dynamic String Vector (strvec) (11)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `strvec_new` | `strvec_new() -> strvec` | `vrote_rt_strvec_new` |
| `strvec_free` | `strvec_free(strvec) -> void` | `vrote_rt_strvec_free` |
| `strvec_len` | `strvec_len(strvec) -> int` | `vrote_rt_strvec_len` |
| `strvec_clear` | `strvec_clear(strvec) -> void` | `vrote_rt_strvec_clear` |
| `strvec_push` | `strvec_push(strvec, string) -> void` | `vrote_rt_strvec_push` |
| `strvec_pop` | `strvec_pop(strvec) -> string` | `vrote_rt_strvec_pop` |
| `strvec_get` | `strvec_get(strvec, int) -> string` | `vrote_rt_strvec_get` |
| `strvec_set` | `strvec_set(strvec, int, string) -> void` | `vrote_rt_strvec_set` |
| `strvec_sort` | `strvec_sort(strvec) -> void` | `vrote_rt_strvec_sort` |
| `strvec_join` | `strvec_join(strvec, string) -> string` | `vrote_rt_strvec_join` |
| `strvec_split` | `strvec_split(string, string) -> strvec` | `vrote_rt_strvec_split` |

## 2D Matrix + Fast Modular Matrix Exponentiation (9)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `mat_new` | `mat_new(int, int, int) -> matrix` | `vrote_rt_mat_new` |
| `mat_free` | `mat_free(matrix) -> void` | `vrote_rt_mat_free` |
| `mat_rows` | `mat_rows(matrix) -> int` | `vrote_rt_mat_rows` |
| `mat_cols` | `mat_cols(matrix) -> int` | `vrote_rt_mat_cols` |
| `mat_get` | `mat_get(matrix, int, int) -> int` | `vrote_rt_mat_get` |
| `mat_set` | `mat_set(matrix, int, int, int) -> void` | `vrote_rt_mat_set` |
| `mat_add` | `mat_add(matrix, int, int, int) -> void` | `vrote_rt_mat_add` |
| `mat_mul_mod` | `mat_mul_mod(matrix, matrix, int) -> matrix` | `vrote_rt_mat_mul_mod` |
| `mat_pow_mod` | `mat_pow_mod(matrix, int, int) -> matrix` | `vrote_rt_mat_pow_mod` |

## 64-bit Word-Packed Bitset (64x compact DP/graph bitset) (11)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `bitset_new` | `bitset_new(int) -> bitset` | `vrote_rt_bitset_new` |
| `bitset_free` | `bitset_free(bitset) -> void` | `vrote_rt_bitset_free` |
| `bitset_set` | `bitset_set(bitset, int) -> void` | `vrote_rt_bitset_set` |
| `bitset_clear` | `bitset_clear(bitset, int) -> void` | `vrote_rt_bitset_clear` |
| `bitset_flip` | `bitset_flip(bitset, int) -> void` | `vrote_rt_bitset_flip` |
| `bitset_test` | `bitset_test(bitset, int) -> bool` | `vrote_rt_bitset_test` |
| `bitset_count` | `bitset_count(bitset) -> int` | `vrote_rt_bitset_count` |
| `bitset_or_into` | `bitset_or_into(bitset, bitset) -> void` | `vrote_rt_bitset_or_into` |
| `bitset_and_into` | `bitset_and_into(bitset, bitset) -> void` | `vrote_rt_bitset_and_into` |
| `bitset_xor_into` | `bitset_xor_into(bitset, bitset) -> void` | `vrote_rt_bitset_xor_into` |
| `bitset_or_shl_into` | `bitset_or_shl_into(bitset, bitset, int) -> void` | `vrote_rt_bitset_or_shl_into` |

## Raw POSIX TCP Sockets (7)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `tcp_listen` | `tcp_listen(int) -> tcp_socket` | `vrote_rt_tcp_listen` |
| `tcp_port` | `tcp_port(tcp_socket) -> int` | `vrote_rt_tcp_port` |
| `tcp_accept` | `tcp_accept(tcp_socket) -> tcp_socket` | `vrote_rt_tcp_accept` |
| `tcp_connect` | `tcp_connect(string, int) -> tcp_socket` | `vrote_rt_tcp_connect` |
| `tcp_send` | `tcp_send(tcp_socket, string) -> int` | `vrote_rt_tcp_send` |
| `tcp_recv` | `tcp_recv(tcp_socket, int) -> string` | `vrote_rt_tcp_recv` |
| `tcp_close` | `tcp_close(tcp_socket) -> void` | `vrote_rt_tcp_close` |

## Hex & CSV utilities (4)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `hex_encode` | `hex_encode(string) -> string` | `vrote_rt_hex_encode` |
| `hex_decode` | `hex_decode(string) -> string` | `vrote_rt_hex_decode` |
| `csv_escape` | `csv_escape(string) -> string` | `vrote_rt_csv_escape` |
| `csv_get` | `csv_get(string, int) -> string` | `vrote_rt_csv_get` |

## Full-Stack Web App Runtime: SSR Templates, Forms, .env, Rate Limiter, WebSockets, Keys (17)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `tmpl_render` | `tmpl_render(string, strmap) -> string` | `vrote_rt_tmpl_render` |
| `tmpl_render_file` | `tmpl_render_file(string, strmap) -> string` | `vrote_rt_tmpl_render_file` |
| `http_form` | `http_form(http_req, string) -> string` | `vrote_rt_http_form` |
| `http_client_ip` | `http_client_ip(http_req) -> string` | `vrote_rt_http_client_ip` |
| `http_log_request` | `http_log_request(http_req, int) -> void` | `vrote_rt_http_log_request` |
| `dotenv_load` | `dotenv_load(string) -> strmap` | `vrote_rt_dotenv_load` |
| `strmap_keys` | `strmap_keys(strmap) -> strvec` | `vrote_rt_strmap_keys` |
| `json_keys` | `json_keys(json) -> strvec` | `vrote_rt_json_keys` |
| `rl_new` | `rl_new(int, int) -> ratelimit` | `vrote_rt_rl_new` |
| `rl_allow` | `rl_allow(ratelimit, string) -> bool` | `vrote_rt_rl_allow` |
| `rl_free` | `rl_free(ratelimit) -> void` | `vrote_rt_rl_free` |
| `ws_is_upgrade` | `ws_is_upgrade(http_req) -> bool` | `vrote_rt_ws_is_upgrade` |
| `ws_accept` | `ws_accept(http_req) -> ws_conn` | `vrote_rt_ws_accept` |
| `ws_is_open` | `ws_is_open(ws_conn) -> bool` | `vrote_rt_ws_is_open` |
| `ws_send_text` | `ws_send_text(ws_conn, string) -> bool` | `vrote_rt_ws_send_text` |
| `ws_recv_text` | `ws_recv_text(ws_conn) -> string` | `vrote_rt_ws_recv_text` |
| `ws_close` | `ws_close(ws_conn) -> void` | `vrote_rt_ws_close` |

## Higher-order functional combinators (first-class fn pointers) & panic (10)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `panic` | `panic(string) -> void` | `vrote_rt_panic` |
| `vec_map` | `vec_map(vec, fn(int) -> int) -> vec` | `vrote_rt_vec_map` |
| `vec_filter` | `vec_filter(vec, fn(int) -> bool) -> vec` | `vrote_rt_vec_filter` |
| `vec_reduce` | `vec_reduce(vec, int, fn(int, int) -> int) -> int` | `vrote_rt_vec_reduce` |
| `vec_for_each` | `vec_for_each(vec, fn(int) -> void) -> void` | `vrote_rt_vec_for_each` |
| `vec_any` | `vec_any(vec, fn(int) -> bool) -> bool` | `vrote_rt_vec_any` |
| `vec_all` | `vec_all(vec, fn(int) -> bool) -> bool` | `vrote_rt_vec_all` |
| `vec_sort_by` | `vec_sort_by(vec, fn(int, int) -> bool) -> void` | `vrote_rt_vec_sort_by` |
| `strvec_map` | `strvec_map(strvec, fn(string) -> string) -> strvec` | `vrote_rt_strvec_map` |
| `strvec_filter` | `strvec_filter(strvec, fn(string) -> bool) -> strvec` | `vrote_rt_strvec_filter` |

## 1. Char / ASCII (14)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `char_is_alpha` | `char_is_alpha(int) -> bool` | `vrote_rt_char_is_alpha` |
| `char_is_digit` | `char_is_digit(int) -> bool` | `vrote_rt_char_is_digit` |
| `char_is_alnum` | `char_is_alnum(int) -> bool` | `vrote_rt_char_is_alnum` |
| `char_is_space` | `char_is_space(int) -> bool` | `vrote_rt_char_is_space` |
| `char_is_upper` | `char_is_upper(int) -> bool` | `vrote_rt_char_is_upper` |
| `char_is_lower` | `char_is_lower(int) -> bool` | `vrote_rt_char_is_lower` |
| `char_is_hex` | `char_is_hex(int) -> bool` | `vrote_rt_char_is_hex` |
| `char_to_upper` | `char_to_upper(int) -> int` | `vrote_rt_char_to_upper` |
| `char_to_lower` | `char_to_lower(int) -> int` | `vrote_rt_char_to_lower` |
| `char_from_code` | `char_from_code(int) -> string` | `vrote_rt_char_from_code` |
| `str_ord` | `str_ord(string) -> int` | `vrote_rt_str_ord` |
| `str_is_empty` | `str_is_empty(string) -> bool` | `vrote_rt_str_is_empty` |
| `str_is_int` | `str_is_int(string) -> bool` | `vrote_rt_str_is_int` |
| `str_is_alpha` | `str_is_alpha(string) -> bool` | `vrote_rt_str_is_alpha` |

## 2. Extended Strings (20)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `str_index_of` | `str_index_of(string, string) -> int` | `vrote_rt_str_index_of` |
| `str_last_index_of` | `str_last_index_of(string, string) -> int` | `vrote_rt_str_last_index_of` |
| `str_count` | `str_count(string, string) -> int` | `vrote_rt_str_count` |
| `str_repeat` | `str_repeat(string, int) -> string` | `vrote_rt_str_repeat` |
| `str_reverse` | `str_reverse(string) -> string` | `vrote_rt_str_reverse` |
| `str_pad_left` | `str_pad_left(string, int, string) -> string` | `vrote_rt_str_pad_left` |
| `str_pad_right` | `str_pad_right(string, int, string) -> string` | `vrote_rt_str_pad_right` |
| `str_center` | `str_center(string, int, string) -> string` | `vrote_rt_str_center` |
| `str_trim_left` | `str_trim_left(string) -> string` | `vrote_rt_str_trim_left` |
| `str_trim_right` | `str_trim_right(string) -> string` | `vrote_rt_str_trim_right` |
| `str_strip_prefix` | `str_strip_prefix(string, string) -> string` | `vrote_rt_str_strip_prefix` |
| `str_strip_suffix` | `str_strip_suffix(string, string) -> string` | `vrote_rt_str_strip_suffix` |
| `str_slice` | `str_slice(string, int, int) -> string` | `vrote_rt_str_slice` |
| `str_capitalize` | `str_capitalize(string) -> string` | `vrote_rt_str_capitalize` |
| `str_title` | `str_title(string) -> string` | `vrote_rt_str_title` |
| `str_is_blank` | `str_is_blank(string) -> bool` | `vrote_rt_str_is_blank` |
| `str_eq_fold` | `str_eq_fold(string, string) -> bool` | `vrote_rt_str_eq_fold` |
| `str_lines` | `str_lines(string) -> strvec` | `vrote_rt_str_lines` |
| `str_words` | `str_words(string) -> strvec` | `vrote_rt_str_words` |
| `str_truncate` | `str_truncate(string, int, string) -> string` | `vrote_rt_str_truncate` |

## 3. Extended Math (24)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `math_pi` | `math_pi() -> float` | `vrote_rt_math_pi` |
| `math_e` | `math_e() -> float` | `vrote_rt_math_e` |
| `math_tau` | `math_tau() -> float` | `vrote_rt_math_tau` |
| `math_inf` | `math_inf() -> float` | `vrote_rt_math_inf` |
| `math_isnan` | `math_isnan(float) -> bool` | `vrote_rt_math_isnan` |
| `math_isinf` | `math_isinf(float) -> bool` | `vrote_rt_math_isinf` |
| `math_asin` | `math_asin(float) -> float` | `vrote_rt_math_asin` |
| `math_acos` | `math_acos(float) -> float` | `vrote_rt_math_acos` |
| `math_atan` | `math_atan(float) -> float` | `vrote_rt_math_atan` |
| `math_atan2` | `math_atan2(float, float) -> float` | `vrote_rt_math_atan2` |
| `math_sinh` | `math_sinh(float) -> float` | `vrote_rt_math_sinh` |
| `math_cosh` | `math_cosh(float) -> float` | `vrote_rt_math_cosh` |
| `math_tanh` | `math_tanh(float) -> float` | `vrote_rt_math_tanh` |
| `math_log2` | `math_log2(float) -> float` | `vrote_rt_math_log2` |
| `math_log10` | `math_log10(float) -> float` | `vrote_rt_math_log10` |
| `math_cbrt` | `math_cbrt(float) -> float` | `vrote_rt_math_cbrt` |
| `math_hypot` | `math_hypot(float, float) -> float` | `vrote_rt_math_hypot` |
| `math_trunc` | `math_trunc(float) -> float` | `vrote_rt_math_trunc` |
| `math_fmod` | `math_fmod(float, float) -> float` | `vrote_rt_math_fmod` |
| `math_lerp` | `math_lerp(float, float, float) -> float` | `vrote_rt_math_lerp` |
| `math_clamp_f` | `math_clamp_f(float, float, float) -> float` | `vrote_rt_math_clamp_f` |
| `clamp` | `clamp(int, int, int) -> int` | `vrote_rt_clamp` |
| `sign` | `sign(int) -> int` | `vrote_rt_sign` |
| `pow_int` | `pow_int(int, int) -> int` | `vrote_rt_pow_int` |

## 4. Vector Stats & Helpers (16)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `vec_sum` | `vec_sum(vec) -> int` | `vrote_rt_vec_sum` |
| `vec_min` | `vec_min(vec) -> int` | `vrote_rt_vec_min` |
| `vec_max` | `vec_max(vec) -> int` | `vrote_rt_vec_max` |
| `vec_argmin` | `vec_argmin(vec) -> int` | `vrote_rt_vec_argmin` |
| `vec_argmax` | `vec_argmax(vec) -> int` | `vrote_rt_vec_argmax` |
| `vec_mean` | `vec_mean(vec) -> float` | `vrote_rt_vec_mean` |
| `vec_median` | `vec_median(vec) -> float` | `vrote_rt_vec_median` |
| `vec_variance` | `vec_variance(vec) -> float` | `vrote_rt_vec_variance` |
| `vec_index_of` | `vec_index_of(vec, int) -> int` | `vrote_rt_vec_index_of` |
| `vec_last_index_of` | `vec_last_index_of(vec, int) -> int` | `vrote_rt_vec_last_index_of` |
| `vec_contains` | `vec_contains(vec, int) -> bool` | `vrote_rt_vec_contains` |
| `vec_count_val` | `vec_count_val(vec, int) -> int` | `vrote_rt_vec_count_val` |
| `vec_clone` | `vec_clone(vec) -> vec` | `vrote_rt_vec_clone` |
| `vec_slice` | `vec_slice(vec, int, int) -> vec` | `vrote_rt_vec_slice` |
| `vec_concat` | `vec_concat(vec, vec) -> vec` | `vrote_rt_vec_concat` |
| `vec_range` | `vec_range(int, int, int) -> vec` | `vrote_rt_vec_range` |

## 5. Date / Time (12)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `time_unix_sec` | `time_unix_sec() -> int` | `vrote_rt_time_unix_sec` |
| `time_year` | `time_year() -> int` | `vrote_rt_time_year` |
| `time_month` | `time_month() -> int` | `vrote_rt_time_month` |
| `time_day` | `time_day() -> int` | `vrote_rt_time_day` |
| `time_hour` | `time_hour() -> int` | `vrote_rt_time_hour` |
| `time_minute` | `time_minute() -> int` | `vrote_rt_time_minute` |
| `time_second` | `time_second() -> int` | `vrote_rt_time_second` |
| `time_weekday` | `time_weekday() -> int` | `vrote_rt_time_weekday` |
| `time_is_leap_year` | `time_is_leap_year(int) -> bool` | `vrote_rt_time_is_leap_year` |
| `time_format` | `time_format(int, string) -> string` | `vrote_rt_time_format` |
| `time_iso_utc` | `time_iso_utc() -> string` | `vrote_rt_time_iso_utc` |
| `time_date_str` | `time_date_str() -> string` | `vrote_rt_time_date_str` |

## 6. ANSI Colors (8)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `ansi_red` | `ansi_red(string) -> string` | `vrote_rt_ansi_red` |
| `ansi_green` | `ansi_green(string) -> string` | `vrote_rt_ansi_green` |
| `ansi_yellow` | `ansi_yellow(string) -> string` | `vrote_rt_ansi_yellow` |
| `ansi_blue` | `ansi_blue(string) -> string` | `vrote_rt_ansi_blue` |
| `ansi_magenta` | `ansi_magenta(string) -> string` | `vrote_rt_ansi_magenta` |
| `ansi_cyan` | `ansi_cyan(string) -> string` | `vrote_rt_ansi_cyan` |
| `ansi_bold` | `ansi_bold(string) -> string` | `vrote_rt_ansi_bold` |
| `ansi_dim` | `ansi_dim(string) -> string` | `vrote_rt_ansi_dim` |

## 7. Checksums, Classic Hashes & Simple Ciphers (6)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `crc32` | `crc32(string) -> int` | `vrote_rt_crc32` |
| `fnv1a` | `fnv1a(string) -> int` | `vrote_rt_fnv1a` |
| `adler32` | `adler32(string) -> int` | `vrote_rt_adler32` |
| `djb2` | `djb2(string) -> int` | `vrote_rt_djb2` |
| `rot13` | `rot13(string) -> string` | `vrote_rt_rot13` |
| `xor_cipher_hex` | `xor_cipher_hex(string, string) -> string` | `vrote_rt_xor_cipher_hex` |

## 8. OS / System Info (6)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `os_name` | `os_name() -> string` | `vrote_rt_os_name` |
| `arch_name` | `arch_name() -> string` | `vrote_rt_arch_name` |
| `pid` | `pid() -> int` | `vrote_rt_pid` |
| `hostname` | `hostname() -> string` | `vrote_rt_hostname` |
| `cpu_count` | `cpu_count() -> int` | `vrote_rt_cpu_count` |
| `env_has` | `env_has(string) -> bool` | `vrote_rt_env_has` |

## Outgoing HTTP/1.1 client (thread-local status) (3)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `http_get` | `http_get(string) -> string` | `vrote_rt_http_get` |
| `http_post` | `http_post(string, string, string) -> string` | `vrote_rt_http_post` |
| `http_last_status` | `http_last_status() -> int` | `vrote_rt_http_last_status` |

## Structured JSON logging (thread-safe stderr JSONL) (3)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `log_info` | `log_info(string) -> void` | `vrote_rt_log_info` |
| `log_warn` | `log_warn(string) -> void` | `vrote_rt_log_warn` |
| `log_error` | `log_error(string) -> void` | `vrote_rt_log_error` |

## SQLite3 embedded database (linked with -lsqlite3 only when used) (19)

| Function | Signature | C Runtime Symbol |
| :--- | :--- | :--- |
| `db_open` | `db_open(string) -> db` | `vrote_rt_db_open` |
| `db_close` | `db_close(db) -> void` | `vrote_rt_db_close` |
| `db_last_error` | `db_last_error(db) -> string` | `vrote_rt_db_last_error` |
| `db_changes` | `db_changes(db) -> int` | `vrote_rt_db_changes` |
| `db_last_insert_id` | `db_last_insert_id(db) -> int` | `vrote_rt_db_last_insert_id` |
| `db_exec` | `db_exec(db, string) -> bool` | `vrote_rt_db_exec` |
| `db_exec_1` | `db_exec_1(db, string, string) -> bool` | `vrote_rt_db_exec_1` |
| `db_exec_2` | `db_exec_2(db, string, string, string) -> bool` | `vrote_rt_db_exec_2` |
| `db_exec_3` | `db_exec_3(db, string, string, string, string) -> bool` | `vrote_rt_db_exec_3` |
| `db_query` | `db_query(db, string) -> rows` | `vrote_rt_db_query` |
| `db_query_1` | `db_query_1(db, string, string) -> rows` | `vrote_rt_db_query_1` |
| `db_query_2` | `db_query_2(db, string, string, string) -> rows` | `vrote_rt_db_query_2` |
| `db_to_json` | `db_to_json(db, string) -> string` | `vrote_rt_db_to_json` |
| `rows_next` | `rows_next(rows) -> bool` | `vrote_rt_rows_next` |
| `rows_col_count` | `rows_col_count(rows) -> int` | `vrote_rt_rows_col_count` |
| `rows_col_int` | `rows_col_int(rows, int) -> int` | `vrote_rt_rows_col_int` |
| `rows_col_float` | `rows_col_float(rows, int) -> float` | `vrote_rt_rows_col_float` |
| `rows_col_str` | `rows_col_str(rows, int) -> string` | `vrote_rt_rows_col_str` |
| `rows_free` | `rows_free(rows) -> void` | `vrote_rt_rows_free` |
