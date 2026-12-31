/*
 * vrote_pro.c — Production backend extensions for vrote:
 *   - Thread-safe structured JSON logging (log_info / log_warn / log_error)
 *   - Outgoing HTTP/1.1 client (http_get / http_post / http_last_status,
 *     supporting Content-Length and Transfer-Encoding: chunked)
 *   - SQLite3 embedded database (guarded by -DVROTE_ENABLE_SQLITE so non-DB
 *     programs have zero dependency on libsqlite3)
 */

#include <arpa/inet.h>
#include <ctype.h>
#include <errno.h>
#include <netdb.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

static void *vp_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) {
        fprintf(stderr, "vrote runtime error: out of memory\n");
        exit(1);
    }
    return p;
}

static void *vp_xcalloc(size_t c, size_t s) {
    void *p = calloc(c ? c : 1, s ? s : 1);
    if (!p) {
        fprintf(stderr, "vrote runtime error: out of memory\n");
        exit(1);
    }
    return p;
}

static void *vp_xrealloc(void *p, size_t n) {
    void *q = realloc(p, n ? n : 1);
    if (!q) {
        fprintf(stderr, "vrote runtime error: out of memory\n");
        exit(1);
    }
    return q;
}

static char *vp_strdup(const char *s) {
    if (!s) s = "";
    size_t n = strlen(s);
    char *out = (char *)vp_xmalloc(n + 1);
    memcpy(out, s, n + 1);
    return out;
}

typedef struct {
    char *data;
    size_t len;
    size_t cap;
} VpBuf;

static void vp_buf_init(VpBuf *b, size_t cap) {
    b->cap = cap > 0 ? cap : 64;
    b->data = (char *)vp_xmalloc(b->cap);
    b->len = 0;
    b->data[0] = '\0';
}

static void vp_buf_reserve(VpBuf *b, size_t extra) {
    if (b->len + extra + 1 <= b->cap) return;
    size_t ncap = b->cap;
    while (ncap < b->len + extra + 1) ncap *= 2;
    b->data = (char *)vp_xrealloc(b->data, ncap);
    b->cap = ncap;
}

static void vp_buf_append_n(VpBuf *b, const char *s, size_t n) {
    vp_buf_reserve(b, n);
    if (n > 0) memcpy(b->data + b->len, s, n);
    b->len += n;
    b->data[b->len] = '\0';
}

static void vp_buf_append(VpBuf *b, const char *s) {
    vp_buf_append_n(b, s, strlen(s));
}

static void vp_buf_putc(VpBuf *b, char ch) {
    vp_buf_reserve(b, 1);
    b->data[b->len++] = ch;
    b->data[b->len] = '\0';
}

static void vp_json_escape(VpBuf *b, const char *s) {
    vp_buf_putc(b, '"');
    for (const unsigned char *p = (const unsigned char *)(s ? s : ""); *p; p++) {
        switch (*p) {
        case '"':  vp_buf_append(b, "\\\""); break;
        case '\\': vp_buf_append(b, "\\\\"); break;
        case '\b': vp_buf_append(b, "\\b"); break;
        case '\f': vp_buf_append(b, "\\f"); break;
        case '\n': vp_buf_append(b, "\\n"); break;
        case '\r': vp_buf_append(b, "\\r"); break;
        case '\t': vp_buf_append(b, "\\t"); break;
        default:
            if (*p < 0x20) {
                char hex[8];
                snprintf(hex, sizeof(hex), "\\u%04x", *p);
                vp_buf_append(b, hex);
            } else {
                vp_buf_putc(b, (char)*p);
            }
        }
    }
    vp_buf_putc(b, '"');
}

/* ============================================================================
 * Structured JSON Logging (thread-safe stderr JSONL)
 * ============================================================================ */

static pthread_mutex_t vp_log_mu = PTHREAD_MUTEX_INITIALIZER;

static void vp_log_emit(const char *level, const char *msg) {
    time_t now = time(NULL);
    struct tm utc;
    gmtime_r(&now, &utc);
    char ts[32];
    strftime(ts, sizeof(ts), "%Y-%m-%dT%H:%M:%SZ", &utc);

    VpBuf line;
    vp_buf_init(&line, 128);
    vp_buf_append(&line, "{\"ts\":\"");
    vp_buf_append(&line, ts);
    vp_buf_append(&line, "\",\"level\":\"");
    vp_buf_append(&line, level);
    vp_buf_append(&line, "\",\"msg\":");
    vp_json_escape(&line, msg);
    vp_buf_append(&line, "}\n");

    pthread_mutex_lock(&vp_log_mu);
    fwrite(line.data, 1, line.len, stderr);
    fflush(stderr);
    pthread_mutex_unlock(&vp_log_mu);
    free(line.data);
}

void vrote_rt_log_info(const char *msg)  { vp_log_emit("INFO", msg); }
void vrote_rt_log_warn(const char *msg)  { vp_log_emit("WARN", msg); }
void vrote_rt_log_error(const char *msg) { vp_log_emit("ERROR", msg); }

/* ============================================================================
 * Outgoing HTTP/1.1 Client (thread-local last status)
 * ============================================================================ */

static _Thread_local int64_t vp_last_http_status = -1;

int64_t vrote_rt_http_last_status(void) {
    return vp_last_http_status;
}

static int vp_send_all(int fd, const char *buf, size_t len) {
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

static char *vp_decode_chunked(const char *src, size_t len) {
    VpBuf out;
    vp_buf_init(&out, len);
    size_t pos = 0;
    while (pos < len) {
        const char *crlf = strstr(src + pos, "\r\n");
        if (!crlf) break;
        size_t chunk_size = strtoull(src + pos, NULL, 16);
        pos = (size_t)(crlf - src) + 2;
        if (chunk_size == 0) break;
        if (pos + chunk_size > len) chunk_size = len - pos;
        vp_buf_append_n(&out, src + pos, chunk_size);
        pos += chunk_size;
        if (pos + 2 <= len && src[pos] == '\r' && src[pos + 1] == '\n') pos += 2;
    }
    return out.data;
}

static char *vp_http_request(const char *method, const char *url, const char *content_type, const char *body) {
    vp_last_http_status = -1;
    if (!url || strncmp(url, "http://", 7) != 0) {
        return vp_strdup("");
    }
    const char *rest = url + 7;
    const char *slash = strchr(rest, '/');
    size_t hostport_len = slash ? (size_t)(slash - rest) : strlen(rest);
    const char *path = slash ? slash : "/";

    char *hostport = (char *)vp_xmalloc(hostport_len + 1);
    memcpy(hostport, rest, hostport_len);
    hostport[hostport_len] = '\0';

    char port_str[16] = "80";
    char *colon = strchr(hostport, ':');
    if (colon) {
        *colon = '\0';
        strncpy(port_str, colon + 1, sizeof(port_str) - 1);
        port_str[sizeof(port_str) - 1] = '\0';
    }

    struct addrinfo hints, *res = NULL;
    memset(&hints, 0, sizeof(hints));
    hints.ai_family = AF_UNSPEC;
    hints.ai_socktype = SOCK_STREAM;
    if (getaddrinfo(hostport, port_str, &hints, &res) != 0 || !res) {
        free(hostport);
        return vp_strdup("");
    }

    int fd = -1;
    for (struct addrinfo *ai = res; ai; ai = ai->ai_next) {
        fd = socket(ai->ai_family, ai->ai_socktype, ai->ai_protocol);
        if (fd < 0) continue;
        if (connect(fd, ai->ai_addr, ai->ai_addrlen) == 0) break;
        close(fd);
        fd = -1;
    }
    freeaddrinfo(res);
    if (fd < 0) {
        free(hostport);
        return vp_strdup("");
    }

    VpBuf req;
    vp_buf_init(&req, 256);
    vp_buf_append(&req, method);
    vp_buf_append(&req, " ");
    vp_buf_append(&req, path);
    vp_buf_append(&req, " HTTP/1.1\r\nHost: ");
    vp_buf_append(&req, hostport);
    if (strcmp(port_str, "80") != 0) {
        vp_buf_append(&req, ":");
        vp_buf_append(&req, port_str);
    }
    vp_buf_append(&req, "\r\nConnection: close\r\n");
    free(hostport);

    size_t blen = body ? strlen(body) : 0;
    if (content_type && content_type[0] != '\0') {
        vp_buf_append(&req, "Content-Type: ");
        vp_buf_append(&req, content_type);
        vp_buf_append(&req, "\r\n");
    }
    if (blen > 0 || strcmp(method, "POST") == 0) {
        char cl[64];
        snprintf(cl, sizeof(cl), "Content-Length: %zu\r\n", blen);
        vp_buf_append(&req, cl);
    }
    vp_buf_append(&req, "\r\n");

    int ok = (vp_send_all(fd, req.data, req.len) == 0);
    if (ok && blen > 0) ok = (vp_send_all(fd, body, blen) == 0);
    free(req.data);
    if (!ok) {
        close(fd);
        return vp_strdup("");
    }

    VpBuf resp;
    vp_buf_init(&resp, 4096);
    char chunk[4096];
    for (;;) {
        ssize_t n = recv(fd, chunk, sizeof(chunk), 0);
        if (n <= 0) break;
        vp_buf_append_n(&resp, chunk, (size_t)n);
    }
    close(fd);

    char *hdr_end = strstr(resp.data, "\r\n\r\n");
    if (!hdr_end) {
        free(resp.data);
        return vp_strdup("");
    }
    /* Parse status code from HTTP/1.x NNN ... */
    char *sp = strchr(resp.data, ' ');
    if (sp) vp_last_http_status = strtoll(sp + 1, NULL, 10);

    size_t hdr_len = (size_t)(hdr_end - resp.data);
    char *hdrs = (char *)vp_xmalloc(hdr_len + 1);
    memcpy(hdrs, resp.data, hdr_len);
    hdrs[hdr_len] = '\0';

    int is_chunked = (strcasestr(hdrs, "transfer-encoding: chunked") != NULL);
    free(hdrs);

    const char *raw_body = hdr_end + 4;
    size_t raw_blen = resp.len - (hdr_len + 4);
    char *out = is_chunked ? vp_decode_chunked(raw_body, raw_blen) : vp_strdup(raw_body);
    free(resp.data);
    return out;
}

char *vrote_rt_http_get(const char *url) {
    return vp_http_request("GET", url, NULL, NULL);
}

char *vrote_rt_http_post(const char *url, const char *content_type, const char *body) {
    return vp_http_request("POST", url, content_type, body);
}

/* ============================================================================
 * SQLite3 Embedded Database (compiled when -DVROTE_ENABLE_SQLITE is set)
 * ============================================================================ */

#ifdef VROTE_ENABLE_SQLITE
#include <sqlite3.h>

typedef struct {
    sqlite3 *conn;
} VroteDB;

typedef struct {
    sqlite3_stmt *stmt;
    int has_row;
} VroteRows;

VroteDB *vrote_rt_db_open(const char *path) {
    VroteDB *d = (VroteDB *)vp_xcalloc(1, sizeof(VroteDB));
    if (sqlite3_open(path, &d->conn) != SQLITE_OK) {
        fprintf(stderr, "vrote runtime error: db_open failed: %s\n", sqlite3_errmsg(d->conn));
        sqlite3_close(d->conn);
        free(d);
        exit(1);
    }
    sqlite3_busy_timeout(d->conn, 5000);
    if (strcmp(path, ":memory:") != 0) {
        sqlite3_exec(d->conn, "PRAGMA journal_mode=WAL;", NULL, NULL, NULL);
    }
    return d;
}

void vrote_rt_db_close(VroteDB *d) {
    if (!d) return;
    if (d->conn) sqlite3_close(d->conn);
    free(d);
}

char *vrote_rt_db_last_error(VroteDB *d) {
    if (!d || !d->conn) return vp_strdup("");
    return vp_strdup(sqlite3_errmsg(d->conn));
}

int64_t vrote_rt_db_changes(VroteDB *d) {
    return (d && d->conn) ? (int64_t)sqlite3_changes(d->conn) : 0;
}

int64_t vrote_rt_db_last_insert_id(VroteDB *d) {
    return (d && d->conn) ? (int64_t)sqlite3_last_insert_rowid(d->conn) : 0;
}

int64_t vrote_rt_db_exec(VroteDB *d, const char *sql) {
    if (!d || !d->conn) return 0;
    return sqlite3_exec(d->conn, sql, NULL, NULL, NULL) == SQLITE_OK ? 1 : 0;
}

static int64_t vp_db_exec_params(VroteDB *d, const char *sql, int n, const char **params) {
    if (!d || !d->conn) return 0;
    sqlite3_stmt *stmt = NULL;
    if (sqlite3_prepare_v2(d->conn, sql, -1, &stmt, NULL) != SQLITE_OK) return 0;
    for (int i = 0; i < n; i++) {
        sqlite3_bind_text(stmt, i + 1, params[i], -1, SQLITE_TRANSIENT);
    }
    int rc = sqlite3_step(stmt);
    sqlite3_finalize(stmt);
    return (rc == SQLITE_DONE || rc == SQLITE_ROW) ? 1 : 0;
}

int64_t vrote_rt_db_exec_1(VroteDB *d, const char *sql, const char *p1) {
    const char *p[1] = {p1};
    return vp_db_exec_params(d, sql, 1, p);
}

int64_t vrote_rt_db_exec_2(VroteDB *d, const char *sql, const char *p1, const char *p2) {
    const char *p[2] = {p1, p2};
    return vp_db_exec_params(d, sql, 2, p);
}

int64_t vrote_rt_db_exec_3(VroteDB *d, const char *sql, const char *p1, const char *p2, const char *p3) {
    const char *p[3] = {p1, p2, p3};
    return vp_db_exec_params(d, sql, 3, p);
}

static VroteRows *vp_db_query_params(VroteDB *d, const char *sql, int n, const char **params) {
    VroteRows *r = (VroteRows *)vp_xcalloc(1, sizeof(VroteRows));
    if (!d || !d->conn) return r;
    sqlite3_stmt *stmt = NULL;
    if (sqlite3_prepare_v2(d->conn, sql, -1, &stmt, NULL) != SQLITE_OK) return r;
    for (int i = 0; i < n; i++) {
        sqlite3_bind_text(stmt, i + 1, params[i], -1, SQLITE_TRANSIENT);
    }
    r->stmt = stmt;
    return r;
}

VroteRows *vrote_rt_db_query(VroteDB *d, const char *sql) {
    return vp_db_query_params(d, sql, 0, NULL);
}

VroteRows *vrote_rt_db_query_1(VroteDB *d, const char *sql, const char *p1) {
    const char *p[1] = {p1};
    return vp_db_query_params(d, sql, 1, p);
}

VroteRows *vrote_rt_db_query_2(VroteDB *d, const char *sql, const char *p1, const char *p2) {
    const char *p[2] = {p1, p2};
    return vp_db_query_params(d, sql, 2, p);
}

int64_t vrote_rt_rows_next(VroteRows *r) {
    if (!r || !r->stmt) return 0;
    int rc = sqlite3_step(r->stmt);
    r->has_row = (rc == SQLITE_ROW);
    return r->has_row ? 1 : 0;
}

int64_t vrote_rt_rows_col_count(VroteRows *r) {
    return (r && r->stmt) ? (int64_t)sqlite3_column_count(r->stmt) : 0;
}

int64_t vrote_rt_rows_col_int(VroteRows *r, int64_t col) {
    return (r && r->stmt && r->has_row) ? (int64_t)sqlite3_column_int64(r->stmt, (int)col) : 0;
}

double vrote_rt_rows_col_float(VroteRows *r, int64_t col) {
    return (r && r->stmt && r->has_row) ? sqlite3_column_double(r->stmt, (int)col) : 0.0;
}

char *vrote_rt_rows_col_str(VroteRows *r, int64_t col) {
    if (!r || !r->stmt || !r->has_row) return vp_strdup("");
    const unsigned char *txt = sqlite3_column_text(r->stmt, (int)col);
    return vp_strdup(txt ? (const char *)txt : "");
}

void vrote_rt_rows_free(VroteRows *r) {
    if (!r) return;
    if (r->stmt) sqlite3_finalize(r->stmt);
    free(r);
}

char *vrote_rt_db_to_json(VroteDB *d, const char *sql) {
    VpBuf out;
    vp_buf_init(&out, 256);
    vp_buf_putc(&out, '[');
    if (!d || !d->conn) {
        vp_buf_putc(&out, ']');
        return out.data;
    }
    sqlite3_stmt *stmt = NULL;
    if (sqlite3_prepare_v2(d->conn, sql, -1, &stmt, NULL) != SQLITE_OK) {
        vp_buf_putc(&out, ']');
        return out.data;
    }
    int ncols = sqlite3_column_count(stmt);
    int first = 1;
    while (sqlite3_step(stmt) == SQLITE_ROW) {
        if (!first) vp_buf_putc(&out, ',');
        first = 0;
        vp_buf_putc(&out, '{');
        for (int i = 0; i < ncols; i++) {
            if (i > 0) vp_buf_putc(&out, ',');
            vp_json_escape(&out, sqlite3_column_name(stmt, i));
            vp_buf_putc(&out, ':');
            int t = sqlite3_column_type(stmt, i);
            char num[64];
            switch (t) {
            case SQLITE_INTEGER:
                snprintf(num, sizeof(num), "%lld", (long long)sqlite3_column_int64(stmt, i));
                vp_buf_append(&out, num);
                break;
            case SQLITE_FLOAT:
                snprintf(num, sizeof(num), "%.10g", sqlite3_column_double(stmt, i));
                vp_buf_append(&out, num);
                break;
            case SQLITE_NULL:
                vp_buf_append(&out, "null");
                break;
            default: {
                const unsigned char *txt = sqlite3_column_text(stmt, i);
                vp_json_escape(&out, txt ? (const char *)txt : "");
                break;
            }
            }
        }
        vp_buf_putc(&out, '}');
    }
    sqlite3_finalize(stmt);
    vp_buf_putc(&out, ']');
    return out.data;
}
#endif
