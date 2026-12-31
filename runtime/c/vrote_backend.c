/*
 * vrote_backend.c — Zero-dependency backend runtime for vrote.
 *
 * Includes:
 *   - String manipulation & conversions
 *   - String-keyed open-addressing hash map (strmap: FNV-1a + backward-shift delete)
 *   - File I/O, environment variables, clock, sleep, CLI args
 *   - JSON builder & recursive-descent parser (with full escaping)
 *   - POSIX TCP HTTP/1.1 server (method, path, query decode, headers, body, respond)
 */

#include <arpa/inet.h>
#include <ctype.h>
#include <errno.h>
#include <netinet/in.h>
#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <unistd.h>

static void vb_die(const char *msg) {
    fprintf(stderr, "vrote runtime error: %s\n", msg);
    exit(1);
}

static void *vb_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) vb_die("out of memory");
    return p;
}

static void *vb_xcalloc(size_t count, size_t size) {
    void *p = calloc(count ? count : 1, size ? size : 1);
    if (!p) vb_die("out of memory");
    return p;
}

static void *vb_xrealloc(void *p, size_t n) {
    void *q = realloc(p, n ? n : 1);
    if (!q) vb_die("out of memory");
    return q;
}

static char *vb_strndup(const char *s, size_t n) {
    char *out = (char *)vb_xmalloc(n + 1);
    if (n > 0) memcpy(out, s, n);
    out[n] = '\0';
    return out;
}

static char *vb_strdup(const char *s) {
    return vb_strndup(s ? s : "", s ? strlen(s) : 0);
}

static uint64_t vb_next_pow2(uint64_t x) {
    uint64_t p = 1;
    while (p < x) p <<= 1;
    return p;
}

/* ============================================================================
 * Growing Byte Buffer (internal helper)
 * ============================================================================ */

typedef struct {
    char *data;
    size_t len;
    size_t cap;
} VroteBuf;

static void vb_buf_init(VroteBuf *b, size_t cap) {
    b->cap = cap > 0 ? cap : 64;
    b->data = (char *)vb_xmalloc(b->cap);
    b->len = 0;
    b->data[0] = '\0';
}

static void vb_buf_reserve(VroteBuf *b, size_t extra) {
    if (b->len + extra + 1 <= b->cap) return;
    size_t ncap = b->cap;
    while (ncap < b->len + extra + 1) ncap *= 2;
    b->data = (char *)vb_xrealloc(b->data, ncap);
    b->cap = ncap;
}

static void vb_buf_append_n(VroteBuf *b, const char *s, size_t n) {
    vb_buf_reserve(b, n);
    if (n > 0) memcpy(b->data + b->len, s, n);
    b->len += n;
    b->data[b->len] = '\0';
}

static void vb_buf_append(VroteBuf *b, const char *s) {
    vb_buf_append_n(b, s, strlen(s));
}

static void vb_buf_putc(VroteBuf *b, char ch) {
    vb_buf_reserve(b, 1);
    b->data[b->len++] = ch;
    b->data[b->len] = '\0';
}

/* ============================================================================
 * String Utilities & Conversions
 * ============================================================================ */

int64_t vrote_rt_str_starts_with(const char *s, const char *prefix) {
    size_t lp = strlen(prefix);
    return strncmp(s, prefix, lp) == 0 ? 1 : 0;
}

int64_t vrote_rt_str_ends_with(const char *s, const char *suffix) {
    size_t ls = strlen(s);
    size_t lsu = strlen(suffix);
    if (lsu > ls) return 0;
    return strcmp(s + (ls - lsu), suffix) == 0 ? 1 : 0;
}

int64_t vrote_rt_str_contains(const char *s, const char *sub) {
    return strstr(s, sub) != NULL ? 1 : 0;
}

char *vrote_rt_str_substr(const char *s, int64_t start, int64_t length) {
    int64_t n = (int64_t)strlen(s);
    if (start < 0) start = 0;
    if (start >= n || length <= 0) return vb_strdup("");
    if (start + length > n) length = n - start;
    return vb_strndup(s + start, (size_t)length);
}

char *vrote_rt_str_trim(const char *s) {
    size_t start = 0;
    size_t end = strlen(s);
    while (start < end && isspace((unsigned char)s[start])) start++;
    while (end > start && isspace((unsigned char)s[end - 1])) end--;
    return vb_strndup(s + start, end - start);
}

char *vrote_rt_str_to_lower(const char *s) {
    size_t n = strlen(s);
    char *out = (char *)vb_xmalloc(n + 1);
    for (size_t i = 0; i < n; i++) out[i] = (char)tolower((unsigned char)s[i]);
    out[n] = '\0';
    return out;
}

char *vrote_rt_str_to_upper(const char *s) {
    size_t n = strlen(s);
    char *out = (char *)vb_xmalloc(n + 1);
    for (size_t i = 0; i < n; i++) out[i] = (char)toupper((unsigned char)s[i]);
    out[n] = '\0';
    return out;
}

char *vrote_rt_str_replace(const char *s, const char *old_s, const char *new_s) {
    size_t lo = strlen(old_s);
    if (lo == 0) return vb_strdup(s);
    size_t ln = strlen(new_s);
    VroteBuf b;
    vb_buf_init(&b, strlen(s) + 16);
    const char *p = s;
    const char *found;
    while ((found = strstr(p, old_s)) != NULL) {
        vb_buf_append_n(&b, p, (size_t)(found - p));
        vb_buf_append_n(&b, new_s, ln);
        p = found + lo;
    }
    vb_buf_append(&b, p);
    return b.data;
}

int64_t vrote_rt_str_split_count(const char *s, const char *sep) {
    size_t ls = strlen(sep);
    if (ls == 0) return 1;
    int64_t count = 1;
    const char *p = s;
    const char *found;
    while ((found = strstr(p, sep)) != NULL) {
        count++;
        p = found + ls;
    }
    return count;
}

char *vrote_rt_str_split_get(const char *s, const char *sep, int64_t index) {
    if (index < 0) return vb_strdup("");
    size_t ls = strlen(sep);
    if (ls == 0) return index == 0 ? vb_strdup(s) : vb_strdup("");
    int64_t cur = 0;
    const char *p = s;
    for (;;) {
        const char *found = strstr(p, sep);
        if (!found) {
            return cur == index ? vb_strdup(p) : vb_strdup("");
        }
        if (cur == index) {
            return vb_strndup(p, (size_t)(found - p));
        }
        cur++;
        p = found + ls;
    }
}

char *vrote_rt_int_to_str(int64_t x) {
    char buf[32];
    snprintf(buf, sizeof(buf), "%lld", (long long)x);
    return vb_strdup(buf);
}

char *vrote_rt_float_to_str(double x) {
    char buf[64];
    snprintf(buf, sizeof(buf), "%.10g", x);
    return vb_strdup(buf);
}

char *vrote_rt_bool_to_str(int64_t x) {
    return vb_strdup(x ? "true" : "false");
}

int64_t vrote_rt_str_to_int(const char *s, int64_t fallback) {
    if (!s || *s == '\0') return fallback;
    errno = 0;
    char *end = NULL;
    long long v = strtoll(s, &end, 10);
    if (errno != 0 || end == s) return fallback;
    while (*end && isspace((unsigned char)*end)) end++;
    if (*end != '\0') return fallback;
    return (int64_t)v;
}

/* ============================================================================
 * String Hash Map: strmap (string -> string)
 * Open addressing with FNV-1a 64-bit hash & tombstone-free backward-shift delete
 * ============================================================================ */

typedef struct {
    char **keys;
    char **vals;
    uint64_t *hashes;
    int64_t len;
    int64_t cap; /* power of 2 */
} VroteStrMap;

static uint64_t vb_fnv1a(const char *s) {
    uint64_t h = 14695981039346656037ULL;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        h ^= (uint64_t)*p;
        h *= 1099511628211ULL;
    }
    return h;
}

static VroteStrMap *vb_sm_alloc(int64_t cap) {
    if (cap < 8) cap = 8;
    cap = (int64_t)vb_next_pow2((uint64_t)cap);
    VroteStrMap *m = (VroteStrMap *)vb_xmalloc(sizeof(VroteStrMap));
    m->keys = (char **)vb_xcalloc((size_t)cap, sizeof(char *));
    m->vals = (char **)vb_xcalloc((size_t)cap, sizeof(char *));
    m->hashes = (uint64_t *)vb_xcalloc((size_t)cap, sizeof(uint64_t));
    m->len = 0;
    m->cap = cap;
    return m;
}

VroteStrMap *vrote_rt_strmap_new(void) { return vb_sm_alloc(16); }

void vrote_rt_strmap_free(VroteStrMap *m) {
    if (!m) return;
    for (int64_t i = 0; i < m->cap; i++) {
        if (m->keys[i]) {
            free(m->keys[i]);
            free(m->vals[i]);
        }
    }
    free(m->keys);
    free(m->vals);
    free(m->hashes);
    free(m);
}

int64_t vrote_rt_strmap_len(VroteStrMap *m) { return m->len; }

void vrote_rt_strmap_clear(VroteStrMap *m) {
    for (int64_t i = 0; i < m->cap; i++) {
        if (m->keys[i]) {
            free(m->keys[i]);
            free(m->vals[i]);
            m->keys[i] = NULL;
            m->vals[i] = NULL;
        }
    }
    m->len = 0;
}

static void vb_sm_rehash(VroteStrMap *m, int64_t ncap) {
    char **ok = m->keys;
    char **ov = m->vals;
    uint64_t *oh = m->hashes;
    int64_t ocap = m->cap;

    m->keys = (char **)vb_xcalloc((size_t)ncap, sizeof(char *));
    m->vals = (char **)vb_xcalloc((size_t)ncap, sizeof(char *));
    m->hashes = (uint64_t *)vb_xcalloc((size_t)ncap, sizeof(uint64_t));
    m->cap = ncap;

    uint64_t mask = (uint64_t)(ncap - 1);
    for (int64_t i = 0; i < ocap; i++) {
        if (!ok[i]) continue;
        uint64_t idx = oh[i] & mask;
        while (m->keys[idx]) idx = (idx + 1) & mask;
        m->keys[idx] = ok[i];
        m->vals[idx] = ov[i];
        m->hashes[idx] = oh[i];
    }
    free(ok);
    free(ov);
    free(oh);
}

void vrote_rt_strmap_set(VroteStrMap *m, const char *key, const char *val) {
    if ((m->len + 1) * 10 >= m->cap * 7) vb_sm_rehash(m, m->cap * 2);
    uint64_t h = vb_fnv1a(key);
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = h & mask;
    while (m->keys[idx]) {
        if (m->hashes[idx] == h && strcmp(m->keys[idx], key) == 0) {
            free(m->vals[idx]);
            m->vals[idx] = vb_strdup(val);
            return;
        }
        idx = (idx + 1) & mask;
    }
    m->keys[idx] = vb_strdup(key);
    m->vals[idx] = vb_strdup(val);
    m->hashes[idx] = h;
    m->len++;
}

char *vrote_rt_strmap_get(VroteStrMap *m, const char *key, const char *fallback) {
    uint64_t h = vb_fnv1a(key);
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = h & mask;
    while (m->keys[idx]) {
        if (m->hashes[idx] == h && strcmp(m->keys[idx], key) == 0) {
            return vb_strdup(m->vals[idx]);
        }
        idx = (idx + 1) & mask;
    }
    return vb_strdup(fallback);
}

int64_t vrote_rt_strmap_has(VroteStrMap *m, const char *key) {
    uint64_t h = vb_fnv1a(key);
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = h & mask;
    while (m->keys[idx]) {
        if (m->hashes[idx] == h && strcmp(m->keys[idx], key) == 0) return 1;
        idx = (idx + 1) & mask;
    }
    return 0;
}

int64_t vrote_rt_strmap_del(VroteStrMap *m, const char *key) {
    uint64_t h = vb_fnv1a(key);
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = h & mask;
    while (m->keys[idx]) {
        if (m->hashes[idx] == h && strcmp(m->keys[idx], key) == 0) {
            free(m->keys[idx]);
            free(m->vals[idx]);
            m->len--;
            uint64_t hole = idx;
            uint64_t scan = (hole + 1) & mask;
            while (m->keys[scan]) {
                uint64_t home = m->hashes[scan] & mask;
                int should_shift = (hole < scan)
                    ? (home <= hole || home > scan)
                    : (home <= hole && home > scan);
                if (should_shift) {
                    m->keys[hole] = m->keys[scan];
                    m->vals[hole] = m->vals[scan];
                    m->hashes[hole] = m->hashes[scan];
                    hole = scan;
                }
                scan = (scan + 1) & mask;
            }
            m->keys[hole] = NULL;
            m->vals[hole] = NULL;
            m->hashes[hole] = 0;
            return 1;
        }
        idx = (idx + 1) & mask;
    }
    return 0;
}

/* ============================================================================
 * File I/O, Environment, Time, Sleep, Process & CLI Arguments
 * ============================================================================ */

char *vrote_rt_file_read(const char *path) {
    FILE *f = fopen(path, "rb");
    if (!f) return vb_strdup("");
    VroteBuf b;
    vb_buf_init(&b, 1024);
    char chunk[4096];
    size_t n;
    while ((n = fread(chunk, 1, sizeof(chunk), f)) > 0) {
        vb_buf_append_n(&b, chunk, n);
    }
    fclose(f);
    return b.data;
}

static int64_t vb_file_put(const char *path, const char *content, const char *mode) {
    FILE *f = fopen(path, mode);
    if (!f) return 0;
    size_t len = strlen(content);
    size_t written = len > 0 ? fwrite(content, 1, len, f) : 0;
    int ok = (written == len) && (fclose(f) == 0);
    return ok ? 1 : 0;
}

int64_t vrote_rt_file_write(const char *path, const char *content) {
    return vb_file_put(path, content, "wb");
}

int64_t vrote_rt_file_append(const char *path, const char *content) {
    return vb_file_put(path, content, "ab");
}

int64_t vrote_rt_file_exists(const char *path) {
    struct stat st;
    return stat(path, &st) == 0 ? 1 : 0;
}

int64_t vrote_rt_file_delete(const char *path) {
    return remove(path) == 0 ? 1 : 0;
}

char *vrote_rt_env_get(const char *name, const char *fallback) {
    const char *v = getenv(name);
    return vb_strdup(v ? v : fallback);
}

int64_t vrote_rt_now_ms(void) {
    struct timeval tv;
    gettimeofday(&tv, NULL);
    return (int64_t)tv.tv_sec * 1000LL + (int64_t)(tv.tv_usec / 1000);
}

void vrote_rt_sleep_ms(int64_t ms) {
    if (ms <= 0) return;
    usleep((useconds_t)(ms * 1000));
}

void vrote_rt_exit_code(int64_t code) {
    exit((int)code);
}

static int vb_argc = 0;
static char **vb_argv = NULL;

void vrote_rt_set_args(int32_t argc, char **argv) {
    vb_argc = argc;
    vb_argv = argv;
}

int64_t vrote_rt_args_len(void) {
    return (int64_t)vb_argc;
}

char *vrote_rt_args_get(int64_t i) {
    if (i < 0 || i >= vb_argc || !vb_argv) return vb_strdup("");
    return vb_strdup(vb_argv[i]);
}

/* ============================================================================
 * JSON Builder & Recursive-Descent Parser
 * ============================================================================ */

enum {
    VJSON_NULL = 0,
    VJSON_BOOL = 1,
    VJSON_INT = 2,
    VJSON_FLOAT = 3,
    VJSON_STR = 4,
    VJSON_ARR = 5,
    VJSON_OBJ = 6
};

typedef struct VroteJSON {
    int type;
    int owned;
    int64_t ival;
    double fval;
    char *sval;
    /* array / object storage */
    char **keys;
    struct VroteJSON **items;
    size_t len;
    size_t cap;
} VroteJSON;

static VroteJSON *vb_json_new(int type) {
    VroteJSON *j = (VroteJSON *)vb_xcalloc(1, sizeof(VroteJSON));
    j->type = type;
    j->owned = 1;
    return j;
}

static void vb_json_free_recursive(VroteJSON *j) {
    if (!j) return;
    if (j->type == VJSON_STR) {
        free(j->sval);
    } else if (j->type == VJSON_ARR || j->type == VJSON_OBJ) {
        for (size_t i = 0; i < j->len; i++) {
            if (j->keys && j->keys[i]) free(j->keys[i]);
            vb_json_free_recursive(j->items[i]);
        }
        free(j->keys);
        free(j->items);
    }
    free(j);
}

void vrote_rt_json_free(VroteJSON *j) {
    if (!j || !j->owned) return;
    vb_json_free_recursive(j);
}

VroteJSON *vrote_rt_json_obj(void) { return vb_json_new(VJSON_OBJ); }
VroteJSON *vrote_rt_json_arr(void) { return vb_json_new(VJSON_ARR); }

int64_t vrote_rt_json_ok(VroteJSON *j) { return j != NULL ? 1 : 0; }

char *vrote_rt_json_type(VroteJSON *j) {
    if (!j) return vb_strdup("null");
    switch (j->type) {
    case VJSON_BOOL: return vb_strdup("bool");
    case VJSON_INT:
    case VJSON_FLOAT: return vb_strdup("number");
    case VJSON_STR: return vb_strdup("string");
    case VJSON_ARR: return vb_strdup("array");
    case VJSON_OBJ: return vb_strdup("object");
    default: return vb_strdup("null");
    }
}

static void vb_json_obj_put(VroteJSON *obj, const char *key, VroteJSON *val) {
    if (!obj || obj->type != VJSON_OBJ) vb_die("json_set requires a JSON object");
    val->owned = 0;
    for (size_t i = 0; i < obj->len; i++) {
        if (strcmp(obj->keys[i], key) == 0) {
            vb_json_free_recursive(obj->items[i]);
            obj->items[i] = val;
            return;
        }
    }
    if (obj->len == obj->cap) {
        size_t ncap = obj->cap ? obj->cap * 2 : 8;
        obj->keys = (char **)vb_xrealloc(obj->keys, ncap * sizeof(char *));
        obj->items = (VroteJSON **)vb_xrealloc(obj->items, ncap * sizeof(VroteJSON *));
        obj->cap = ncap;
    }
    obj->keys[obj->len] = vb_strdup(key);
    obj->items[obj->len] = val;
    obj->len++;
}

static void vb_json_arr_put(VroteJSON *arr, VroteJSON *val) {
    if (!arr || arr->type != VJSON_ARR) vb_die("json_push requires a JSON array");
    val->owned = 0;
    if (arr->len == arr->cap) {
        size_t ncap = arr->cap ? arr->cap * 2 : 8;
        arr->items = (VroteJSON **)vb_xrealloc(arr->items, ncap * sizeof(VroteJSON *));
        arr->cap = ncap;
    }
    arr->items[arr->len++] = val;
}

void vrote_rt_json_set(VroteJSON *o, const char *k, VroteJSON *v) { vb_json_obj_put(o, k, v); }
void vrote_rt_json_set_null(VroteJSON *o, const char *k) { vb_json_obj_put(o, k, vb_json_new(VJSON_NULL)); }
void vrote_rt_json_set_bool(VroteJSON *o, const char *k, int64_t x) {
    VroteJSON *v = vb_json_new(VJSON_BOOL);
    v->ival = x ? 1 : 0;
    vb_json_obj_put(o, k, v);
}
void vrote_rt_json_set_int(VroteJSON *o, const char *k, int64_t x) {
    VroteJSON *v = vb_json_new(VJSON_INT);
    v->ival = x;
    v->fval = (double)x;
    vb_json_obj_put(o, k, v);
}
void vrote_rt_json_set_float(VroteJSON *o, const char *k, double x) {
    VroteJSON *v = vb_json_new(VJSON_FLOAT);
    v->fval = x;
    v->ival = (int64_t)x;
    vb_json_obj_put(o, k, v);
}
void vrote_rt_json_set_str(VroteJSON *o, const char *k, const char *s) {
    VroteJSON *v = vb_json_new(VJSON_STR);
    v->sval = vb_strdup(s);
    vb_json_obj_put(o, k, v);
}

void vrote_rt_json_push(VroteJSON *a, VroteJSON *v) { vb_json_arr_put(a, v); }
void vrote_rt_json_push_bool(VroteJSON *a, int64_t x) {
    VroteJSON *v = vb_json_new(VJSON_BOOL);
    v->ival = x ? 1 : 0;
    vb_json_arr_put(a, v);
}
void vrote_rt_json_push_int(VroteJSON *a, int64_t x) {
    VroteJSON *v = vb_json_new(VJSON_INT);
    v->ival = x;
    v->fval = (double)x;
    vb_json_arr_put(a, v);
}
void vrote_rt_json_push_float(VroteJSON *a, double x) {
    VroteJSON *v = vb_json_new(VJSON_FLOAT);
    v->fval = x;
    v->ival = (int64_t)x;
    vb_json_arr_put(a, v);
}
void vrote_rt_json_push_str(VroteJSON *a, const char *s) {
    VroteJSON *v = vb_json_new(VJSON_STR);
    v->sval = vb_strdup(s);
    vb_json_arr_put(a, v);
}

static void vb_json_escape(VroteBuf *b, const char *s) {
    vb_buf_putc(b, '"');
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        switch (*p) {
        case '"':  vb_buf_append(b, "\\\""); break;
        case '\\': vb_buf_append(b, "\\\\"); break;
        case '\b': vb_buf_append(b, "\\b"); break;
        case '\f': vb_buf_append(b, "\\f"); break;
        case '\n': vb_buf_append(b, "\\n"); break;
        case '\r': vb_buf_append(b, "\\r"); break;
        case '\t': vb_buf_append(b, "\\t"); break;
        default:
            if (*p < 0x20) {
                char hex[8];
                snprintf(hex, sizeof(hex), "\\u%04x", *p);
                vb_buf_append(b, hex);
            } else {
                vb_buf_putc(b, (char)*p);
            }
        }
    }
    vb_buf_putc(b, '"');
}

static void vb_json_write(VroteBuf *b, const VroteJSON *j) {
    if (!j || j->type == VJSON_NULL) {
        vb_buf_append(b, "null");
        return;
    }
    char num[64];
    switch (j->type) {
    case VJSON_BOOL:
        vb_buf_append(b, j->ival ? "true" : "false");
        break;
    case VJSON_INT:
        snprintf(num, sizeof(num), "%lld", (long long)j->ival);
        vb_buf_append(b, num);
        break;
    case VJSON_FLOAT:
        snprintf(num, sizeof(num), "%.10g", j->fval);
        vb_buf_append(b, num);
        break;
    case VJSON_STR:
        vb_json_escape(b, j->sval ? j->sval : "");
        break;
    case VJSON_ARR:
        vb_buf_putc(b, '[');
        for (size_t i = 0; i < j->len; i++) {
            if (i > 0) vb_buf_putc(b, ',');
            vb_json_write(b, j->items[i]);
        }
        vb_buf_putc(b, ']');
        break;
    case VJSON_OBJ:
        vb_buf_putc(b, '{');
        for (size_t i = 0; i < j->len; i++) {
            if (i > 0) vb_buf_putc(b, ',');
            vb_json_escape(b, j->keys[i]);
            vb_buf_putc(b, ':');
            vb_json_write(b, j->items[i]);
        }
        vb_buf_putc(b, '}');
        break;
    }
}

char *vrote_rt_json_stringify(VroteJSON *j) {
    VroteBuf b;
    vb_buf_init(&b, 128);
    vb_json_write(&b, j);
    return b.data;
}

static VroteJSON *vb_json_find(VroteJSON *obj, const char *key) {
    if (!obj || obj->type != VJSON_OBJ) return NULL;
    for (size_t i = 0; i < obj->len; i++) {
        if (strcmp(obj->keys[i], key) == 0) return obj->items[i];
    }
    return NULL;
}

int64_t vrote_rt_json_has(VroteJSON *o, const char *k) { return vb_json_find(o, k) != NULL ? 1 : 0; }
int64_t vrote_rt_json_len(VroteJSON *j) {
    if (!j || (j->type != VJSON_ARR && j->type != VJSON_OBJ)) return 0;
    return (int64_t)j->len;
}
VroteJSON *vrote_rt_json_get(VroteJSON *o, const char *k) { return vb_json_find(o, k); }
VroteJSON *vrote_rt_json_at(VroteJSON *a, int64_t i) {
    if (!a || a->type != VJSON_ARR || i < 0 || (size_t)i >= a->len) return NULL;
    return a->items[i];
}

char *vrote_rt_json_as_str(VroteJSON *j) {
    return (j && j->type == VJSON_STR) ? vb_strdup(j->sval) : vb_strdup("");
}
int64_t vrote_rt_json_as_int(VroteJSON *j) {
    if (!j) return 0;
    if (j->type == VJSON_INT || j->type == VJSON_BOOL) return j->ival;
    if (j->type == VJSON_FLOAT) return (int64_t)j->fval;
    return 0;
}
double vrote_rt_json_as_float(VroteJSON *j) {
    if (!j) return 0.0;
    if (j->type == VJSON_FLOAT) return j->fval;
    if (j->type == VJSON_INT || j->type == VJSON_BOOL) return (double)j->ival;
    return 0.0;
}
int64_t vrote_rt_json_as_bool(VroteJSON *j) {
    return (j && j->type == VJSON_BOOL && j->ival) ? 1 : 0;
}

char *vrote_rt_json_get_str(VroteJSON *o, const char *k, const char *fb) {
    VroteJSON *v = vb_json_find(o, k);
    return (v && v->type == VJSON_STR) ? vb_strdup(v->sval) : vb_strdup(fb);
}
int64_t vrote_rt_json_get_int(VroteJSON *o, const char *k, int64_t fb) {
    VroteJSON *v = vb_json_find(o, k);
    if (!v) return fb;
    if (v->type == VJSON_INT) return v->ival;
    if (v->type == VJSON_FLOAT) return (int64_t)v->fval;
    return fb;
}
double vrote_rt_json_get_float(VroteJSON *o, const char *k, double fb) {
    VroteJSON *v = vb_json_find(o, k);
    if (!v) return fb;
    if (v->type == VJSON_FLOAT) return v->fval;
    if (v->type == VJSON_INT) return (double)v->ival;
    return fb;
}
int64_t vrote_rt_json_get_bool(VroteJSON *o, const char *k, int64_t fb) {
    VroteJSON *v = vb_json_find(o, k);
    return (v && v->type == VJSON_BOOL) ? v->ival : (fb ? 1 : 0);
}

/* Recursive-descent JSON parser */
typedef struct {
    const char *p;
} VJsonParser;

static void vb_jp_ws(VJsonParser *jp) {
    while (*jp->p == ' ' || *jp->p == '\t' || *jp->p == '\r' || *jp->p == '\n') jp->p++;
}

static char *vb_jp_str(VJsonParser *jp) {
    if (*jp->p != '"') return NULL;
    jp->p++;
    VroteBuf b;
    vb_buf_init(&b, 32);
    while (*jp->p && *jp->p != '"') {
        if (*jp->p == '\\') {
            jp->p++;
            switch (*jp->p) {
            case '"':  vb_buf_putc(&b, '"'); break;
            case '\\': vb_buf_putc(&b, '\\'); break;
            case '/':  vb_buf_putc(&b, '/'); break;
            case 'b':  vb_buf_putc(&b, '\b'); break;
            case 'f':  vb_buf_putc(&b, '\f'); break;
            case 'n':  vb_buf_putc(&b, '\n'); break;
            case 'r':  vb_buf_putc(&b, '\r'); break;
            case 't':  vb_buf_putc(&b, '\t'); break;
            case 'u': {
                unsigned code = 0;
                for (int i = 0; i < 4; i++) {
                    jp->p++;
                    int c = *jp->p;
                    code <<= 4;
                    if (c >= '0' && c <= '9') code |= (unsigned)(c - '0');
                    else if (c >= 'a' && c <= 'f') code |= (unsigned)(c - 'a' + 10);
                    else if (c >= 'A' && c <= 'F') code |= (unsigned)(c - 'A' + 10);
                    else { free(b.data); return NULL; }
                }
                if (code < 0x80) vb_buf_putc(&b, (char)code);
                else if (code < 0x800) {
                    vb_buf_putc(&b, (char)(0xC0 | (code >> 6)));
                    vb_buf_putc(&b, (char)(0x80 | (code & 0x3F)));
                } else {
                    vb_buf_putc(&b, (char)(0xE0 | (code >> 12)));
                    vb_buf_putc(&b, (char)(0x80 | ((code >> 6) & 0x3F)));
                    vb_buf_putc(&b, (char)(0x80 | (code & 0x3F)));
                }
                break;
            }
            default:
                free(b.data);
                return NULL;
            }
            jp->p++;
        } else {
            vb_buf_putc(&b, *jp->p++);
        }
    }
    if (*jp->p != '"') {
        free(b.data);
        return NULL;
    }
    jp->p++;
    return b.data;
}

static VroteJSON *vb_jp_val(VJsonParser *jp, int depth) {
    if (depth > 256) return NULL;
    vb_jp_ws(jp);
    char c = *jp->p;
    if (c == 'n' && strncmp(jp->p, "null", 4) == 0) {
        jp->p += 4;
        return vb_json_new(VJSON_NULL);
    }
    if (c == 't' && strncmp(jp->p, "true", 4) == 0) {
        jp->p += 4;
        VroteJSON *v = vb_json_new(VJSON_BOOL);
        v->ival = 1;
        return v;
    }
    if (c == 'f' && strncmp(jp->p, "false", 5) == 0) {
        jp->p += 5;
        VroteJSON *v = vb_json_new(VJSON_BOOL);
        v->ival = 0;
        return v;
    }
    if (c == '"') {
        char *s = vb_jp_str(jp);
        if (!s) return NULL;
        VroteJSON *v = vb_json_new(VJSON_STR);
        v->sval = s;
        return v;
    }
    if (c == '-' || (c >= '0' && c <= '9')) {
        const char *start = jp->p;
        int is_float = 0;
        if (*jp->p == '-') jp->p++;
        while (*jp->p >= '0' && *jp->p <= '9') jp->p++;
        if (*jp->p == '.') {
            is_float = 1;
            jp->p++;
            while (*jp->p >= '0' && *jp->p <= '9') jp->p++;
        }
        if (*jp->p == 'e' || *jp->p == 'E') {
            is_float = 1;
            jp->p++;
            if (*jp->p == '+' || *jp->p == '-') jp->p++;
            while (*jp->p >= '0' && *jp->p <= '9') jp->p++;
        }
        char *num = vb_strndup(start, (size_t)(jp->p - start));
        VroteJSON *v = vb_json_new(is_float ? VJSON_FLOAT : VJSON_INT);
        if (is_float) {
            v->fval = strtod(num, NULL);
            v->ival = (int64_t)v->fval;
        } else {
            v->ival = (int64_t)strtoll(num, NULL, 10);
            v->fval = (double)v->ival;
        }
        free(num);
        return v;
    }
    if (c == '[') {
        jp->p++;
        VroteJSON *arr = vb_json_new(VJSON_ARR);
        vb_jp_ws(jp);
        if (*jp->p == ']') {
            jp->p++;
            return arr;
        }
        for (;;) {
            VroteJSON *item = vb_jp_val(jp, depth + 1);
            if (!item) { vb_json_free_recursive(arr); return NULL; }
            vb_json_arr_put(arr, item);
            vb_jp_ws(jp);
            if (*jp->p == ',') { jp->p++; continue; }
            if (*jp->p == ']') { jp->p++; return arr; }
            vb_json_free_recursive(arr);
            return NULL;
        }
    }
    if (c == '{') {
        jp->p++;
        VroteJSON *obj = vb_json_new(VJSON_OBJ);
        vb_jp_ws(jp);
        if (*jp->p == '}') {
            jp->p++;
            return obj;
        }
        for (;;) {
            vb_jp_ws(jp);
            char *key = vb_jp_str(jp);
            if (!key) { vb_json_free_recursive(obj); return NULL; }
            vb_jp_ws(jp);
            if (*jp->p != ':') { free(key); vb_json_free_recursive(obj); return NULL; }
            jp->p++;
            VroteJSON *val = vb_jp_val(jp, depth + 1);
            if (!val) { free(key); vb_json_free_recursive(obj); return NULL; }
            vb_json_obj_put(obj, key, val);
            free(key);
            vb_jp_ws(jp);
            if (*jp->p == ',') { jp->p++; continue; }
            if (*jp->p == '}') { jp->p++; return obj; }
            vb_json_free_recursive(obj);
            return NULL;
        }
    }
    return NULL;
}

VroteJSON *vrote_rt_json_parse(const char *s) {
    if (!s) return NULL;
    VJsonParser jp = {s};
    VroteJSON *v = vb_jp_val(&jp, 0);
    if (!v) return NULL;
    vb_jp_ws(&jp);
    if (*jp.p != '\0') {
        vb_json_free_recursive(v);
        return NULL;
    }
    return v;
}

/* ============================================================================
 * POSIX HTTP/1.1 Server (http_server / http_req)
 * ============================================================================ */

#define VROTE_HTTP_MAX_BODY (16 * 1024 * 1024)

typedef struct {
    int fd;
    int port;
} VroteHTTPServer;

typedef struct {
    int client_fd;
    int responded;
    int64_t start_ms;
    char *method;
    char *path;
    char *raw_query;
    char *body;
    VroteStrMap *headers;      /* lowercased request header names */
    VroteStrMap *resp_headers; /* custom response headers */
    VroteStrMap *params;       /* extracted router path parameters (:id) */
} VroteHTTPReq;

static int vb_hex_val(int c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

static char *vb_url_decode(const char *s, size_t n) {
    VroteBuf b;
    vb_buf_init(&b, n + 1);
    for (size_t i = 0; i < n; i++) {
        if (s[i] == '+') {
            vb_buf_putc(&b, ' ');
        } else if (s[i] == '%' && i + 2 < n) {
            int hi = vb_hex_val((unsigned char)s[i + 1]);
            int lo = vb_hex_val((unsigned char)s[i + 2]);
            if (hi >= 0 && lo >= 0) {
                vb_buf_putc(&b, (char)((hi << 4) | lo));
                i += 2;
            } else {
                vb_buf_putc(&b, s[i]);
            }
        } else {
            vb_buf_putc(&b, s[i]);
        }
    }
    return b.data;
}

static int vb_send_all(int fd, const char *buf, size_t len) {
    size_t sent = 0;
    while (sent < len) {
        ssize_t n = send(fd, buf + sent, len - sent, 0);
        if (n < 0) {
            if (errno == EINTR) continue;
            return -1;
        }
        sent += (size_t)n;
    }
    return 0;
}

VroteHTTPServer *vrote_rt_http_listen(int64_t port) {
    signal(SIGPIPE, SIG_IGN);
    int fd = socket(AF_INET, SOCK_STREAM, 0);
    if (fd < 0) vb_die("http_listen: socket() failed");

    int opt = 1;
    setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt));

    struct sockaddr_in addr;
    memset(&addr, 0, sizeof(addr));
    addr.sin_family = AF_INET;
    addr.sin_addr.s_addr = htonl(INADDR_ANY);
    addr.sin_port = htons((uint16_t)port);

    if (bind(fd, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
        close(fd);
        vb_die("http_listen: bind() failed");
    }
    if (listen(fd, 128) < 0) {
        close(fd);
        vb_die("http_listen: listen() failed");
    }

    socklen_t alen = sizeof(addr);
    int actual_port = (int)port;
    if (getsockname(fd, (struct sockaddr *)&addr, &alen) == 0) {
        actual_port = ntohs(addr.sin_port);
    }

    VroteHTTPServer *srv = (VroteHTTPServer *)vb_xmalloc(sizeof(VroteHTTPServer));
    srv->fd = fd;
    srv->port = actual_port;
    return srv;
}

int64_t vrote_rt_http_port(VroteHTTPServer *srv) {
    return srv ? (int64_t)srv->port : 0;
}

void vrote_rt_http_close(VroteHTTPServer *srv) {
    if (!srv) return;
    if (srv->fd >= 0) close(srv->fd);
    free(srv);
}

static VroteHTTPReq *vb_read_http_req(int cfd) {
    struct timeval tv;
    tv.tv_sec = 30;
    tv.tv_usec = 0;
    setsockopt(cfd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));

    VroteBuf raw;
    vb_buf_init(&raw, 4096);
    char chunk[4096];
    char *header_end = NULL;

    while (!header_end) {
        ssize_t n = recv(cfd, chunk, sizeof(chunk), 0);
        if (n <= 0) break;
        vb_buf_append_n(&raw, chunk, (size_t)n);
        header_end = strstr(raw.data, "\r\n\r\n");
        if (raw.len > 65536 && !header_end) break;
    }
    if (!header_end) {
        free(raw.data);
        close(cfd);
        return NULL;
    }

    VroteHTTPReq *req = (VroteHTTPReq *)vb_xcalloc(1, sizeof(VroteHTTPReq));
    req->client_fd = cfd;
    req->start_ms = vrote_rt_now_ms();
    req->headers = vb_sm_alloc(16);
    req->resp_headers = NULL;

    size_t header_bytes = (size_t)(header_end - raw.data);
    char *head_copy = vb_strndup(raw.data, header_bytes);
    char *body_start = header_end + 4;
    size_t body_have = raw.len - (header_bytes + 4);

    /* Parse request line: METHOD TARGET HTTP/1.x */
    char *line_end = strstr(head_copy, "\r\n");
    char *req_line = head_copy;
    if (line_end) *line_end = '\0';

    char *sp1 = strchr(req_line, ' ');
    char *sp2 = sp1 ? strchr(sp1 + 1, ' ') : NULL;
    if (sp1 && sp2) {
        req->method = vb_strndup(req_line, (size_t)(sp1 - req_line));
        char *target = vb_strndup(sp1 + 1, (size_t)(sp2 - (sp1 + 1)));
        char *q = strchr(target, '?');
        if (q) {
            req->path = vb_strndup(target, (size_t)(q - target));
            req->raw_query = vb_strdup(q + 1);
        } else {
            req->path = vb_strdup(target);
            req->raw_query = vb_strdup("");
        }
        free(target);
    } else {
        req->method = vb_strdup("GET");
        req->path = vb_strdup("/");
        req->raw_query = vb_strdup("");
    }

    /* Parse headers */
    if (line_end) {
        char *p = line_end + 2;
        while (*p) {
            char *next = strstr(p, "\r\n");
            if (next) *next = '\0';
            char *colon = strchr(p, ':');
            if (colon) {
                char *kraw = vb_strndup(p, (size_t)(colon - p));
                char *klow = vrote_rt_str_to_lower(kraw);
                free(kraw);
                char *vstart = colon + 1;
                while (*vstart == ' ' || *vstart == '\t') vstart++;
                vrote_rt_strmap_set(req->headers, klow, vstart);
                free(klow);
            }
            if (!next) break;
            p = next + 2;
        }
    }
    free(head_copy);

    /* Read remaining body bytes if Content-Length is specified */
    char *cl_str = vrote_rt_strmap_get(req->headers, "content-length", "0");
    int64_t content_len = vrote_rt_str_to_int(cl_str, 0);
    free(cl_str);
    if (content_len < 0) content_len = 0;
    if (content_len > VROTE_HTTP_MAX_BODY) content_len = VROTE_HTTP_MAX_BODY;

    VroteBuf body;
    vb_buf_init(&body, (size_t)content_len + 1);
    if (body_have > 0) {
        size_t take = body_have > (size_t)content_len && content_len > 0 ? (size_t)content_len : body_have;
        vb_buf_append_n(&body, body_start, take);
    }
    while ((int64_t)body.len < content_len) {
        size_t rem = (size_t)content_len - body.len;
        size_t ask = rem > sizeof(chunk) ? sizeof(chunk) : rem;
        ssize_t n = recv(cfd, chunk, ask, 0);
        if (n <= 0) break;
        vb_buf_append_n(&body, chunk, (size_t)n);
    }
    req->body = body.data;
    free(raw.data);
    return req;
}

VroteHTTPReq *vrote_rt_http_accept(VroteHTTPServer *srv) {
    fflush(stdout);
    for (;;) {
        int cfd = accept(srv->fd, NULL, NULL);
        if (cfd < 0) {
            if (errno == EINTR) continue;
            vb_die("http_accept: accept() failed");
        }
        VroteHTTPReq *req = vb_read_http_req(cfd);
        if (req) return req;
    }
}

void vrote_rt_http_set_header(VroteHTTPReq *req, const char *name, const char *val) {
    if (!req) return;
    if (!req->resp_headers) req->resp_headers = vb_sm_alloc(8);
    vrote_rt_strmap_set(req->resp_headers, name, val);
}

void vrote_rt_http_enable_cors(VroteHTTPReq *req) {
    vrote_rt_http_set_header(req, "Access-Control-Allow-Origin", "*");
    vrote_rt_http_set_header(req, "Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS");
    vrote_rt_http_set_header(req, "Access-Control-Allow-Headers", "Content-Type, Authorization");
}

int64_t vrote_rt_http_elapsed_ms(VroteHTTPReq *req) {
    if (!req) return 0;
    return vrote_rt_now_ms() - req->start_ms;
}

typedef void (*VroteHTTPHandler)(VroteHTTPReq *);

typedef struct {
    int *fds;
    int cap;
    int head;
    int tail;
    int count;
    int stop;
    pthread_mutex_t mu;
    pthread_cond_t not_empty;
    pthread_cond_t not_full;
    VroteHTTPHandler handler;
} VroteWorkerPool;

void vrote_rt_http_req_free(VroteHTTPReq *req);

static void *vb_worker_main(void *arg) {
    VroteWorkerPool *pool = (VroteWorkerPool *)arg;
    for (;;) {
        pthread_mutex_lock(&pool->mu);
        while (pool->count == 0 && !pool->stop) {
            pthread_cond_wait(&pool->not_empty, &pool->mu);
        }
        if (pool->count == 0 && pool->stop) {
            pthread_mutex_unlock(&pool->mu);
            break;
        }
        int cfd = pool->fds[pool->head];
        pool->head = (pool->head + 1) % pool->cap;
        pool->count--;
        pthread_cond_signal(&pool->not_full);
        pthread_mutex_unlock(&pool->mu);

        VroteHTTPReq *req = vb_read_http_req(cfd);
        if (req) {
            pool->handler(req);
            vrote_rt_http_req_free(req);
        }
    }
    return NULL;
}

void vrote_rt_http_serve_n(VroteHTTPServer *srv, int64_t workers, int64_t max_reqs, VroteHTTPHandler handler) {
    fflush(stdout);
    if (workers < 1) workers = 1;
    if (workers > 64) workers = 64;

    int qcap = (int)(workers * 8);
    if (qcap < 64) qcap = 64;

    VroteWorkerPool pool;
    pool.fds = (int *)vb_xmalloc((size_t)qcap * sizeof(int));
    pool.cap = qcap;
    pool.head = 0;
    pool.tail = 0;
    pool.count = 0;
    pool.stop = 0;
    pool.handler = handler;
    pthread_mutex_init(&pool.mu, NULL);
    pthread_cond_init(&pool.not_empty, NULL);
    pthread_cond_init(&pool.not_full, NULL);

    pthread_t *threads = (pthread_t *)vb_xmalloc((size_t)workers * sizeof(pthread_t));
    for (int64_t i = 0; i < workers; i++) {
        if (pthread_create(&threads[i], NULL, vb_worker_main, &pool) != 0) {
            vb_die("http_serve: pthread_create failed");
        }
    }

    int64_t accepted = 0;
    while (max_reqs <= 0 || accepted < max_reqs) {
        int cfd = accept(srv->fd, NULL, NULL);
        if (cfd < 0) {
            if (errno == EINTR) continue;
            break;
        }
        accepted++;
        pthread_mutex_lock(&pool.mu);
        while (pool.count == pool.cap && !pool.stop) {
            pthread_cond_wait(&pool.not_full, &pool.mu);
        }
        pool.fds[pool.tail] = cfd;
        pool.tail = (pool.tail + 1) % pool.cap;
        pool.count++;
        pthread_cond_signal(&pool.not_empty);
        pthread_mutex_unlock(&pool.mu);
    }

    pthread_mutex_lock(&pool.mu);
    pool.stop = 1;
    pthread_cond_broadcast(&pool.not_empty);
    pthread_mutex_unlock(&pool.mu);

    for (int64_t i = 0; i < workers; i++) {
        pthread_join(threads[i], NULL);
    }

    free(threads);
    free(pool.fds);
    pthread_cond_destroy(&pool.not_empty);
    pthread_cond_destroy(&pool.not_full);
    pthread_mutex_destroy(&pool.mu);
}

void vrote_rt_http_serve(VroteHTTPServer *srv, int64_t workers, VroteHTTPHandler handler) {
    vrote_rt_http_serve_n(srv, workers, 0, handler);
}

char *vrote_rt_http_method(VroteHTTPReq *req) { return vb_strdup(req->method); }
char *vrote_rt_http_path(VroteHTTPReq *req) { return vb_strdup(req->path); }
char *vrote_rt_http_body(VroteHTTPReq *req) { return vb_strdup(req->body); }

char *vrote_rt_http_header(VroteHTTPReq *req, const char *name) {
    char *low = vrote_rt_str_to_lower(name);
    char *val = vrote_rt_strmap_get(req->headers, low, "");
    free(low);
    return val;
}

char *vrote_rt_http_query(VroteHTTPReq *req, const char *key) {
    const char *p = req->raw_query;
    while (*p) {
        const char *amp = strchr(p, '&');
        size_t plen = amp ? (size_t)(amp - p) : strlen(p);
        const char *eq = (const char *)memchr(p, '=', plen);
        if (eq) {
            char *k = vb_url_decode(p, (size_t)(eq - p));
            if (strcmp(k, key) == 0) {
                free(k);
                return vb_url_decode(eq + 1, plen - (size_t)(eq - p) - 1);
            }
            free(k);
        }
        if (!amp) break;
        p = amp + 1;
    }
    return vb_strdup("");
}

static const char *vb_status_text(int64_t code) {
    switch (code) {
    case 200: return "OK";
    case 201: return "Created";
    case 204: return "No Content";
    case 400: return "Bad Request";
    case 401: return "Unauthorized";
    case 403: return "Forbidden";
    case 404: return "Not Found";
    case 405: return "Method Not Allowed";
    case 409: return "Conflict";
    case 500: return "Internal Server Error";
    default:  return "OK";
    }
}

void vrote_rt_http_respond(VroteHTTPReq *req, int64_t status, const char *content_type, const char *body) {
    if (!req || req->responded) return;
    size_t blen = strlen(body);
    VroteBuf hdr;
    vb_buf_init(&hdr, 256);

    char top[256];
    snprintf(top, sizeof(top),
        "HTTP/1.1 %lld %s\r\n"
        "Content-Type: %s\r\n"
        "Content-Length: %zu\r\n"
        "Connection: close\r\n",
        (long long)status, vb_status_text(status), content_type, blen);
    vb_buf_append(&hdr, top);

    if (req->resp_headers) {
        for (int64_t i = 0; i < req->resp_headers->cap; i++) {
            if (!req->resp_headers->keys[i]) continue;
            vb_buf_append(&hdr, req->resp_headers->keys[i]);
            vb_buf_append(&hdr, ": ");
            vb_buf_append(&hdr, req->resp_headers->vals[i]);
            vb_buf_append(&hdr, "\r\n");
        }
    }
    vb_buf_append(&hdr, "\r\n");

    vb_send_all(req->client_fd, hdr.data, hdr.len);
    if (blen > 0) vb_send_all(req->client_fd, body, blen);
    free(hdr.data);

    close(req->client_fd);
    req->client_fd = -1;
    req->responded = 1;
}

void vrote_rt_http_respond_json(VroteHTTPReq *req, int64_t status, const char *body) {
    vrote_rt_http_respond(req, status, "application/json", body);
}

void vrote_rt_http_respond_text(VroteHTTPReq *req, int64_t status, const char *body) {
    vrote_rt_http_respond(req, status, "text/plain; charset=utf-8", body);
}

void vrote_rt_http_respond_html(VroteHTTPReq *req, int64_t status, const char *body) {
    vrote_rt_http_respond(req, status, "text/html; charset=utf-8", body);
}

void vrote_rt_http_redirect(VroteHTTPReq *req, const char *url, int64_t status) {
    if (!req) return;
    if (status < 300 || status >= 400) status = 302;
    vrote_rt_http_set_header(req, "Location", url);
    vrote_rt_http_respond(req, status, "text/plain; charset=utf-8", "");
}

char *vrote_rt_http_param(VroteHTTPReq *req, const char *name) {
    if (!req || !req->params) return vb_strdup("");
    return vrote_rt_strmap_get(req->params, name, "");
}

int vrote_rt_http_hijack_fd(VroteHTTPReq *req) {
    if (!req || req->client_fd < 0) return -1;
    int fd = req->client_fd;
    req->client_fd = -1;
    req->responded = 1;
    return fd;
}

char *vrote_rt_http_client_ip(VroteHTTPReq *req) {
    if (!req) return vb_strdup("");
    char *xff = vrote_rt_http_header(req, "x-forwarded-for");
    if (xff[0] != '\0') {
        char *comma = strchr(xff, ',');
        if (comma) *comma = '\0';
        char *trimmed = vrote_rt_str_trim(xff);
        free(xff);
        return trimmed;
    }
    free(xff);
    if (req->client_fd < 0) return vb_strdup("");
    struct sockaddr_storage ss;
    socklen_t len = sizeof(ss);
    if (getpeername(req->client_fd, (struct sockaddr *)&ss, &len) != 0) return vb_strdup("");
    char buf[INET6_ADDRSTRLEN] = "";
    if (ss.ss_family == AF_INET) {
        inet_ntop(AF_INET, &((struct sockaddr_in *)&ss)->sin_addr, buf, sizeof(buf));
    } else if (ss.ss_family == AF_INET6) {
        inet_ntop(AF_INET6, &((struct sockaddr_in6 *)&ss)->sin6_addr, buf, sizeof(buf));
    }
    return vb_strdup(buf);
}

typedef struct VroteStrVec VroteStrVec;
extern VroteStrVec *vrote_rt_strvec_new(void);
extern void vrote_rt_strvec_push(VroteStrVec *v, const char *s);

VroteStrVec *vrote_rt_strmap_keys(VroteStrMap *m) {
    VroteStrVec *keys = vrote_rt_strvec_new();
    if (!m) return keys;
    for (int64_t i = 0; i < m->cap; i++) {
        if (m->keys[i]) vrote_rt_strvec_push(keys, m->keys[i]);
    }
    return keys;
}

VroteStrVec *vrote_rt_json_keys(VroteJSON *j) {
    VroteStrVec *keys = vrote_rt_strvec_new();
    if (!j || j->type != VJSON_OBJ) return keys;
    for (size_t i = 0; i < j->len; i++) {
        vrote_rt_strvec_push(keys, j->keys[i]);
    }
    return keys;
}

char *vrote_rt_http_form(VroteHTTPReq *req, const char *key) {
    if (!req || !req->body) return vb_strdup("");
    const char *p = req->body;
    while (*p) {
        const char *amp = strchr(p, '&');
        size_t plen = amp ? (size_t)(amp - p) : strlen(p);
        const char *eq = (const char *)memchr(p, '=', plen);
        if (eq) {
            char *k = vb_url_decode(p, (size_t)(eq - p));
            if (strcmp(k, key) == 0) {
                free(k);
                return vb_url_decode(eq + 1, plen - (size_t)(eq - p) - 1);
            }
            free(k);
        }
        if (!amp) break;
        p = amp + 1;
    }
    return vb_strdup("");
}

void vrote_rt_http_req_free(VroteHTTPReq *req) {
    if (!req) return;
    if (req->client_fd >= 0) close(req->client_fd);
    free(req->method);
    free(req->path);
    free(req->raw_query);
    free(req->body);
    vrote_rt_strmap_free(req->headers);
    vrote_rt_strmap_free(req->resp_headers);
    vrote_rt_strmap_free(req->params);
    free(req);
}

/* ============================================================================
 * Declarative HTTP Router with :param extraction (router)
 * ============================================================================ */

typedef struct {
    char *method;
    char *pattern;
    VroteHTTPHandler handler;
} VroteRoute;

typedef struct {
    VroteRoute *routes;
    size_t len;
    size_t cap;
} VroteRouter;

VroteRouter *vrote_rt_router_new(void) {
    return (VroteRouter *)vb_xcalloc(1, sizeof(VroteRouter));
}

void vrote_rt_router_free(VroteRouter *r) {
    if (!r) return;
    for (size_t i = 0; i < r->len; i++) {
        free(r->routes[i].method);
        free(r->routes[i].pattern);
    }
    free(r->routes);
    free(r);
}

void vrote_rt_router_add(VroteRouter *r, const char *method, const char *pattern, VroteHTTPHandler handler) {
    if (!r) return;
    if (r->len == r->cap) {
        size_t ncap = r->cap ? r->cap * 2 : 16;
        r->routes = (VroteRoute *)vb_xrealloc(r->routes, ncap * sizeof(VroteRoute));
        r->cap = ncap;
    }
    r->routes[r->len].method = vb_strdup(method);
    r->routes[r->len].pattern = vb_strdup(pattern);
    r->routes[r->len].handler = handler;
    r->len++;
}

static int vb_match_route(const char *pattern, const char *path, VroteStrMap *params) {
    const char *p = pattern;
    const char *s = path;
    while (*p == '/') p++;
    while (*s == '/') s++;

    for (;;) {
        if (*p == '\0' && *s == '\0') return 1;
        if (*p == '\0' || *s == '\0') return 0;

        const char *pe = strchr(p, '/');
        const char *se = strchr(s, '/');
        size_t plen = pe ? (size_t)(pe - p) : strlen(p);
        size_t slen = se ? (size_t)(se - s) : strlen(s);

        if (plen > 1 && p[0] == ':') {
            char *key = vb_strndup(p + 1, plen - 1);
            char *val = vb_strndup(s, slen);
            vrote_rt_strmap_set(params, key, val);
            free(key);
            free(val);
        } else if (plen != slen || strncmp(p, s, plen) != 0) {
            return 0;
        }

        p += plen;
        s += slen;
        while (*p == '/') p++;
        while (*s == '/') s++;
    }
}

int64_t vrote_rt_router_dispatch(VroteRouter *r, VroteHTTPReq *req) {
    if (!r || !req) return 0;
    if (!req->params) req->params = vb_sm_alloc(8);

    for (size_t i = 0; i < r->len; i++) {
        VroteRoute *rt = &r->routes[i];
        if (strcmp(rt->method, "*") != 0 && strcasecmp(rt->method, req->method) != 0) {
            continue;
        }
        vrote_rt_strmap_clear(req->params);
        if (vb_match_route(rt->pattern, req->path, req->params)) {
            rt->handler(req);
            return 1;
        }
    }
    vrote_rt_strmap_clear(req->params);
    return 0;
}
