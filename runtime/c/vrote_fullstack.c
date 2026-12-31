/*
 * vrote_fullstack.c — Self-sufficient full-stack web application runtime:
 *   - HTML SSR Template Engine (XSS-safe {{var}}, raw {{{var}}}, {{#if k}}...{{else}}...{{/if}})
 *   - .env Config Loader (dotenv_load)
 *   - Thread-Safe Fixed-Window Rate Limiter (ratelimit)
 *   - Structured HTTP Access Logger (http_log_request)
 *   - RFC 6455 WebSocket Server (pure C SHA-1 + Base64 handshake, masked frames, Ping->Pong)
 */

#include <ctype.h>
#include <errno.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

typedef struct VroteStrMap VroteStrMap;
typedef struct VroteHTTPReq VroteHTTPReq;

extern VroteStrMap *vrote_rt_strmap_new(void);
extern void vrote_rt_strmap_set(VroteStrMap *m, const char *k, const char *v);
extern char *vrote_rt_strmap_get(VroteStrMap *m, const char *k, const char *fb);
extern int64_t vrote_rt_strmap_has(VroteStrMap *m, const char *k);
extern char *vrote_rt_file_read(const char *path);
extern char *vrote_rt_html_escape(const char *s);
extern int64_t vrote_rt_now_ms(void);
extern char *vrote_rt_http_method(VroteHTTPReq *req);
extern char *vrote_rt_http_path(VroteHTTPReq *req);
extern char *vrote_rt_http_header(VroteHTTPReq *req, const char *name);
extern char *vrote_rt_http_client_ip(VroteHTTPReq *req);
extern int64_t vrote_rt_http_elapsed_ms(VroteHTTPReq *req);
extern int vrote_rt_http_hijack_fd(VroteHTTPReq *req);
extern void vrote_rt_log_info(const char *msg);

static void *vfs_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) { fprintf(stderr, "vrote runtime error: out of memory\n"); exit(1); }
    return p;
}

static void *vfs_xcalloc(size_t c, size_t s) {
    void *p = calloc(c ? c : 1, s ? s : 1);
    if (!p) { fprintf(stderr, "vrote runtime error: out of memory\n"); exit(1); }
    return p;
}

static void *vfs_xrealloc(void *p, size_t n) {
    void *q = realloc(p, n ? n : 1);
    if (!q) { fprintf(stderr, "vrote runtime error: out of memory\n"); exit(1); }
    return q;
}

static char *vfs_strndup(const char *s, size_t n) {
    char *out = (char *)vfs_xmalloc(n + 1);
    if (n > 0) memcpy(out, s, n);
    out[n] = '\0';
    return out;
}

static char *vfs_strdup(const char *s) {
    return vfs_strndup(s ? s : "", s ? strlen(s) : 0);
}

typedef struct {
    char *data;
    size_t len;
    size_t cap;
} VfsBuf;

static void vfs_buf_init(VfsBuf *b, size_t cap) {
    b->cap = cap > 0 ? cap : 128;
    b->data = (char *)vfs_xmalloc(b->cap);
    b->len = 0;
    b->data[0] = '\0';
}

static void vfs_buf_reserve(VfsBuf *b, size_t extra) {
    if (b->len + extra + 1 <= b->cap) return;
    size_t ncap = b->cap;
    while (ncap < b->len + extra + 1) ncap *= 2;
    b->data = (char *)vfs_xrealloc(b->data, ncap);
    b->cap = ncap;
}

static void vfs_buf_append_n(VfsBuf *b, const char *s, size_t n) {
    vfs_buf_reserve(b, n);
    if (n > 0) memcpy(b->data + b->len, s, n);
    b->len += n;
    b->data[b->len] = '\0';
}

static void vfs_buf_append(VfsBuf *b, const char *s) {
    vfs_buf_append_n(b, s, strlen(s));
}

static void vfs_buf_putc(VfsBuf *b, char ch) {
    vfs_buf_reserve(b, 1);
    b->data[b->len++] = ch;
    b->data[b->len] = '\0';
}

static char *vfs_trim_inplace(char *s) {
    while (*s && isspace((unsigned char)*s)) s++;
    size_t n = strlen(s);
    while (n > 0 && isspace((unsigned char)s[n - 1])) s[--n] = '\0';
    return s;
}

/* ============================================================================
 * HTML SSR Template Engine (XSS-safe by default)
 *   {{key}}                      -> HTML-escaped value from data
 *   {{{key}}}                    -> raw unescaped HTML from data
 *   {{#if key}}...{{else}}...{{/if}} -> conditional block
 * ============================================================================ */

static int vfs_truthy(VroteStrMap *data, const char *key) {
    if (!data || !vrote_rt_strmap_has(data, key)) return 0;
    char *v = vrote_rt_strmap_get(data, key, "");
    int ok = !(v[0] == '\0' || strcmp(v, "false") == 0 || strcmp(v, "0") == 0);
    free(v);
    return ok;
}

static void vfs_render_range(const char *src, size_t len, VroteStrMap *data, VfsBuf *out) {
    size_t i = 0;
    while (i < len) {
        if (i + 3 <= len && src[i] == '{' && src[i + 1] == '{' && src[i + 2] == '{') {
            const char *end = strstr(src + i + 3, "}}}");
            if (!end || (size_t)(end - src) >= len) {
                vfs_buf_putc(out, src[i++]);
                continue;
            }
            char *kraw = vfs_strndup(src + i + 3, (size_t)(end - (src + i + 3)));
            char *key = vfs_trim_inplace(kraw);
            char *val = vrote_rt_strmap_get(data, key, "");
            vfs_buf_append(out, val);
            free(val);
            free(kraw);
            i = (size_t)((end + 3) - src);
            continue;
        }
        if (i + 2 <= len && src[i] == '{' && src[i + 1] == '{') {
            const char *end = strstr(src + i + 2, "}}");
            if (!end || (size_t)(end - src) >= len) {
                vfs_buf_putc(out, src[i++]);
                continue;
            }
            char *tag = vfs_strndup(src + i + 2, (size_t)(end - (src + i + 2)));
            char *trimmed = vfs_trim_inplace(tag);
            size_t tag_end = (size_t)((end + 2) - src);

            if (strncmp(trimmed, "#if ", 4) == 0) {
                char *key = vfs_trim_inplace(trimmed + 4);
                /* Find matching {{else}} and {{/if}} with nesting support */
                int depth = 1;
                size_t scan = tag_end;
                size_t else_pos = len, else_end = len, close_pos = len, close_end = len;
                while (scan < len && depth > 0) {
                    if (scan + 2 <= len && src[scan] == '{' && src[scan + 1] == '{') {
                        const char *te = strstr(src + scan + 2, "}}");
                        if (!te || (size_t)(te - src) >= len) { scan++; continue; }
                        char *inner = vfs_strndup(src + scan + 2, (size_t)(te - (src + scan + 2)));
                        char *it = vfs_trim_inplace(inner);
                        size_t tend = (size_t)((te + 2) - src);
                        if (strncmp(it, "#if ", 4) == 0) {
                            depth++;
                        } else if (strcmp(it, "/if") == 0) {
                            depth--;
                            if (depth == 0) {
                                close_pos = scan;
                                close_end = tend;
                            }
                        } else if (depth == 1 && strcmp(it, "else") == 0 && else_pos == len) {
                            else_pos = scan;
                            else_end = tend;
                        }
                        free(inner);
                        scan = tend;
                    } else {
                        scan++;
                    }
                }
                if (close_pos == len) {
                    free(tag);
                    i = tag_end;
                    continue;
                }
                if (vfs_truthy(data, key)) {
                    size_t stop = else_pos < close_pos ? else_pos : close_pos;
                    vfs_render_range(src + tag_end, stop - tag_end, data, out);
                } else if (else_pos < close_pos) {
                    vfs_render_range(src + else_end, close_pos - else_end, data, out);
                }
                free(tag);
                i = close_end;
                continue;
            }

            char *val = vrote_rt_strmap_get(data, trimmed, "");
            char *esc = vrote_rt_html_escape(val);
            vfs_buf_append(out, esc);
            free(esc);
            free(val);
            free(tag);
            i = tag_end;
            continue;
        }
        vfs_buf_putc(out, src[i++]);
    }
}

char *vrote_rt_tmpl_render(const char *tmpl, VroteStrMap *data) {
    VfsBuf out;
    vfs_buf_init(&out, tmpl ? strlen(tmpl) + 64 : 64);
    if (tmpl) vfs_render_range(tmpl, strlen(tmpl), data, &out);
    return out.data;
}

char *vrote_rt_tmpl_render_file(const char *path, VroteStrMap *data) {
    char *content = vrote_rt_file_read(path);
    char *rendered = vrote_rt_tmpl_render(content, data);
    free(content);
    return rendered;
}

/* ============================================================================
 * .env File Loader (dotenv_load)
 * ============================================================================ */

VroteStrMap *vrote_rt_dotenv_load(const char *path) {
    VroteStrMap *m = vrote_rt_strmap_new();
    char *content = vrote_rt_file_read(path);
    char *p = content;
    while (*p) {
        char *nl = strchr(p, '\n');
        if (nl) *nl = '\0';
        char *line = vfs_trim_inplace(p);
        if (line[0] != '\0' && line[0] != '#') {
            char *eq = strchr(line, '=');
            if (eq) {
                *eq = '\0';
                char *k = vfs_trim_inplace(line);
                char *v = vfs_trim_inplace(eq + 1);
                size_t vl = strlen(v);
                if (vl >= 2 && ((v[0] == '"' && v[vl - 1] == '"') || (v[0] == '\'' && v[vl - 1] == '\''))) {
                    v[vl - 1] = '\0';
                    v++;
                }
                vrote_rt_strmap_set(m, k, v);
            }
        }
        if (!nl) break;
        p = nl + 1;
    }
    free(content);
    return m;
}

/* ============================================================================
 * Thread-Safe Fixed-Window Rate Limiter (ratelimit)
 * ============================================================================ */

typedef struct {
    char *key;
    int64_t window_start_ms;
    int64_t count;
} VfsRlEntry;

typedef struct {
    int64_t max_reqs;
    int64_t window_ms;
    VfsRlEntry *entries;
    size_t len;
    size_t cap;
    pthread_mutex_t mu;
} VroteRateLimit;

VroteRateLimit *vrote_rt_rl_new(int64_t max_reqs, int64_t window_ms) {
    VroteRateLimit *rl = (VroteRateLimit *)vfs_xcalloc(1, sizeof(VroteRateLimit));
    rl->max_reqs = max_reqs > 0 ? max_reqs : 1;
    rl->window_ms = window_ms > 0 ? window_ms : 1000;
    pthread_mutex_init(&rl->mu, NULL);
    return rl;
}

void vrote_rt_rl_free(VroteRateLimit *rl) {
    if (!rl) return;
    for (size_t i = 0; i < rl->len; i++) free(rl->entries[i].key);
    free(rl->entries);
    pthread_mutex_destroy(&rl->mu);
    free(rl);
}

int64_t vrote_rt_rl_allow(VroteRateLimit *rl, const char *key) {
    if (!rl) return 1;
    int64_t now = vrote_rt_now_ms();
    pthread_mutex_lock(&rl->mu);
    for (size_t i = 0; i < rl->len; i++) {
        if (strcmp(rl->entries[i].key, key) == 0) {
            if (now - rl->entries[i].window_start_ms >= rl->window_ms) {
                rl->entries[i].window_start_ms = now;
                rl->entries[i].count = 1;
                pthread_mutex_unlock(&rl->mu);
                return 1;
            }
            if (rl->entries[i].count < rl->max_reqs) {
                rl->entries[i].count++;
                pthread_mutex_unlock(&rl->mu);
                return 1;
            }
            pthread_mutex_unlock(&rl->mu);
            return 0;
        }
    }
    if (rl->len == rl->cap) {
        size_t ncap = rl->cap ? rl->cap * 2 : 32;
        rl->entries = (VfsRlEntry *)vfs_xrealloc(rl->entries, ncap * sizeof(VfsRlEntry));
        rl->cap = ncap;
    }
    rl->entries[rl->len].key = vfs_strdup(key);
    rl->entries[rl->len].window_start_ms = now;
    rl->entries[rl->len].count = 1;
    rl->len++;
    pthread_mutex_unlock(&rl->mu);
    return 1;
}

/* ============================================================================
 * Structured HTTP Access Logger
 * ============================================================================ */

void vrote_rt_http_log_request(VroteHTTPReq *req, int64_t status) {
    char *m = vrote_rt_http_method(req);
    char *p = vrote_rt_http_path(req);
    char *ip = vrote_rt_http_client_ip(req);
    int64_t ms = vrote_rt_http_elapsed_ms(req);
    char buf[512];
    snprintf(buf, sizeof(buf), "%s %s -> %lld (%lldms) ip=%s", m, p, (long long)status, (long long)ms, ip);
    vrote_rt_log_info(buf);
    free(m);
    free(p);
    free(ip);
}

/* ============================================================================
 * RFC 6455 WebSocket Server (pure C SHA-1 + Base64 + masked frame codec)
 * ============================================================================ */

static inline uint32_t vfs_rol(uint32_t v, int b) {
    return (v << b) | (v >> (32 - b));
}

static void vfs_sha1(const uint8_t *msg, size_t len, uint8_t out[20]) {
    uint32_t h0 = 0x67452301, h1 = 0xEFCDAB89, h2 = 0x98BADCFE, h3 = 0x10325476, h4 = 0xC3D2E1F0;
    size_t padded = ((len + 9 + 63) / 64) * 64;
    uint8_t *buf = (uint8_t *)vfs_xcalloc(padded, 1);
    memcpy(buf, msg, len);
    buf[len] = 0x80;
    uint64_t bits = (uint64_t)len * 8;
    for (int i = 0; i < 8; i++) buf[padded - 1 - i] = (uint8_t)(bits >> (i * 8));

    for (size_t off = 0; off < padded; off += 64) {
        uint32_t w[80];
        for (int i = 0; i < 16; i++) {
            w[i] = ((uint32_t)buf[off + i * 4] << 24) | ((uint32_t)buf[off + i * 4 + 1] << 16) |
                   ((uint32_t)buf[off + i * 4 + 2] << 8) | buf[off + i * 4 + 3];
        }
        for (int i = 16; i < 80; i++) w[i] = vfs_rol(w[i - 3] ^ w[i - 8] ^ w[i - 14] ^ w[i - 16], 1);
        uint32_t a = h0, b = h1, c = h2, d = h3, e = h4;
        for (int i = 0; i < 80; i++) {
            uint32_t f, k;
            if (i < 20)      { f = (b & c) | ((~b) & d); k = 0x5A827999; }
            else if (i < 40) { f = b ^ c ^ d;            k = 0x6ED9EBA1; }
            else if (i < 60) { f = (b & c) | (b & d) | (c & d); k = 0x8F1BBCDC; }
            else             { f = b ^ c ^ d;            k = 0xCA62C1D6; }
            uint32_t tmp = vfs_rol(a, 5) + f + e + k + w[i];
            e = d; d = c; c = vfs_rol(b, 30); b = a; a = tmp;
        }
        h0 += a; h1 += b; h2 += c; h3 += d; h4 += e;
    }
    free(buf);
    uint32_t hs[5] = {h0, h1, h2, h3, h4};
    for (int i = 0; i < 5; i++) {
        out[i * 4]     = (uint8_t)(hs[i] >> 24);
        out[i * 4 + 1] = (uint8_t)(hs[i] >> 16);
        out[i * 4 + 2] = (uint8_t)(hs[i] >> 8);
        out[i * 4 + 3] = (uint8_t)hs[i];
    }
}

static void vfs_b64_20(const uint8_t in[20], char out[32]) {
    static const char tbl[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    size_t o = 0;
    for (size_t i = 0; i < 20; i += 3) {
        uint32_t v = (uint32_t)in[i] << 16;
        if (i + 1 < 20) v |= (uint32_t)in[i + 1] << 8;
        if (i + 2 < 20) v |= (uint32_t)in[i + 2];
        out[o++] = tbl[(v >> 18) & 0x3F];
        out[o++] = tbl[(v >> 12) & 0x3F];
        out[o++] = (i + 1 < 20) ? tbl[(v >> 6) & 0x3F] : '=';
        out[o++] = (i + 2 < 20) ? tbl[v & 0x3F] : '=';
    }
    out[o] = '\0';
}

static int vfs_send_all(int fd, const uint8_t *buf, size_t len) {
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

static int vfs_recv_all(int fd, uint8_t *buf, size_t len) {
    size_t got = 0;
    while (got < len) {
        ssize_t n = recv(fd, buf + got, len - got, 0);
        if (n <= 0) {
            if (n < 0 && errno == EINTR) continue;
            return -1;
        }
        got += (size_t)n;
    }
    return 0;
}

typedef struct {
    int fd;
    int open;
} VroteWSConn;

int64_t vrote_rt_ws_is_upgrade(VroteHTTPReq *req) {
    char *u = vrote_rt_http_header(req, "upgrade");
    int ok = (strcasecmp(u, "websocket") == 0);
    free(u);
    return ok ? 1 : 0;
}

VroteWSConn *vrote_rt_ws_accept(VroteHTTPReq *req) {
    VroteWSConn *ws = (VroteWSConn *)vfs_xcalloc(1, sizeof(VroteWSConn));
    ws->fd = -1;
    ws->open = 0;

    char *key = vrote_rt_http_header(req, "sec-websocket-key");
    if (key[0] == '\0') { free(key); return ws; }

    int fd = vrote_rt_http_hijack_fd(req);
    if (fd < 0) { free(key); return ws; }

    static const char guid[] = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11";
    size_t kl = strlen(key);
    uint8_t *concat = (uint8_t *)vfs_xmalloc(kl + sizeof(guid));
    memcpy(concat, key, kl);
    memcpy(concat + kl, guid, sizeof(guid) - 1);
    free(key);

    uint8_t digest[20];
    vfs_sha1(concat, kl + sizeof(guid) - 1, digest);
    free(concat);

    char accept_b64[32];
    vfs_b64_20(digest, accept_b64);

    char resp[256];
    int n = snprintf(resp, sizeof(resp),
        "HTTP/1.1 101 Switching Protocols\r\n"
        "Upgrade: websocket\r\n"
        "Connection: Upgrade\r\n"
        "Sec-WebSocket-Accept: %s\r\n\r\n", accept_b64);
    if (n > 0 && vfs_send_all(fd, (const uint8_t *)resp, (size_t)n) == 0) {
        ws->fd = fd;
        ws->open = 1;
    } else {
        close(fd);
    }
    return ws;
}

int64_t vrote_rt_ws_is_open(VroteWSConn *ws) {
    return (ws && ws->open) ? 1 : 0;
}

static int64_t vfs_ws_send_frame(VroteWSConn *ws, uint8_t opcode, const uint8_t *payload, size_t len) {
    if (!ws || !ws->open) return 0;
    uint8_t hdr[10];
    size_t hlen = 0;
    hdr[hlen++] = (uint8_t)(0x80 | opcode);
    if (len < 126) {
        hdr[hlen++] = (uint8_t)len;
    } else if (len < 65536) {
        hdr[hlen++] = 126;
        hdr[hlen++] = (uint8_t)((len >> 8) & 0xFF);
        hdr[hlen++] = (uint8_t)(len & 0xFF);
    } else {
        hdr[hlen++] = 127;
        for (int i = 7; i >= 0; i--) hdr[hlen++] = (uint8_t)((len >> (i * 8)) & 0xFF);
    }
    if (vfs_send_all(ws->fd, hdr, hlen) != 0 || (len > 0 && vfs_send_all(ws->fd, payload, len) != 0)) {
        ws->open = 0;
        return 0;
    }
    return 1;
}

int64_t vrote_rt_ws_send_text(VroteWSConn *ws, const char *msg) {
    if (!msg) msg = "";
    return vfs_ws_send_frame(ws, 0x1, (const uint8_t *)msg, strlen(msg));
}

char *vrote_rt_ws_recv_text(VroteWSConn *ws) {
    if (!ws || !ws->open) return vfs_strdup("");
    for (;;) {
        uint8_t hdr[2];
        if (vfs_recv_all(ws->fd, hdr, 2) != 0) {
            ws->open = 0;
            return vfs_strdup("");
        }
        uint8_t opcode = hdr[0] & 0x0F;
        int masked = (hdr[1] & 0x80) != 0;
        uint64_t len = hdr[1] & 0x7F;
        if (len == 126) {
            uint8_t ext[2];
            if (vfs_recv_all(ws->fd, ext, 2) != 0) { ws->open = 0; return vfs_strdup(""); }
            len = ((uint64_t)ext[0] << 8) | ext[1];
        } else if (len == 127) {
            uint8_t ext[8];
            if (vfs_recv_all(ws->fd, ext, 8) != 0) { ws->open = 0; return vfs_strdup(""); }
            len = 0;
            for (int i = 0; i < 8; i++) len = (len << 8) | ext[i];
        }
        if (len > 16 * 1024 * 1024) { ws->open = 0; return vfs_strdup(""); }

        uint8_t mask[4] = {0, 0, 0, 0};
        if (masked && vfs_recv_all(ws->fd, mask, 4) != 0) { ws->open = 0; return vfs_strdup(""); }

        uint8_t *payload = (uint8_t *)vfs_xmalloc((size_t)len + 1);
        if (len > 0 && vfs_recv_all(ws->fd, payload, (size_t)len) != 0) {
            free(payload);
            ws->open = 0;
            return vfs_strdup("");
        }
        if (masked) {
            for (uint64_t i = 0; i < len; i++) payload[i] ^= mask[i & 3];
        }
        payload[len] = '\0';

        if (opcode == 0x8) { /* Close */
            vfs_ws_send_frame(ws, 0x8, NULL, 0);
            ws->open = 0;
            free(payload);
            return vfs_strdup("");
        }
        if (opcode == 0x9) { /* Ping -> Pong */
            vfs_ws_send_frame(ws, 0xA, payload, (size_t)len);
            free(payload);
            continue;
        }
        if (opcode == 0xA) { /* Pong -> ignore */
            free(payload);
            continue;
        }
        return (char *)payload;
    }
}

void vrote_rt_ws_close(VroteWSConn *ws) {
    if (!ws) return;
    if (ws->open) {
        vfs_ws_send_frame(ws, 0x8, NULL, 0);
        ws->open = 0;
    }
    if (ws->fd >= 0) close(ws->fd);
    free(ws);
}
