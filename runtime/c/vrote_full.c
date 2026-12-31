/*
 * vrote_full.c — Extended full-stack & systems runtime for vrote:
 *   - POSIX Extended Regex (regex_match / regex_find / regex_replace)
 *   - Lock-free atomic counter (counter)
 *   - Filesystem, directory & path utilities (dir_list / dir_mkdir / path_* / file_size / cwd)
 *   - System exec, CSPRNG rand_int, uptime_ms
 *   - Floating-point math (math_*)
 *   - UUID v4 & PBKDF2-HMAC-SHA256 password hashing
 *   - HTML escaping & URL encode/decode
 *   - HTTP cookies & static file serving (with MIME types & traversal protection)
 */

#include <ctype.h>
#include <dirent.h>
#include <errno.h>
#include <math.h>
#include <regex.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <unistd.h>

/* External helpers from vrote_backend.c / vrote_sec.c */
typedef struct VroteHTTPReq VroteHTTPReq;
extern char *vrote_rt_http_header(VroteHTTPReq *req, const char *name);
extern void vrote_rt_http_set_header(VroteHTTPReq *req, const char *name, const char *val);
extern void vrote_rt_http_respond(VroteHTTPReq *req, int64_t status, const char *content_type, const char *body);
extern char *vrote_rt_hmac_sha256(const char *key, const char *msg);
extern int64_t vrote_rt_now_ms(void);

static void *vf_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) { fprintf(stderr, "vrote runtime error: out of memory\n"); exit(1); }
    return p;
}

static void *vf_xrealloc(void *p, size_t n) {
    void *q = realloc(p, n ? n : 1);
    if (!q) { fprintf(stderr, "vrote runtime error: out of memory\n"); exit(1); }
    return q;
}

static char *vf_strndup(const char *s, size_t n) {
    char *out = (char *)vf_xmalloc(n + 1);
    if (n > 0) memcpy(out, s, n);
    out[n] = '\0';
    return out;
}

static char *vf_strdup(const char *s) {
    return vf_strndup(s ? s : "", s ? strlen(s) : 0);
}

typedef struct {
    char *data;
    size_t len;
    size_t cap;
} VfBuf;

static void vf_buf_init(VfBuf *b, size_t cap) {
    b->cap = cap > 0 ? cap : 64;
    b->data = (char *)vf_xmalloc(b->cap);
    b->len = 0;
    b->data[0] = '\0';
}

static void vf_buf_reserve(VfBuf *b, size_t extra) {
    if (b->len + extra + 1 <= b->cap) return;
    size_t ncap = b->cap;
    while (ncap < b->len + extra + 1) ncap *= 2;
    b->data = (char *)vf_xrealloc(b->data, ncap);
    b->cap = ncap;
}

static void vf_buf_append_n(VfBuf *b, const char *s, size_t n) {
    vf_buf_reserve(b, n);
    if (n > 0) memcpy(b->data + b->len, s, n);
    b->len += n;
    b->data[b->len] = '\0';
}

static void vf_buf_append(VfBuf *b, const char *s) {
    vf_buf_append_n(b, s, strlen(s));
}

static void vf_buf_putc(VfBuf *b, char ch) {
    vf_buf_reserve(b, 1);
    b->data[b->len++] = ch;
    b->data[b->len] = '\0';
}

/* ============================================================================
 * POSIX Extended Regular Expressions
 * ============================================================================ */

int64_t vrote_rt_regex_match(const char *pattern, const char *text) {
    regex_t re;
    if (regcomp(&re, pattern, REG_EXTENDED | REG_NOSUB) != 0) return 0;
    int rc = regexec(&re, text, 0, NULL, 0);
    regfree(&re);
    return rc == 0 ? 1 : 0;
}

char *vrote_rt_regex_find(const char *pattern, const char *text) {
    regex_t re;
    if (regcomp(&re, pattern, REG_EXTENDED) != 0) return vf_strdup("");
    regmatch_t m;
    char *res = NULL;
    if (regexec(&re, text, 1, &m, 0) == 0 && m.rm_so >= 0) {
        res = vf_strndup(text + m.rm_so, (size_t)(m.rm_eo - m.rm_so));
    } else {
        res = vf_strdup("");
    }
    regfree(&re);
    return res;
}

char *vrote_rt_regex_replace(const char *pattern, const char *text, const char *repl) {
    regex_t re;
    if (regcomp(&re, pattern, REG_EXTENDED) != 0) return vf_strdup(text);
    VfBuf out;
    vf_buf_init(&out, strlen(text) + 16);
    const char *p = text;
    regmatch_t m;
    while (regexec(&re, p, 1, &m, 0) == 0 && m.rm_so >= 0) {
        vf_buf_append_n(&out, p, (size_t)m.rm_so);
        vf_buf_append(&out, repl);
        if (m.rm_eo == 0) {
            if (*p == '\0') break;
            vf_buf_putc(&out, *p++);
        } else {
            p += m.rm_eo;
        }
    }
    vf_buf_append(&out, p);
    regfree(&re);
    return out.data;
}

/* ============================================================================
 * Lock-Free Atomic Counter (counter)
 * ============================================================================ */

typedef struct {
    int64_t val;
} VroteCounter;

VroteCounter *vrote_rt_counter_new(void) {
    VroteCounter *c = (VroteCounter *)vf_xmalloc(sizeof(VroteCounter));
    c->val = 0;
    return c;
}

int64_t vrote_rt_counter_inc(VroteCounter *c, int64_t delta) {
    return __sync_add_and_fetch(&c->val, delta);
}

int64_t vrote_rt_counter_get(VroteCounter *c) {
    return __sync_fetch_and_add(&c->val, 0);
}

void vrote_rt_counter_set(VroteCounter *c, int64_t val) {
    __sync_lock_test_and_set(&c->val, val);
}

void vrote_rt_counter_free(VroteCounter *c) {
    free(c);
}

/* ============================================================================
 * Filesystem, Directory & Path Utilities
 * ============================================================================ */

char *vrote_rt_dir_list(const char *path) {
    DIR *d = opendir(path);
    if (!d) return vf_strdup("");
    VfBuf out;
    vf_buf_init(&out, 256);
    struct dirent *ent;
    int first = 1;
    while ((ent = readdir(d)) != NULL) {
        if (strcmp(ent->d_name, ".") == 0 || strcmp(ent->d_name, "..") == 0) continue;
        if (!first) vf_buf_putc(&out, '\n');
        first = 0;
        vf_buf_append(&out, ent->d_name);
    }
    closedir(d);
    return out.data;
}

int64_t vrote_rt_dir_mkdir(const char *path) {
    if (!path || path[0] == '\0') return 0;
    char *tmp = vf_strdup(path);
    size_t len = strlen(tmp);
    if (len > 1 && tmp[len - 1] == '/') tmp[len - 1] = '\0';
    for (char *p = tmp + 1; *p; p++) {
        if (*p == '/') {
            *p = '\0';
            if (mkdir(tmp, 0755) != 0 && errno != EEXIST) { free(tmp); return 0; }
            *p = '/';
        }
    }
    int ok = (mkdir(tmp, 0755) == 0 || errno == EEXIST) ? 1 : 0;
    free(tmp);
    return ok;
}

char *vrote_rt_path_join(const char *a, const char *b) {
    size_t la = strlen(a);
    while (la > 1 && a[la - 1] == '/') la--;
    while (*b == '/') b++;
    VfBuf out;
    vf_buf_init(&out, la + strlen(b) + 2);
    vf_buf_append_n(&out, a, la);
    if (la > 0 && a[la - 1] != '/') vf_buf_putc(&out, '/');
    vf_buf_append(&out, b);
    return out.data;
}

char *vrote_rt_path_base(const char *p) {
    size_t len = strlen(p);
    while (len > 1 && p[len - 1] == '/') len--;
    const char *slash = NULL;
    for (size_t i = 0; i < len; i++) {
        if (p[i] == '/') slash = p + i;
    }
    if (!slash) return vf_strndup(p, len);
    return vf_strndup(slash + 1, (size_t)((p + len) - (slash + 1)));
}

char *vrote_rt_path_ext(const char *p) {
    char *base = vrote_rt_path_base(p);
    const char *dot = strrchr(base, '.');
    char *res = (dot && dot != base) ? vf_strdup(dot) : vf_strdup("");
    free(base);
    return res;
}

int64_t vrote_rt_file_size(const char *path) {
    struct stat st;
    return stat(path, &st) == 0 ? (int64_t)st.st_size : -1;
}

char *vrote_rt_cwd(void) {
    char buf[4096];
    if (!getcwd(buf, sizeof(buf))) return vf_strdup("");
    return vf_strdup(buf);
}

/* ============================================================================
 * System Exec, CSPRNG rand_int, Uptime
 * ============================================================================ */

char *vrote_rt_exec_cmd(const char *cmd) {
    FILE *fp = popen(cmd, "r");
    if (!fp) return vf_strdup("");
    VfBuf out;
    vf_buf_init(&out, 256);
    char chunk[1024];
    size_t n;
    while ((n = fread(chunk, 1, sizeof(chunk), fp)) > 0) {
        vf_buf_append_n(&out, chunk, n);
    }
    pclose(fp);
    return out.data;
}

static uint64_t vf_rand_u64(void) {
    uint64_t v = 0;
#if defined(__APPLE__) || defined(__FreeBSD__) || defined(__OpenBSD__) || defined(__NetBSD__)
    arc4random_buf(&v, sizeof(v));
#else
    FILE *f = fopen("/dev/urandom", "rb");
    if (f) { (void)fread(&v, 1, sizeof(v), f); fclose(f); }
#endif
    return v;
}

int64_t vrote_rt_rand_int(int64_t lo, int64_t hi) {
    if (hi <= lo) return lo;
    uint64_t range = (uint64_t)(hi - lo) + 1;
    return lo + (int64_t)(vf_rand_u64() % range);
}

static int64_t vf_start_time_ms = 0;

__attribute__((constructor))
static void vf_init_start_time(void) {
    struct timeval tv;
    gettimeofday(&tv, NULL);
    vf_start_time_ms = (int64_t)tv.tv_sec * 1000LL + (int64_t)(tv.tv_usec / 1000);
}

int64_t vrote_rt_uptime_ms(void) {
    int64_t now = vrote_rt_now_ms();
    return now >= vf_start_time_ms ? now - vf_start_time_ms : 0;
}

/* ============================================================================
 * Floating-Point Math
 * ============================================================================ */

double vrote_rt_math_sqrt(double x)           { return sqrt(x); }
double vrote_rt_math_pow(double x, double y)  { return pow(x, y); }
double vrote_rt_math_sin(double x)            { return sin(x); }
double vrote_rt_math_cos(double x)            { return cos(x); }
double vrote_rt_math_tan(double x)            { return tan(x); }
double vrote_rt_math_log(double x)            { return log(x); }
double vrote_rt_math_exp(double x)            { return exp(x); }
double vrote_rt_math_floor(double x)          { return floor(x); }
double vrote_rt_math_ceil(double x)           { return ceil(x); }
double vrote_rt_math_round(double x)          { return round(x); }
double vrote_rt_math_fabs(double x)           { return fabs(x); }

/* ============================================================================
 * UUID v4 & Password Hashing (iterated HMAC-SHA256 key derivation)
 * ============================================================================ */

char *vrote_rt_uuid_v4(void) {
    uint8_t b[16];
#if defined(__APPLE__) || defined(__FreeBSD__) || defined(__OpenBSD__) || defined(__NetBSD__)
    arc4random_buf(b, sizeof(b));
#else
    FILE *f = fopen("/dev/urandom", "rb");
    if (f) { (void)fread(b, 1, sizeof(b), f); fclose(f); }
    else { memset(b, 0, sizeof(b)); }
#endif
    b[6] = (uint8_t)((b[6] & 0x0F) | 0x40); /* version 4 */
    b[8] = (uint8_t)((b[8] & 0x3F) | 0x80); /* variant 1 */
    char *out = (char *)vf_xmalloc(37);
    snprintf(out, 37,
        "%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
        b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7],
        b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15]);
    return out;
}

static int vf_hex_nibble(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return 0;
}

/* Iterated HMAC-SHA256 password stretching (32-byte XOR-folded key, 64-char hex) */
char *vrote_rt_hash_password(const char *password, const char *salt, int64_t iterations) {
    if (iterations < 1) iterations = 1;
    if (iterations > 2000000) iterations = 2000000;

    char *cur = vrote_rt_hmac_sha256(password, salt);
    uint8_t acc[32];
    for (int i = 0; i < 32; i++) {
        acc[i] = (uint8_t)((vf_hex_nibble(cur[i * 2]) << 4) | vf_hex_nibble(cur[i * 2 + 1]));
    }
    for (int64_t it = 1; it < iterations; it++) {
        char *next = vrote_rt_hmac_sha256(password, cur);
        free(cur);
        cur = next;
        for (int i = 0; i < 32; i++) {
            uint8_t byte = (uint8_t)((vf_hex_nibble(cur[i * 2]) << 4) | vf_hex_nibble(cur[i * 2 + 1]));
            acc[i] ^= byte;
        }
    }
    free(cur);

    static const char hex[] = "0123456789abcdef";
    char *out = (char *)vf_xmalloc(65);
    for (int i = 0; i < 32; i++) {
        out[i * 2] = hex[(acc[i] >> 4) & 0xF];
        out[i * 2 + 1] = hex[acc[i] & 0xF];
    }
    out[64] = '\0';
    return out;
}

/* ============================================================================
 * HTML Escaping & URL Encode / Decode
 * ============================================================================ */

char *vrote_rt_html_escape(const char *s) {
    VfBuf out;
    vf_buf_init(&out, strlen(s) + 16);
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        switch (*p) {
        case '&':  vf_buf_append(&out, "&amp;"); break;
        case '<':  vf_buf_append(&out, "&lt;"); break;
        case '>':  vf_buf_append(&out, "&gt;"); break;
        case '"':  vf_buf_append(&out, "&quot;"); break;
        case '\'': vf_buf_append(&out, "&#39;"); break;
        default:   vf_buf_putc(&out, (char)*p);
        }
    }
    return out.data;
}

char *vrote_rt_url_encode(const char *s) {
    static const char hex[] = "0123456789ABCDEF";
    VfBuf out;
    vf_buf_init(&out, strlen(s) * 2 + 1);
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        unsigned char c = *p;
        if (isalnum(c) || c == '-' || c == '_' || c == '.' || c == '~') {
            vf_buf_putc(&out, (char)c);
        } else {
            vf_buf_putc(&out, '%');
            vf_buf_putc(&out, hex[(c >> 4) & 0xF]);
            vf_buf_putc(&out, hex[c & 0xF]);
        }
    }
    return out.data;
}

char *vrote_rt_url_decode(const char *s) {
    size_t n = strlen(s);
    VfBuf out;
    vf_buf_init(&out, n + 1);
    for (size_t i = 0; i < n; i++) {
        if (s[i] == '+') {
            vf_buf_putc(&out, ' ');
        } else if (s[i] == '%' && i + 2 < n && isxdigit((unsigned char)s[i + 1]) && isxdigit((unsigned char)s[i + 2])) {
            int val = (vf_hex_nibble(s[i + 1]) << 4) | vf_hex_nibble(s[i + 2]);
            vf_buf_putc(&out, (char)val);
            i += 2;
        } else {
            vf_buf_putc(&out, s[i]);
        }
    }
    return out.data;
}

/* ============================================================================
 * HTTP Cookies & Static File Serving (with traversal guard + MIME types)
 * ============================================================================ */

char *vrote_rt_http_cookie(VroteHTTPReq *req, const char *name) {
    char *hdr = vrote_rt_http_header(req, "cookie");
    size_t nlen = strlen(name);
    const char *p = hdr;
    while (*p) {
        while (*p == ' ' || *p == ';' || *p == '\t') p++;
        const char *semi = strchr(p, ';');
        size_t part_len = semi ? (size_t)(semi - p) : strlen(p);
        const char *eq = (const char *)memchr(p, '=', part_len);
        if (eq) {
            size_t klen = (size_t)(eq - p);
            while (klen > 0 && p[klen - 1] == ' ') klen--;
            if (klen == nlen && strncmp(p, name, nlen) == 0) {
                char *val = vf_strndup(eq + 1, part_len - (size_t)(eq - p) - 1);
                free(hdr);
                return val;
            }
        }
        if (!semi) break;
        p = semi + 1;
    }
    free(hdr);
    return vf_strdup("");
}

void vrote_rt_http_set_cookie(VroteHTTPReq *req, const char *name, const char *val, int64_t max_age_sec) {
    VfBuf b;
    vf_buf_init(&b, strlen(name) + strlen(val) + 64);
    vf_buf_append(&b, name);
    vf_buf_putc(&b, '=');
    vf_buf_append(&b, val);
    vf_buf_append(&b, "; Path=/; HttpOnly; SameSite=Lax");
    if (max_age_sec >= 0) {
        char age[48];
        snprintf(age, sizeof(age), "; Max-Age=%lld", (long long)max_age_sec);
        vf_buf_append(&b, age);
    }
    vrote_rt_http_set_header(req, "Set-Cookie", b.data);
    free(b.data);
}

static const char *vf_mime_type(const char *path) {
    const char *dot = strrchr(path, '.');
    if (!dot) return "application/octet-stream";
    if (strcasecmp(dot, ".html") == 0 || strcasecmp(dot, ".htm") == 0) return "text/html; charset=utf-8";
    if (strcasecmp(dot, ".css") == 0)  return "text/css; charset=utf-8";
    if (strcasecmp(dot, ".js") == 0)   return "application/javascript; charset=utf-8";
    if (strcasecmp(dot, ".json") == 0) return "application/json";
    if (strcasecmp(dot, ".txt") == 0)  return "text/plain; charset=utf-8";
    if (strcasecmp(dot, ".svg") == 0)  return "image/svg+xml";
    if (strcasecmp(dot, ".xml") == 0)  return "application/xml";
    if (strcasecmp(dot, ".csv") == 0)  return "text/csv; charset=utf-8";
    return "application/octet-stream";
}

int64_t vrote_rt_http_serve_file(VroteHTTPReq *req, const char *path) {
    if (!req || !path || strstr(path, "..") != NULL) return 0;
    FILE *f = fopen(path, "rb");
    if (!f) return 0;
    VfBuf body;
    vf_buf_init(&body, 1024);
    char chunk[4096];
    size_t n;
    while ((n = fread(chunk, 1, sizeof(chunk), f)) > 0) {
        vf_buf_append_n(&body, chunk, n);
    }
    fclose(f);
    vrote_rt_http_respond(req, 200, vf_mime_type(path), body.data);
    free(body.data);
    return 1;
}
