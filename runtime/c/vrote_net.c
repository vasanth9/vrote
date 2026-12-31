/*
 * vrote_net.c — String vector (strvec), 2D Matrix exponentiation (matrix),
 * word-packed Bitset (bitset), raw POSIX TCP sockets (tcp_socket),
 * hex encode/decode, and CSV helpers for vrote.
 */

#include <arpa/inet.h>
#include <errno.h>
#include <netdb.h>
#include <netinet/in.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <unistd.h>

static void vn_die(const char *msg) {
    fprintf(stderr, "vrote runtime error: %s\n", msg);
    exit(1);
}

static void *vn_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) vn_die("out of memory");
    return p;
}

static void *vn_xcalloc(size_t c, size_t s) {
    void *p = calloc(c ? c : 1, s ? s : 1);
    if (!p) vn_die("out of memory");
    return p;
}

static void *vn_xrealloc(void *p, size_t n) {
    void *q = realloc(p, n ? n : 1);
    if (!q) vn_die("out of memory");
    return q;
}

static char *vn_strndup(const char *s, size_t n) {
    char *out = (char *)vn_xmalloc(n + 1);
    if (n > 0) memcpy(out, s, n);
    out[n] = '\0';
    return out;
}

static char *vn_strdup(const char *s) {
    return vn_strndup(s ? s : "", s ? strlen(s) : 0);
}

/* ============================================================================
 * Dynamic String Vector: strvec
 * ============================================================================ */

typedef struct {
    char **data;
    int64_t len;
    int64_t cap;
} VroteStrVec;

VroteStrVec *vrote_rt_strvec_new(void) {
    return (VroteStrVec *)vn_xcalloc(1, sizeof(VroteStrVec));
}

void vrote_rt_strvec_free(VroteStrVec *v) {
    if (!v) return;
    for (int64_t i = 0; i < v->len; i++) free(v->data[i]);
    free(v->data);
    free(v);
}

int64_t vrote_rt_strvec_len(VroteStrVec *v) { return v->len; }

void vrote_rt_strvec_clear(VroteStrVec *v) {
    for (int64_t i = 0; i < v->len; i++) free(v->data[i]);
    v->len = 0;
}

void vrote_rt_strvec_push(VroteStrVec *v, const char *s) {
    if (v->len == v->cap) {
        int64_t ncap = v->cap ? v->cap * 2 : 8;
        v->data = (char **)vn_xrealloc(v->data, (size_t)ncap * sizeof(char *));
        v->cap = ncap;
    }
    v->data[v->len++] = vn_strdup(s);
}

char *vrote_rt_strvec_pop(VroteStrVec *v) {
    if (v->len == 0) vn_die("strvec_pop on empty strvec");
    return v->data[--v->len];
}

char *vrote_rt_strvec_get(VroteStrVec *v, int64_t i) {
    if (i < 0 || i >= v->len) vn_die("strvec_get index out of bounds");
    return vn_strdup(v->data[i]);
}

void vrote_rt_strvec_set(VroteStrVec *v, int64_t i, const char *s) {
    if (i < 0 || i >= v->len) vn_die("strvec_set index out of bounds");
    free(v->data[i]);
    v->data[i] = vn_strdup(s);
}

static int vn_strcmp_ptr(const void *a, const void *b) {
    return strcmp(*(const char *const *)a, *(const char *const *)b);
}

void vrote_rt_strvec_sort(VroteStrVec *v) {
    if (v->len > 1) qsort(v->data, (size_t)v->len, sizeof(char *), vn_strcmp_ptr);
}

char *vrote_rt_strvec_join(VroteStrVec *v, const char *sep) {
    if (!v || v->len == 0) return vn_strdup("");
    size_t slen = strlen(sep);
    size_t total = slen * (size_t)(v->len - 1);
    for (int64_t i = 0; i < v->len; i++) total += strlen(v->data[i]);
    char *out = (char *)vn_xmalloc(total + 1);
    size_t pos = 0;
    for (int64_t i = 0; i < v->len; i++) {
        if (i > 0 && slen > 0) {
            memcpy(out + pos, sep, slen);
            pos += slen;
        }
        size_t l = strlen(v->data[i]);
        memcpy(out + pos, v->data[i], l);
        pos += l;
    }
    out[pos] = '\0';
    return out;
}

VroteStrVec *vrote_rt_strvec_split(const char *s, const char *sep) {
    VroteStrVec *v = vrote_rt_strvec_new();
    size_t slen = strlen(sep);
    if (slen == 0) {
        vrote_rt_strvec_push(v, s);
        return v;
    }
    const char *p = s;
    for (;;) {
        const char *found = strstr(p, sep);
        if (!found) {
            vrote_rt_strvec_push(v, p);
            break;
        }
        char *part = vn_strndup(p, (size_t)(found - p));
        vrote_rt_strvec_push(v, part);
        free(part);
        p = found + slen;
    }
    return v;
}

/* ============================================================================
 * Flat 2D Matrix + Fast Modular Matrix Exponentiation: matrix
 * ============================================================================ */

typedef struct {
    int64_t rows;
    int64_t cols;
    int64_t *data;
} VroteMatrix;

VroteMatrix *vrote_rt_mat_new(int64_t rows, int64_t cols, int64_t fill) {
    if (rows < 0 || cols < 0) vn_die("mat_new: negative dimensions");
    VroteMatrix *m = (VroteMatrix *)vn_xmalloc(sizeof(VroteMatrix));
    m->rows = rows;
    m->cols = cols;
    size_t total = (size_t)(rows * cols);
    m->data = (int64_t *)vn_xcalloc(total ? total : 1, sizeof(int64_t));
    if (fill != 0) {
        for (size_t i = 0; i < total; i++) m->data[i] = fill;
    }
    return m;
}

void vrote_rt_mat_free(VroteMatrix *m) {
    if (!m) return;
    free(m->data);
    free(m);
}

int64_t vrote_rt_mat_rows(VroteMatrix *m) { return m->rows; }
int64_t vrote_rt_mat_cols(VroteMatrix *m) { return m->cols; }

int64_t vrote_rt_mat_get(VroteMatrix *m, int64_t r, int64_t c) {
    if (r < 0 || r >= m->rows || c < 0 || c >= m->cols) vn_die("mat_get out of bounds");
    return m->data[r * m->cols + c];
}

void vrote_rt_mat_set(VroteMatrix *m, int64_t r, int64_t c, int64_t val) {
    if (r < 0 || r >= m->rows || c < 0 || c >= m->cols) vn_die("mat_set out of bounds");
    m->data[r * m->cols + c] = val;
}

void vrote_rt_mat_add(VroteMatrix *m, int64_t r, int64_t c, int64_t delta) {
    if (r < 0 || r >= m->rows || c < 0 || c >= m->cols) vn_die("mat_add out of bounds");
    m->data[r * m->cols + c] += delta;
}

VroteMatrix *vrote_rt_mat_mul_mod(VroteMatrix *a, VroteMatrix *b, int64_t mod) {
    if (a->cols != b->rows) vn_die("mat_mul_mod: dimension mismatch");
    if (mod <= 0) vn_die("mat_mul_mod: mod must be positive");
    VroteMatrix *out = vrote_rt_mat_new(a->rows, b->cols, 0);
    for (int64_t i = 0; i < a->rows; i++) {
        for (int64_t k = 0; k < a->cols; k++) {
            int64_t aik = a->data[i * a->cols + k] % mod;
            if (aik < 0) aik += mod;
            if (aik == 0) continue;
            for (int64_t j = 0; j < b->cols; j++) {
                int64_t bkj = b->data[k * b->cols + j] % mod;
                if (bkj < 0) bkj += mod;
                __int128 prod = (__int128)aik * bkj;
                int64_t cur = out->data[i * out->cols + j];
                out->data[i * out->cols + j] = (int64_t)((cur + prod) % mod);
            }
        }
    }
    return out;
}

VroteMatrix *vrote_rt_mat_pow_mod(VroteMatrix *a, int64_t exp, int64_t mod) {
    if (a->rows != a->cols) vn_die("mat_pow_mod: matrix must be square");
    if (exp < 0 || mod <= 0) vn_die("mat_pow_mod: invalid exponent or mod");
    int64_t n = a->rows;
    VroteMatrix *res = vrote_rt_mat_new(n, n, 0);
    for (int64_t i = 0; i < n; i++) res->data[i * n + i] = 1 % mod;

    VroteMatrix *base = vrote_rt_mat_new(n, n, 0);
    memcpy(base->data, a->data, (size_t)(n * n) * sizeof(int64_t));

    while (exp > 0) {
        if (exp & 1) {
            VroteMatrix *tmp = vrote_rt_mat_mul_mod(res, base, mod);
            vrote_rt_mat_free(res);
            res = tmp;
        }
        exp >>= 1;
        if (exp > 0) {
            VroteMatrix *tmp = vrote_rt_mat_mul_mod(base, base, mod);
            vrote_rt_mat_free(base);
            base = tmp;
        }
    }
    vrote_rt_mat_free(base);
    return res;
}

/* ============================================================================
 * 64-bit Word-Packed Bitset: bitset (64x smaller than vec, hardware popcount)
 * ============================================================================ */

typedef struct {
    uint64_t *words;
    int64_t nbits;
    int64_t nwords;
} VroteBitset;

static void vn_bs_mask_tail(VroteBitset *b) {
    int rem = (int)(b->nbits & 63);
    if (rem != 0 && b->nwords > 0) {
        b->words[b->nwords - 1] &= ((1ULL << rem) - 1ULL);
    }
}

VroteBitset *vrote_rt_bitset_new(int64_t nbits) {
    if (nbits < 0) vn_die("bitset_new: negative size");
    VroteBitset *b = (VroteBitset *)vn_xmalloc(sizeof(VroteBitset));
    b->nbits = nbits;
    b->nwords = (nbits + 63) >> 6;
    b->words = (uint64_t *)vn_xcalloc((size_t)(b->nwords ? b->nwords : 1), sizeof(uint64_t));
    return b;
}

void vrote_rt_bitset_free(VroteBitset *b) {
    if (!b) return;
    free(b->words);
    free(b);
}

void vrote_rt_bitset_set(VroteBitset *b, int64_t i) {
    if (i < 0 || i >= b->nbits) vn_die("bitset_set out of bounds");
    b->words[i >> 6] |= (1ULL << (i & 63));
}

void vrote_rt_bitset_clear(VroteBitset *b, int64_t i) {
    if (i < 0 || i >= b->nbits) vn_die("bitset_clear out of bounds");
    b->words[i >> 6] &= ~(1ULL << (i & 63));
}

void vrote_rt_bitset_flip(VroteBitset *b, int64_t i) {
    if (i < 0 || i >= b->nbits) vn_die("bitset_flip out of bounds");
    b->words[i >> 6] ^= (1ULL << (i & 63));
}

int64_t vrote_rt_bitset_test(VroteBitset *b, int64_t i) {
    if (i < 0 || i >= b->nbits) vn_die("bitset_test out of bounds");
    return (b->words[i >> 6] >> (i & 63)) & 1ULL ? 1 : 0;
}

int64_t vrote_rt_bitset_count(VroteBitset *b) {
    int64_t total = 0;
    for (int64_t i = 0; i < b->nwords; i++) {
        total += (int64_t)__builtin_popcountll(b->words[i]);
    }
    return total;
}

void vrote_rt_bitset_or_into(VroteBitset *dst, VroteBitset *src) {
    int64_t n = dst->nwords < src->nwords ? dst->nwords : src->nwords;
    for (int64_t i = 0; i < n; i++) dst->words[i] |= src->words[i];
    vn_bs_mask_tail(dst);
}

void vrote_rt_bitset_and_into(VroteBitset *dst, VroteBitset *src) {
    int64_t n = dst->nwords < src->nwords ? dst->nwords : src->nwords;
    for (int64_t i = 0; i < n; i++) dst->words[i] &= src->words[i];
    for (int64_t i = n; i < dst->nwords; i++) dst->words[i] = 0;
}

void vrote_rt_bitset_xor_into(VroteBitset *dst, VroteBitset *src) {
    int64_t n = dst->nwords < src->nwords ? dst->nwords : src->nwords;
    for (int64_t i = 0; i < n; i++) dst->words[i] ^= src->words[i];
    vn_bs_mask_tail(dst);
}

/* dst |= (src << shift) — ideal for O(n * S / 64) subset-sum knapsack DP! */
void vrote_rt_bitset_or_shl_into(VroteBitset *dst, VroteBitset *src, int64_t shift) {
    if (shift < 0 || shift >= dst->nbits) return;
    int64_t ws = shift >> 6;
    int bs = (int)(shift & 63);
    for (int64_t i = dst->nwords - 1; i >= ws; i--) {
        int64_t si = i - ws;
        uint64_t val = 0;
        if (si < src->nwords) val |= (src->words[si] << bs);
        if (bs > 0 && si > 0 && (si - 1) < src->nwords) {
            val |= (src->words[si - 1] >> (64 - bs));
        }
        dst->words[i] |= val;
    }
    vn_bs_mask_tail(dst);
}

/* ============================================================================
 * Raw POSIX TCP Sockets: tcp_socket
 * ============================================================================ */

typedef struct {
    int fd;
    int port;
} VroteTCPSock;

VroteTCPSock *vrote_rt_tcp_listen(int64_t port) {
    signal(SIGPIPE, SIG_IGN);
    int fd = socket(AF_INET, SOCK_STREAM, 0);
    if (fd < 0) vn_die("tcp_listen: socket() failed");
    int opt = 1;
    setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt));

    struct sockaddr_in addr;
    memset(&addr, 0, sizeof(addr));
    addr.sin_family = AF_INET;
    addr.sin_addr.s_addr = htonl(INADDR_ANY);
    addr.sin_port = htons((uint16_t)port);
    if (bind(fd, (struct sockaddr *)&addr, sizeof(addr)) < 0) { close(fd); vn_die("tcp_listen: bind() failed"); }
    if (listen(fd, 64) < 0) { close(fd); vn_die("tcp_listen: listen() failed"); }

    socklen_t alen = sizeof(addr);
    int actual = (int)port;
    if (getsockname(fd, (struct sockaddr *)&addr, &alen) == 0) actual = ntohs(addr.sin_port);

    VroteTCPSock *s = (VroteTCPSock *)vn_xmalloc(sizeof(VroteTCPSock));
    s->fd = fd;
    s->port = actual;
    return s;
}

int64_t vrote_rt_tcp_port(VroteTCPSock *s) {
    return s ? (int64_t)s->port : 0;
}

VroteTCPSock *vrote_rt_tcp_accept(VroteTCPSock *srv) {
    fflush(stdout);
    int cfd = accept(srv->fd, NULL, NULL);
    if (cfd < 0) vn_die("tcp_accept: accept() failed");
    VroteTCPSock *c = (VroteTCPSock *)vn_xmalloc(sizeof(VroteTCPSock));
    c->fd = cfd;
    c->port = 0;
    return c;
}

VroteTCPSock *vrote_rt_tcp_connect(const char *host, int64_t port) {
    signal(SIGPIPE, SIG_IGN);
    char pbuf[16];
    snprintf(pbuf, sizeof(pbuf), "%lld", (long long)port);
    struct addrinfo hints, *res = NULL;
    memset(&hints, 0, sizeof(hints));
    hints.ai_family = AF_UNSPEC;
    hints.ai_socktype = SOCK_STREAM;
    if (getaddrinfo(host, pbuf, &hints, &res) != 0 || !res) vn_die("tcp_connect: host resolution failed");

    int fd = -1;
    for (struct addrinfo *ai = res; ai; ai = ai->ai_next) {
        fd = socket(ai->ai_family, ai->ai_socktype, ai->ai_protocol);
        if (fd < 0) continue;
        if (connect(fd, ai->ai_addr, ai->ai_addrlen) == 0) break;
        close(fd);
        fd = -1;
    }
    freeaddrinfo(res);
    if (fd < 0) vn_die("tcp_connect: connect() failed");

    VroteTCPSock *s = (VroteTCPSock *)vn_xmalloc(sizeof(VroteTCPSock));
    s->fd = fd;
    s->port = (int)port;
    return s;
}

int64_t vrote_rt_tcp_send(VroteTCPSock *s, const char *data) {
    if (!s || s->fd < 0) return -1;
    size_t len = strlen(data);
    size_t sent = 0;
    while (sent < len) {
        ssize_t n = send(s->fd, data + sent, len - sent, 0);
        if (n < 0) {
            if (errno == EINTR) continue;
            return -1;
        }
        sent += (size_t)n;
    }
    return (int64_t)sent;
}

char *vrote_rt_tcp_recv(VroteTCPSock *s, int64_t max_bytes) {
    if (!s || s->fd < 0 || max_bytes <= 0) return vn_strdup("");
    if (max_bytes > 16 * 1024 * 1024) max_bytes = 16 * 1024 * 1024;
    char *buf = (char *)vn_xmalloc((size_t)max_bytes + 1);
    ssize_t n = recv(s->fd, buf, (size_t)max_bytes, 0);
    if (n <= 0) {
        free(buf);
        return vn_strdup("");
    }
    buf[n] = '\0';
    return buf;
}

void vrote_rt_tcp_close(VroteTCPSock *s) {
    if (!s) return;
    if (s->fd >= 0) close(s->fd);
    free(s);
}

/* ============================================================================
 * Hex & CSV Utilities
 * ============================================================================ */

char *vrote_rt_hex_encode(const char *s) {
    static const char hex[] = "0123456789abcdef";
    size_t n = strlen(s);
    char *out = (char *)vn_xmalloc(n * 2 + 1);
    for (size_t i = 0; i < n; i++) {
        unsigned char c = (unsigned char)s[i];
        out[i * 2] = hex[(c >> 4) & 0xF];
        out[i * 2 + 1] = hex[c & 0xF];
    }
    out[n * 2] = '\0';
    return out;
}

static int vn_hval(char c) {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
}

char *vrote_rt_hex_decode(const char *s) {
    size_t n = strlen(s);
    char *out = (char *)vn_xmalloc(n / 2 + 1);
    size_t o = 0;
    for (size_t i = 0; i + 1 < n; i += 2) {
        int hi = vn_hval(s[i]);
        int lo = vn_hval(s[i + 1]);
        if (hi < 0 || lo < 0) break;
        out[o++] = (char)((hi << 4) | lo);
    }
    out[o] = '\0';
    return out;
}

char *vrote_rt_csv_escape(const char *field) {
    int needs_quote = (strchr(field, ',') != NULL || strchr(field, '"') != NULL ||
                       strchr(field, '\n') != NULL || strchr(field, '\r') != NULL);
    if (!needs_quote) return vn_strdup(field);
    size_t cap = strlen(field) * 2 + 3;
    char *out = (char *)vn_xmalloc(cap);
    size_t o = 0;
    out[o++] = '"';
    for (const char *p = field; *p; p++) {
        if (*p == '"') out[o++] = '"';
        out[o++] = *p;
    }
    out[o++] = '"';
    out[o] = '\0';
    return out;
}

char *vrote_rt_csv_get(const char *line, int64_t col) {
    if (col < 0) return vn_strdup("");
    int64_t cur = 0;
    const char *p = line;
    for (;;) {
        size_t cap = 64, len = 0;
        char *buf = (char *)vn_xmalloc(cap);
        if (*p == '"') {
            p++;
            while (*p) {
                if (*p == '"') {
                    if (p[1] == '"') {
                        if (len + 2 >= cap) { cap *= 2; buf = (char *)vn_xrealloc(buf, cap); }
                        buf[len++] = '"';
                        p += 2;
                    } else {
                        p++;
                        break;
                    }
                } else {
                    if (len + 2 >= cap) { cap *= 2; buf = (char *)vn_xrealloc(buf, cap); }
                    buf[len++] = *p++;
                }
            }
            while (*p && *p != ',') p++;
        } else {
            while (*p && *p != ',' && *p != '\r' && *p != '\n') {
                if (len + 2 >= cap) { cap *= 2; buf = (char *)vn_xrealloc(buf, cap); }
                buf[len++] = *p++;
            }
        }
        buf[len] = '\0';
        if (cur == col) return buf;
        free(buf);
        if (*p != ',') return vn_strdup("");
        p++;
        cur++;
    }
}
