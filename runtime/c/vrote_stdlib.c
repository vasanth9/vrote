/*
 * vrote_stdlib.c — Extended pure-C standard library pack for vrote:
 *   1. Char/ASCII classification & conversion
 *   2. Extended string processing
 *   3. Extended math & statistics (int + double)
 *   4. Vector statistics, slicing, cloning & range generation
 *   5. Date / time / calendar helpers
 *   6. ANSI terminal color & style helpers
 *   7. Checksums, classic hashes & simple ciphers (CRC32, FNV-1a, Adler-32, DJB2, ROT13, XOR hex)
 *   8. OS / system info
 */

#include <ctype.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/time.h>
#include <time.h>
#include <unistd.h>

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
} VsVec;

typedef struct VroteStrVec VroteStrVec;

extern VsVec *vrote_rt_vec_new(void);
extern VsVec *vrote_rt_vec_with_cap(int64_t cap);
extern void vrote_rt_vec_push(VsVec *v, int64_t x);
extern void vrote_rt_vec_sort(VsVec *v);
extern VroteStrVec *vrote_rt_strvec_new(void);
extern void vrote_rt_strvec_push(VroteStrVec *v, const char *s);

static void *vs2_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) { fprintf(stderr, "vrote runtime error: out of memory\n"); exit(1); }
    return p;
}

static char *vs2_strndup(const char *s, size_t n) {
    char *out = (char *)vs2_xmalloc(n + 1);
    if (n > 0) memcpy(out, s, n);
    out[n] = '\0';
    return out;
}

static char *vs2_strdup(const char *s) {
    return vs2_strndup(s ? s : "", s ? strlen(s) : 0);
}

/* ============================================================================
 * 1. Char / ASCII Classification & Conversion
 * ============================================================================ */

int64_t vrote_rt_char_is_alpha(int64_t c)  { return isalpha((int)c) ? 1 : 0; }
int64_t vrote_rt_char_is_digit(int64_t c)  { return isdigit((int)c) ? 1 : 0; }
int64_t vrote_rt_char_is_alnum(int64_t c)  { return isalnum((int)c) ? 1 : 0; }
int64_t vrote_rt_char_is_space(int64_t c)  { return isspace((int)c) ? 1 : 0; }
int64_t vrote_rt_char_is_upper(int64_t c)  { return isupper((int)c) ? 1 : 0; }
int64_t vrote_rt_char_is_lower(int64_t c)  { return islower((int)c) ? 1 : 0; }
int64_t vrote_rt_char_is_hex(int64_t c)    { return isxdigit((int)c) ? 1 : 0; }
int64_t vrote_rt_char_to_upper(int64_t c)  { return (int64_t)toupper((int)c); }
int64_t vrote_rt_char_to_lower(int64_t c)  { return (int64_t)tolower((int)c); }

char *vrote_rt_char_from_code(int64_t c) {
    char *s = (char *)vs2_xmalloc(2);
    s[0] = (char)(c & 0xFF);
    s[1] = '\0';
    return s;
}

int64_t vrote_rt_str_ord(const char *s) {
    return (s && s[0] != '\0') ? (int64_t)(unsigned char)s[0] : -1;
}

int64_t vrote_rt_str_is_empty(const char *s) {
    return (!s || s[0] == '\0') ? 1 : 0;
}

int64_t vrote_rt_str_is_int(const char *s) {
    if (!s || *s == '\0') return 0;
    const char *p = s;
    if (*p == '-' || *p == '+') p++;
    if (*p == '\0') return 0;
    while (*p) {
        if (!isdigit((unsigned char)*p)) return 0;
        p++;
    }
    return 1;
}

int64_t vrote_rt_str_is_alpha(const char *s) {
    if (!s || *s == '\0') return 0;
    while (*s) {
        if (!isalpha((unsigned char)*s)) return 0;
        s++;
    }
    return 1;
}

/* ============================================================================
 * 2. Extended String Processing
 * ============================================================================ */

int64_t vrote_rt_str_index_of(const char *s, const char *sub) {
    const char *p = strstr(s, sub);
    return p ? (int64_t)(p - s) : -1;
}

int64_t vrote_rt_str_last_index_of(const char *s, const char *sub) {
    size_t ls = strlen(s);
    size_t lsub = strlen(sub);
    if (lsub == 0) return (int64_t)ls;
    if (lsub > ls) return -1;
    for (int64_t i = (int64_t)(ls - lsub); i >= 0; i--) {
        if (strncmp(s + i, sub, lsub) == 0) return i;
    }
    return -1;
}

int64_t vrote_rt_str_count(const char *s, const char *sub) {
    size_t lsub = strlen(sub);
    if (lsub == 0) return (int64_t)strlen(s) + 1;
    int64_t count = 0;
    const char *p = s;
    const char *found;
    while ((found = strstr(p, sub)) != NULL) {
        count++;
        p = found + lsub;
    }
    return count;
}

char *vrote_rt_str_repeat(const char *s, int64_t n) {
    if (n <= 0 || !s || s[0] == '\0') return vs2_strdup("");
    size_t len = strlen(s);
    size_t total = len * (size_t)n;
    char *out = (char *)vs2_xmalloc(total + 1);
    for (int64_t i = 0; i < n; i++) memcpy(out + (size_t)i * len, s, len);
    out[total] = '\0';
    return out;
}

char *vrote_rt_str_reverse(const char *s) {
    size_t n = strlen(s);
    char *out = (char *)vs2_xmalloc(n + 1);
    for (size_t i = 0; i < n; i++) out[i] = s[n - 1 - i];
    out[n] = '\0';
    return out;
}

char *vrote_rt_str_pad_left(const char *s, int64_t width, const char *pad) {
    size_t n = strlen(s);
    if ((int64_t)n >= width || !pad || pad[0] == '\0') return vs2_strdup(s);
    size_t need = (size_t)width - n;
    char *out = (char *)vs2_xmalloc((size_t)width + 1);
    size_t pl = strlen(pad);
    for (size_t i = 0; i < need; i++) out[i] = pad[i % pl];
    memcpy(out + need, s, n);
    out[width] = '\0';
    return out;
}

char *vrote_rt_str_pad_right(const char *s, int64_t width, const char *pad) {
    size_t n = strlen(s);
    if ((int64_t)n >= width || !pad || pad[0] == '\0') return vs2_strdup(s);
    size_t need = (size_t)width - n;
    char *out = (char *)vs2_xmalloc((size_t)width + 1);
    memcpy(out, s, n);
    size_t pl = strlen(pad);
    for (size_t i = 0; i < need; i++) out[n + i] = pad[i % pl];
    out[width] = '\0';
    return out;
}

char *vrote_rt_str_center(const char *s, int64_t width, const char *pad) {
    size_t n = strlen(s);
    if ((int64_t)n >= width || !pad || pad[0] == '\0') return vs2_strdup(s);
    size_t total_pad = (size_t)width - n;
    size_t left = total_pad / 2;
    size_t right = total_pad - left;
    char *out = (char *)vs2_xmalloc((size_t)width + 1);
    size_t pl = strlen(pad);
    for (size_t i = 0; i < left; i++) out[i] = pad[i % pl];
    memcpy(out + left, s, n);
    for (size_t i = 0; i < right; i++) out[left + n + i] = pad[i % pl];
    out[width] = '\0';
    return out;
}

char *vrote_rt_str_trim_left(const char *s) {
    while (*s && isspace((unsigned char)*s)) s++;
    return vs2_strdup(s);
}

char *vrote_rt_str_trim_right(const char *s) {
    size_t n = strlen(s);
    while (n > 0 && isspace((unsigned char)s[n - 1])) n--;
    return vs2_strndup(s, n);
}

char *vrote_rt_str_strip_prefix(const char *s, const char *prefix) {
    size_t lp = strlen(prefix);
    if (strncmp(s, prefix, lp) == 0) return vs2_strdup(s + lp);
    return vs2_strdup(s);
}

char *vrote_rt_str_strip_suffix(const char *s, const char *suffix) {
    size_t ls = strlen(s), lsu = strlen(suffix);
    if (lsu <= ls && strcmp(s + (ls - lsu), suffix) == 0) return vs2_strndup(s, ls - lsu);
    return vs2_strdup(s);
}

char *vrote_rt_str_slice(const char *s, int64_t start, int64_t end) {
    int64_t n = (int64_t)strlen(s);
    if (start < 0) start += n;
    if (end < 0) end += n;
    if (start < 0) start = 0;
    if (end > n) end = n;
    if (start >= end) return vs2_strdup("");
    return vs2_strndup(s + start, (size_t)(end - start));
}

char *vrote_rt_str_capitalize(const char *s) {
    size_t n = strlen(s);
    char *out = vs2_strdup(s);
    if (n > 0) out[0] = (char)toupper((unsigned char)out[0]);
    for (size_t i = 1; i < n; i++) out[i] = (char)tolower((unsigned char)out[i]);
    return out;
}

char *vrote_rt_str_title(const char *s) {
    char *out = vs2_strdup(s);
    int new_word = 1;
    for (size_t i = 0; out[i]; i++) {
        if (isspace((unsigned char)out[i])) {
            new_word = 1;
        } else if (new_word) {
            out[i] = (char)toupper((unsigned char)out[i]);
            new_word = 0;
        } else {
            out[i] = (char)tolower((unsigned char)out[i]);
        }
    }
    return out;
}

int64_t vrote_rt_str_is_blank(const char *s) {
    while (s && *s) {
        if (!isspace((unsigned char)*s)) return 0;
        s++;
    }
    return 1;
}

int64_t vrote_rt_str_eq_fold(const char *a, const char *b) {
    return strcasecmp(a, b) == 0 ? 1 : 0;
}

VroteStrVec *vrote_rt_str_lines(const char *s) {
    VroteStrVec *v = vrote_rt_strvec_new();
    const char *p = s;
    for (;;) {
        const char *nl = strchr(p, '\n');
        size_t len = nl ? (size_t)(nl - p) : strlen(p);
        if (len > 0 && p[len - 1] == '\r') len--;
        char *line = vs2_strndup(p, len);
        vrote_rt_strvec_push(v, line);
        free(line);
        if (!nl) break;
        p = nl + 1;
    }
    return v;
}

VroteStrVec *vrote_rt_str_words(const char *s) {
    VroteStrVec *v = vrote_rt_strvec_new();
    const char *p = s;
    while (*p) {
        while (*p && isspace((unsigned char)*p)) p++;
        if (!*p) break;
        const char *start = p;
        while (*p && !isspace((unsigned char)*p)) p++;
        char *w = vs2_strndup(start, (size_t)(p - start));
        vrote_rt_strvec_push(v, w);
        free(w);
    }
    return v;
}

char *vrote_rt_str_truncate(const char *s, int64_t max_len, const char *suffix) {
    int64_t n = (int64_t)strlen(s);
    if (max_len < 0) max_len = 0;
    if (n <= max_len) return vs2_strdup(s);
    int64_t sl = (int64_t)strlen(suffix);
    if (max_len <= sl) return vs2_strndup(suffix, (size_t)max_len);
    int64_t keep = max_len - sl;
    char *out = (char *)vs2_xmalloc((size_t)max_len + 1);
    memcpy(out, s, (size_t)keep);
    memcpy(out + keep, suffix, (size_t)sl);
    out[max_len] = '\0';
    return out;
}

/* ============================================================================
 * 3. Extended Math & Statistics
 * ============================================================================ */

double vrote_rt_math_pi(void)                  { return 3.14159265358979323846; }
double vrote_rt_math_e(void)                   { return 2.71828182845904523536; }
double vrote_rt_math_tau(void)                 { return 6.28318530717958647692; }
double vrote_rt_math_inf(void)                 { return INFINITY; }
int64_t vrote_rt_math_isnan(double x)          { return isnan(x) ? 1 : 0; }
int64_t vrote_rt_math_isinf(double x)          { return isinf(x) ? 1 : 0; }
double vrote_rt_math_asin(double x)            { return asin(x); }
double vrote_rt_math_acos(double x)            { return acos(x); }
double vrote_rt_math_atan(double x)            { return atan(x); }
double vrote_rt_math_atan2(double y, double x) { return atan2(y, x); }
double vrote_rt_math_sinh(double x)            { return sinh(x); }
double vrote_rt_math_cosh(double x)            { return cosh(x); }
double vrote_rt_math_tanh(double x)            { return tanh(x); }
double vrote_rt_math_log2(double x)            { return log2(x); }
double vrote_rt_math_log10(double x)           { return log10(x); }
double vrote_rt_math_cbrt(double x)            { return cbrt(x); }
double vrote_rt_math_hypot(double x, double y) { return hypot(x, y); }
double vrote_rt_math_trunc(double x)           { return trunc(x); }
double vrote_rt_math_fmod(double x, double y)  { return fmod(x, y); }
double vrote_rt_math_lerp(double a, double b, double t) { return a + (b - a) * t; }
double vrote_rt_math_clamp_f(double x, double lo, double hi) {
    return x < lo ? lo : (x > hi ? hi : x);
}

int64_t vrote_rt_clamp(int64_t x, int64_t lo, int64_t hi) {
    return x < lo ? lo : (x > hi ? hi : x);
}

int64_t vrote_rt_sign(int64_t x) {
    return (x > 0) - (x < 0);
}

int64_t vrote_rt_pow_int(int64_t base, int64_t exp) {
    if (exp < 0) return 0;
    int64_t res = 1;
    while (exp > 0) {
        if (exp & 1) res *= base;
        exp >>= 1;
        if (exp > 0) base *= base;
    }
    return res;
}

/* ============================================================================
 * 4. Vector Statistics, Search, Slicing & Range Generation
 * ============================================================================ */

int64_t vrote_rt_vec_sum(VsVec *v) {
    int64_t s = 0;
    for (int64_t i = 0; i < v->len; i++) s += v->data[i];
    return s;
}

int64_t vrote_rt_vec_min(VsVec *v) {
    if (v->len == 0) { fprintf(stderr, "vrote runtime error: vec_min on empty vec\n"); exit(1); }
    int64_t m = v->data[0];
    for (int64_t i = 1; i < v->len; i++) if (v->data[i] < m) m = v->data[i];
    return m;
}

int64_t vrote_rt_vec_max(VsVec *v) {
    if (v->len == 0) { fprintf(stderr, "vrote runtime error: vec_max on empty vec\n"); exit(1); }
    int64_t m = v->data[0];
    for (int64_t i = 1; i < v->len; i++) if (v->data[i] > m) m = v->data[i];
    return m;
}

int64_t vrote_rt_vec_argmin(VsVec *v) {
    if (v->len == 0) return -1;
    int64_t idx = 0;
    for (int64_t i = 1; i < v->len; i++) if (v->data[i] < v->data[idx]) idx = i;
    return idx;
}

int64_t vrote_rt_vec_argmax(VsVec *v) {
    if (v->len == 0) return -1;
    int64_t idx = 0;
    for (int64_t i = 1; i < v->len; i++) if (v->data[i] > v->data[idx]) idx = i;
    return idx;
}

double vrote_rt_vec_mean(VsVec *v) {
    if (v->len == 0) return 0.0;
    return (double)vrote_rt_vec_sum(v) / (double)v->len;
}

double vrote_rt_vec_median(VsVec *v) {
    if (v->len == 0) return 0.0;
    VsVec *cp = vrote_rt_vec_with_cap(v->len);
    for (int64_t i = 0; i < v->len; i++) vrote_rt_vec_push(cp, v->data[i]);
    vrote_rt_vec_sort(cp);
    double med;
    if (cp->len & 1) med = (double)cp->data[cp->len / 2];
    else med = ((double)cp->data[cp->len / 2 - 1] + (double)cp->data[cp->len / 2]) * 0.5;
    free(cp->data);
    free(cp);
    return med;
}

double vrote_rt_vec_variance(VsVec *v) {
    if (v->len == 0) return 0.0;
    double mu = vrote_rt_vec_mean(v);
    double acc = 0.0;
    for (int64_t i = 0; i < v->len; i++) {
        double d = (double)v->data[i] - mu;
        acc += d * d;
    }
    return acc / (double)v->len;
}

int64_t vrote_rt_vec_index_of(VsVec *v, int64_t x) {
    for (int64_t i = 0; i < v->len; i++) if (v->data[i] == x) return i;
    return -1;
}

int64_t vrote_rt_vec_last_index_of(VsVec *v, int64_t x) {
    for (int64_t i = v->len - 1; i >= 0; i--) if (v->data[i] == x) return i;
    return -1;
}

int64_t vrote_rt_vec_contains(VsVec *v, int64_t x) {
    return vrote_rt_vec_index_of(v, x) >= 0 ? 1 : 0;
}

int64_t vrote_rt_vec_count_val(VsVec *v, int64_t x) {
    int64_t c = 0;
    for (int64_t i = 0; i < v->len; i++) if (v->data[i] == x) c++;
    return c;
}

VsVec *vrote_rt_vec_clone(VsVec *v) {
    VsVec *out = vrote_rt_vec_with_cap(v->len);
    if (v->len > 0) {
        memcpy(out->data, v->data, (size_t)v->len * sizeof(int64_t));
        out->len = v->len;
    }
    return out;
}

VsVec *vrote_rt_vec_slice(VsVec *v, int64_t start, int64_t end) {
    if (start < 0) start += v->len;
    if (end < 0) end += v->len;
    if (start < 0) start = 0;
    if (end > v->len) end = v->len;
    if (start >= end) return vrote_rt_vec_new();
    VsVec *out = vrote_rt_vec_with_cap(end - start);
    memcpy(out->data, v->data + start, (size_t)(end - start) * sizeof(int64_t));
    out->len = end - start;
    return out;
}

VsVec *vrote_rt_vec_concat(VsVec *a, VsVec *b) {
    VsVec *out = vrote_rt_vec_with_cap(a->len + b->len);
    if (a->len > 0) memcpy(out->data, a->data, (size_t)a->len * sizeof(int64_t));
    if (b->len > 0) memcpy(out->data + a->len, b->data, (size_t)b->len * sizeof(int64_t));
    out->len = a->len + b->len;
    return out;
}

VsVec *vrote_rt_vec_range(int64_t start, int64_t end, int64_t step) {
    VsVec *out = vrote_rt_vec_new();
    if (step == 0) return out;
    if (step > 0) {
        for (int64_t i = start; i < end; i += step) vrote_rt_vec_push(out, i);
    } else {
        for (int64_t i = start; i > end; i += step) vrote_rt_vec_push(out, i);
    }
    return out;
}

/* ============================================================================
 * 5. Date / Time / Calendar Helpers (UTC)
 * ============================================================================ */

static struct tm vs2_now_utc(void) {
    time_t now = time(NULL);
    struct tm t;
    gmtime_r(&now, &t);
    return t;
}

int64_t vrote_rt_time_unix_sec(void) { return (int64_t)time(NULL); }
int64_t vrote_rt_time_year(void)     { return (int64_t)(vs2_now_utc().tm_year + 1900); }
int64_t vrote_rt_time_month(void)    { return (int64_t)(vs2_now_utc().tm_mon + 1); }
int64_t vrote_rt_time_day(void)      { return (int64_t)vs2_now_utc().tm_mday; }
int64_t vrote_rt_time_hour(void)     { return (int64_t)vs2_now_utc().tm_hour; }
int64_t vrote_rt_time_minute(void)   { return (int64_t)vs2_now_utc().tm_min; }
int64_t vrote_rt_time_second(void)   { return (int64_t)vs2_now_utc().tm_sec; }
int64_t vrote_rt_time_weekday(void)  { return (int64_t)vs2_now_utc().tm_wday; }

int64_t vrote_rt_time_is_leap_year(int64_t y) {
    return ((y % 4 == 0 && y % 100 != 0) || (y % 400 == 0)) ? 1 : 0;
}

char *vrote_rt_time_format(int64_t epoch_sec, const char *fmt) {
    time_t ts = (time_t)epoch_sec;
    struct tm t;
    gmtime_r(&ts, &t);
    char buf[128];
    strftime(buf, sizeof(buf), fmt, &t);
    return vs2_strdup(buf);
}

char *vrote_rt_time_iso_utc(void) {
    return vrote_rt_time_format(vrote_rt_time_unix_sec(), "%Y-%m-%dT%H:%M:%SZ");
}

char *vrote_rt_time_date_str(void) {
    return vrote_rt_time_format(vrote_rt_time_unix_sec(), "%Y-%m-%d");
}

/* ============================================================================
 * 6. ANSI Terminal Styling Helpers
 * ============================================================================ */

static char *vs2_wrap_ansi(const char *code, const char *s) {
    size_t cl = strlen(code), sl = strlen(s);
    char *out = (char *)vs2_xmalloc(cl + sl + 5);
    memcpy(out, code, cl);
    memcpy(out + cl, s, sl);
    memcpy(out + cl + sl, "\033[0m", 5);
    return out;
}

char *vrote_rt_ansi_red(const char *s)     { return vs2_wrap_ansi("\033[31m", s); }
char *vrote_rt_ansi_green(const char *s)   { return vs2_wrap_ansi("\033[32m", s); }
char *vrote_rt_ansi_yellow(const char *s)  { return vs2_wrap_ansi("\033[33m", s); }
char *vrote_rt_ansi_blue(const char *s)    { return vs2_wrap_ansi("\033[34m", s); }
char *vrote_rt_ansi_magenta(const char *s) { return vs2_wrap_ansi("\033[35m", s); }
char *vrote_rt_ansi_cyan(const char *s)    { return vs2_wrap_ansi("\033[36m", s); }
char *vrote_rt_ansi_bold(const char *s)    { return vs2_wrap_ansi("\033[1m", s); }
char *vrote_rt_ansi_dim(const char *s)     { return vs2_wrap_ansi("\033[2m", s); }

/* ============================================================================
 * 7. Checksums, Classic Hashes & Simple Ciphers
 * ============================================================================ */

int64_t vrote_rt_crc32(const char *s) {
    uint32_t crc = 0xFFFFFFFFu;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        crc ^= (uint32_t)*p;
        for (int i = 0; i < 8; i++) {
            crc = (crc >> 1) ^ (0xEDB88320u & (uint32_t)-(int32_t)(crc & 1u));
        }
    }
    return (int64_t)(~crc);
}

int64_t vrote_rt_fnv1a(const char *s) {
    uint64_t h = 14695981039346656037ULL;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        h ^= (uint64_t)*p;
        h *= 1099511628211ULL;
    }
    return (int64_t)h;
}

int64_t vrote_rt_adler32(const char *s) {
    uint32_t a = 1, b = 0;
    const uint32_t MOD = 65521u;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        a = (a + *p) % MOD;
        b = (b + a) % MOD;
    }
    return (int64_t)((b << 16) | a);
}

int64_t vrote_rt_djb2(const char *s) {
    uint64_t h = 5381ULL;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        h = ((h << 5) + h) + (uint64_t)*p;
    }
    return (int64_t)h;
}

char *vrote_rt_rot13(const char *s) {
    char *out = vs2_strdup(s);
    for (size_t i = 0; out[i]; i++) {
        unsigned char c = (unsigned char)out[i];
        if (c >= 'a' && c <= 'z') out[i] = (char)('a' + (c - 'a' + 13) % 26);
        else if (c >= 'A' && c <= 'Z') out[i] = (char)('A' + (c - 'A' + 13) % 26);
    }
    return out;
}

char *vrote_rt_xor_cipher_hex(const char *data, const char *key) {
    static const char hex[] = "0123456789abcdef";
    size_t dl = strlen(data);
    size_t kl = strlen(key);
    char *out = (char *)vs2_xmalloc(dl * 2 + 1);
    for (size_t i = 0; i < dl; i++) {
        unsigned char b = (unsigned char)data[i];
        if (kl > 0) b ^= (unsigned char)key[i % kl];
        out[i * 2] = hex[(b >> 4) & 0xF];
        out[i * 2 + 1] = hex[b & 0xF];
    }
    out[dl * 2] = '\0';
    return out;
}

/* ============================================================================
 * 8. OS / System Info
 * ============================================================================ */

char *vrote_rt_os_name(void) {
#if defined(__APPLE__)
    return vs2_strdup("macos");
#elif defined(__linux__)
    return vs2_strdup("linux");
#else
    return vs2_strdup("unknown");
#endif
}

char *vrote_rt_arch_name(void) {
#if defined(__aarch64__) || defined(__arm64__)
    return vs2_strdup("arm64");
#elif defined(__x86_64__)
    return vs2_strdup("amd64");
#else
    return vs2_strdup("unknown");
#endif
}

int64_t vrote_rt_pid(void) {
    return (int64_t)getpid();
}

char *vrote_rt_hostname(void) {
    char buf[256];
    if (gethostname(buf, sizeof(buf)) != 0) return vs2_strdup("");
    buf[sizeof(buf) - 1] = '\0';
    return vs2_strdup(buf);
}

int64_t vrote_rt_cpu_count(void) {
    long n = sysconf(_SC_NPROCESSORS_ONLN);
    return n > 0 ? (int64_t)n : 1;
}

int64_t vrote_rt_env_has(const char *name) {
    return getenv(name) != NULL ? 1 : 0;
}
