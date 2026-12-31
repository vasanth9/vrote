/*
 * vrote_sec.c — Zero-dependency security, encoding, JWT, assertions,
 * and thread-safe TTL cache runtime for vrote.
 *
 * Pure portable C (FIPS 180-4 SHA-256, RFC 2104 HMAC-SHA256, Base64/Base64URL,
 * HS256 JWT, constant-time compare, CSPRNG hex, pthread-safe TTL cache).
 */

#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/time.h>

static void *vs_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) {
        fprintf(stderr, "vrote runtime error: out of memory\n");
        exit(1);
    }
    return p;
}

static void *vs_xcalloc(size_t c, size_t s) {
    void *p = calloc(c ? c : 1, s ? s : 1);
    if (!p) {
        fprintf(stderr, "vrote runtime error: out of memory\n");
        exit(1);
    }
    return p;
}

static char *vs_strdup(const char *s) {
    if (!s) s = "";
    size_t n = strlen(s);
    char *out = (char *)vs_xmalloc(n + 1);
    memcpy(out, s, n + 1);
    return out;
}

static char *vs_hex(const uint8_t *data, size_t len) {
    static const char hex[] = "0123456789abcdef";
    char *out = (char *)vs_xmalloc(len * 2 + 1);
    for (size_t i = 0; i < len; i++) {
        out[i * 2] = hex[(data[i] >> 4) & 0xF];
        out[i * 2 + 1] = hex[data[i] & 0xF];
    }
    out[len * 2] = '\0';
    return out;
}

/* ============================================================================
 * Assertions & Constant-Time Comparison
 * ============================================================================ */

void vrote_rt_assert(int64_t cond, const char *msg) {
    if (!cond) {
        fprintf(stderr, "vrote assertion failed: %s\n", msg ? msg : "");
        exit(1);
    }
}

int64_t vrote_rt_secure_eq(const char *a, const char *b) {
    if (!a) a = "";
    if (!b) b = "";
    size_t la = strlen(a);
    size_t lb = strlen(b);
    size_t maxl = la > lb ? la : lb;
    uint8_t diff = (uint8_t)(la != lb);
    for (size_t i = 0; i < maxl; i++) {
        uint8_t ca = i < la ? (uint8_t)a[i] : 0;
        uint8_t cb = i < lb ? (uint8_t)b[i] : 0;
        diff |= (uint8_t)(ca ^ cb);
    }
    return diff == 0 ? 1 : 0;
}

/* ============================================================================
 * CSPRNG Random Hex Token
 * ============================================================================ */

char *vrote_rt_random_hex(int64_t nbytes) {
    if (nbytes < 0) nbytes = 0;
    if (nbytes > 1024) nbytes = 1024;
    uint8_t *buf = (uint8_t *)vs_xmalloc((size_t)(nbytes ? nbytes : 1));
#if defined(__APPLE__) || defined(__FreeBSD__) || defined(__OpenBSD__) || defined(__NetBSD__)
    arc4random_buf(buf, (size_t)nbytes);
#else
    FILE *f = fopen("/dev/urandom", "rb");
    if (f) {
        (void)fread(buf, 1, (size_t)nbytes, f);
        fclose(f);
    } else {
        memset(buf, 0, (size_t)nbytes);
    }
#endif
    char *hex = vs_hex(buf, (size_t)nbytes);
    free(buf);
    return hex;
}

/* ============================================================================
 * SHA-256 (FIPS 180-4) & HMAC-SHA256 (RFC 2104)
 * ============================================================================ */

typedef struct {
    uint32_t state[8];
    uint64_t bitlen;
    uint8_t data[64];
    size_t datalen;
} VsSha256;

static const uint32_t vs_k256[64] = {
    0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,
    0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
    0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,
    0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
    0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,
    0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
    0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,
    0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2
};

static inline uint32_t vs_rotr(uint32_t x, uint32_t n) {
    return (x >> n) | (x << (32 - n));
}

static void vs_sha256_transform(VsSha256 *ctx, const uint8_t data[64]) {
    uint32_t m[64];
    for (int i = 0; i < 16; i++) {
        m[i] = ((uint32_t)data[i * 4] << 24) | ((uint32_t)data[i * 4 + 1] << 16) |
               ((uint32_t)data[i * 4 + 2] << 8) | ((uint32_t)data[i * 4 + 3]);
    }
    for (int i = 16; i < 64; i++) {
        uint32_t s0 = vs_rotr(m[i - 15], 7) ^ vs_rotr(m[i - 15], 18) ^ (m[i - 15] >> 3);
        uint32_t s1 = vs_rotr(m[i - 2], 17) ^ vs_rotr(m[i - 2], 19) ^ (m[i - 2] >> 10);
        m[i] = m[i - 16] + s0 + m[i - 7] + s1;
    }
    uint32_t a = ctx->state[0], b = ctx->state[1], c = ctx->state[2], d = ctx->state[3];
    uint32_t e = ctx->state[4], f = ctx->state[5], g = ctx->state[6], h = ctx->state[7];
    for (int i = 0; i < 64; i++) {
        uint32_t S1 = vs_rotr(e, 6) ^ vs_rotr(e, 11) ^ vs_rotr(e, 25);
        uint32_t ch = (e & f) ^ ((~e) & g);
        uint32_t t1 = h + S1 + ch + vs_k256[i] + m[i];
        uint32_t S0 = vs_rotr(a, 2) ^ vs_rotr(a, 13) ^ vs_rotr(a, 22);
        uint32_t maj = (a & b) ^ (a & c) ^ (b & c);
        uint32_t t2 = S0 + maj;
        h = g; g = f; f = e; e = d + t1;
        d = c; c = b; b = a; a = t1 + t2;
    }
    ctx->state[0] += a; ctx->state[1] += b; ctx->state[2] += c; ctx->state[3] += d;
    ctx->state[4] += e; ctx->state[5] += f; ctx->state[6] += g; ctx->state[7] += h;
}

static void vs_sha256_init(VsSha256 *ctx) {
    ctx->datalen = 0;
    ctx->bitlen = 0;
    ctx->state[0] = 0x6a09e667; ctx->state[1] = 0xbb67ae85;
    ctx->state[2] = 0x3c6ef372; ctx->state[3] = 0xa54ff53a;
    ctx->state[4] = 0x510e527f; ctx->state[5] = 0x9b05688c;
    ctx->state[6] = 0x1f83d9ab; ctx->state[7] = 0x5be0cd19;
}

static void vs_sha256_update(VsSha256 *ctx, const uint8_t *data, size_t len) {
    for (size_t i = 0; i < len; i++) {
        ctx->data[ctx->datalen++] = data[i];
        if (ctx->datalen == 64) {
            vs_sha256_transform(ctx, ctx->data);
            ctx->bitlen += 512;
            ctx->datalen = 0;
        }
    }
}

static void vs_sha256_final(VsSha256 *ctx, uint8_t hash[32]) {
    size_t i = ctx->datalen;
    if (ctx->datalen < 56) {
        ctx->data[i++] = 0x80;
        while (i < 56) ctx->data[i++] = 0x00;
    } else {
        ctx->data[i++] = 0x80;
        while (i < 64) ctx->data[i++] = 0x00;
        vs_sha256_transform(ctx, ctx->data);
        memset(ctx->data, 0, 56);
    }
    ctx->bitlen += (uint64_t)ctx->datalen * 8;
    for (int j = 0; j < 8; j++) {
        ctx->data[63 - j] = (uint8_t)(ctx->bitlen >> (j * 8));
    }
    vs_sha256_transform(ctx, ctx->data);
    for (int j = 0; j < 8; j++) {
        hash[j * 4]     = (uint8_t)((ctx->state[j] >> 24) & 0xff);
        hash[j * 4 + 1] = (uint8_t)((ctx->state[j] >> 16) & 0xff);
        hash[j * 4 + 2] = (uint8_t)((ctx->state[j] >> 8) & 0xff);
        hash[j * 4 + 3] = (uint8_t)(ctx->state[j] & 0xff);
    }
}

static void vs_sha256_raw(const uint8_t *data, size_t len, uint8_t out[32]) {
    VsSha256 ctx;
    vs_sha256_init(&ctx);
    vs_sha256_update(&ctx, data, len);
    vs_sha256_final(&ctx, out);
}

static void vs_hmac_sha256_raw(const uint8_t *key, size_t klen, const uint8_t *msg, size_t mlen, uint8_t out[32]) {
    uint8_t k_pad[64];
    memset(k_pad, 0, sizeof(k_pad));
    if (klen > 64) {
        vs_sha256_raw(key, klen, k_pad);
    } else if (klen > 0) {
        memcpy(k_pad, key, klen);
    }
    uint8_t ipad[64], opad[64];
    for (int i = 0; i < 64; i++) {
        ipad[i] = k_pad[i] ^ 0x36;
        opad[i] = k_pad[i] ^ 0x5c;
    }
    uint8_t inner[32];
    VsSha256 ctx;
    vs_sha256_init(&ctx);
    vs_sha256_update(&ctx, ipad, 64);
    vs_sha256_update(&ctx, msg, mlen);
    vs_sha256_final(&ctx, inner);

    vs_sha256_init(&ctx);
    vs_sha256_update(&ctx, opad, 64);
    vs_sha256_update(&ctx, inner, 32);
    vs_sha256_final(&ctx, out);
}

char *vrote_rt_sha256(const char *s) {
    if (!s) s = "";
    uint8_t hash[32];
    vs_sha256_raw((const uint8_t *)s, strlen(s), hash);
    return vs_hex(hash, 32);
}

char *vrote_rt_hmac_sha256(const char *key, const char *msg) {
    if (!key) key = "";
    if (!msg) msg = "";
    uint8_t mac[32];
    vs_hmac_sha256_raw((const uint8_t *)key, strlen(key), (const uint8_t *)msg, strlen(msg), mac);
    return vs_hex(mac, 32);
}

/* ============================================================================
 * Base64 & Base64URL Encode / Decode
 * ============================================================================ */

static char *vs_b64_encode_impl(const uint8_t *src, size_t len, int url_safe) {
    static const char std_tbl[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    static const char url_tbl[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
    const char *tbl = url_safe ? url_tbl : std_tbl;

    size_t cap = ((len + 2) / 3) * 4 + 1;
    char *out = (char *)vs_xmalloc(cap);
    size_t o = 0;
    for (size_t i = 0; i < len; i += 3) {
        uint32_t v = (uint32_t)src[i] << 16;
        if (i + 1 < len) v |= (uint32_t)src[i + 1] << 8;
        if (i + 2 < len) v |= (uint32_t)src[i + 2];

        out[o++] = tbl[(v >> 18) & 0x3F];
        out[o++] = tbl[(v >> 12) & 0x3F];
        if (i + 1 < len) out[o++] = tbl[(v >> 6) & 0x3F];
        else if (!url_safe) out[o++] = '=';
        if (i + 2 < len) out[o++] = tbl[v & 0x3F];
        else if (!url_safe) out[o++] = '=';
    }
    out[o] = '\0';
    return out;
}

static int vs_b64_val(unsigned char c) {
    if (c >= 'A' && c <= 'Z') return c - 'A';
    if (c >= 'a' && c <= 'z') return c - 'a' + 26;
    if (c >= '0' && c <= '9') return c - '0' + 52;
    if (c == '+' || c == '-') return 62;
    if (c == '/' || c == '_') return 63;
    return -1;
}

static char *vs_b64_decode_impl(const char *s) {
    if (!s) return vs_strdup("");
    size_t n = strlen(s);
    char *out = (char *)vs_xmalloc((n * 3) / 4 + 4);
    size_t o = 0;
    uint32_t buf = 0;
    int bits = 0;
    for (size_t i = 0; i < n; i++) {
        if (s[i] == '=' || s[i] == '\r' || s[i] == '\n' || s[i] == ' ') continue;
        int v = vs_b64_val((unsigned char)s[i]);
        if (v < 0) continue;
        buf = (buf << 6) | (uint32_t)v;
        bits += 6;
        if (bits >= 8) {
            bits -= 8;
            out[o++] = (char)((buf >> bits) & 0xFF);
        }
    }
    out[o] = '\0';
    return out;
}

char *vrote_rt_base64_encode(const char *s)    { return vs_b64_encode_impl((const uint8_t *)(s ? s : ""), s ? strlen(s) : 0, 0); }
char *vrote_rt_base64_decode(const char *s)    { return vs_b64_decode_impl(s); }
char *vrote_rt_base64url_encode(const char *s) { return vs_b64_encode_impl((const uint8_t *)(s ? s : ""), s ? strlen(s) : 0, 1); }
char *vrote_rt_base64url_decode(const char *s) { return vs_b64_decode_impl(s); }

/* ============================================================================
 * JWT (HS256) Sign / Verify / Decode Payload
 * ============================================================================ */

char *vrote_rt_jwt_sign(const char *payload_json, const char *secret) {
    static const char header[] = "{\"alg\":\"HS256\",\"typ\":\"JWT\"}";
    char *h_b64 = vs_b64_encode_impl((const uint8_t *)header, sizeof(header) - 1, 1);
    char *p_b64 = vs_b64_encode_impl((const uint8_t *)(payload_json ? payload_json : "{}"),
                                     payload_json ? strlen(payload_json) : 2, 1);

    size_t signing_len = strlen(h_b64) + 1 + strlen(p_b64);
    char *signing = (char *)vs_xmalloc(signing_len + 1);
    snprintf(signing, signing_len + 1, "%s.%s", h_b64, p_b64);
    free(h_b64);
    free(p_b64);

    uint8_t mac[32];
    vs_hmac_sha256_raw((const uint8_t *)(secret ? secret : ""), secret ? strlen(secret) : 0,
                       (const uint8_t *)signing, signing_len, mac);
    char *sig_b64 = vs_b64_encode_impl(mac, 32, 1);

    size_t tok_len = signing_len + 1 + strlen(sig_b64);
    char *token = (char *)vs_xmalloc(tok_len + 1);
    snprintf(token, tok_len + 1, "%s.%s", signing, sig_b64);
    free(signing);
    free(sig_b64);
    return token;
}

int64_t vrote_rt_jwt_verify(const char *token, const char *secret) {
    if (!token) return 0;
    const char *dot1 = strchr(token, '.');
    if (!dot1) return 0;
    const char *dot2 = strchr(dot1 + 1, '.');
    if (!dot2 || strchr(dot2 + 1, '.') != NULL) return 0;

    size_t signing_len = (size_t)(dot2 - token);
    uint8_t mac[32];
    vs_hmac_sha256_raw((const uint8_t *)(secret ? secret : ""), secret ? strlen(secret) : 0,
                       (const uint8_t *)token, signing_len, mac);
    char *expected = vs_b64_encode_impl(mac, 32, 1);
    int64_t ok = vrote_rt_secure_eq(expected, dot2 + 1);
    free(expected);
    return ok;
}

char *vrote_rt_jwt_payload(const char *token, const char *secret) {
    if (!vrote_rt_jwt_verify(token, secret)) return vs_strdup("");
    const char *dot1 = strchr(token, '.');
    const char *dot2 = strchr(dot1 + 1, '.');
    size_t plen = (size_t)(dot2 - (dot1 + 1));
    char *p_b64 = (char *)vs_xmalloc(plen + 1);
    memcpy(p_b64, dot1 + 1, plen);
    p_b64[plen] = '\0';
    char *decoded = vs_b64_decode_impl(p_b64);
    free(p_b64);
    return decoded;
}

/* ============================================================================
 * Thread-Safe TTL Cache: cache (string -> string with optional millisecond TTL)
 * ============================================================================ */

static int64_t vs_now_ms(void) {
    struct timeval tv;
    gettimeofday(&tv, NULL);
    return (int64_t)tv.tv_sec * 1000LL + (int64_t)(tv.tv_usec / 1000);
}

static uint64_t vs_fnv1a(const char *s) {
    uint64_t h = 14695981039346656037ULL;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        h ^= (uint64_t)*p;
        h *= 1099511628211ULL;
    }
    return h;
}

typedef struct {
    char **keys;
    char **vals;
    int64_t *expires_ms; /* 0 = no expiration */
    uint64_t *hashes;
    int64_t len;
    int64_t cap;
    pthread_mutex_t mu;
} VroteCache;

VroteCache *vrote_rt_cache_new(void) {
    VroteCache *c = (VroteCache *)vs_xmalloc(sizeof(VroteCache));
    c->cap = 32;
    c->len = 0;
    c->keys = (char **)vs_xcalloc((size_t)c->cap, sizeof(char *));
    c->vals = (char **)vs_xcalloc((size_t)c->cap, sizeof(char *));
    c->expires_ms = (int64_t *)vs_xcalloc((size_t)c->cap, sizeof(int64_t));
    c->hashes = (uint64_t *)vs_xcalloc((size_t)c->cap, sizeof(uint64_t));
    pthread_mutex_init(&c->mu, NULL);
    return c;
}

void vrote_rt_cache_free(VroteCache *c) {
    if (!c) return;
    for (int64_t i = 0; i < c->cap; i++) {
        free(c->keys[i]);
        free(c->vals[i]);
    }
    free(c->keys);
    free(c->vals);
    free(c->expires_ms);
    free(c->hashes);
    pthread_mutex_destroy(&c->mu);
    free(c);
}

static void vs_cache_rehash(VroteCache *c, int64_t ncap) {
    char **ok = c->keys;
    char **ov = c->vals;
    int64_t *oe = c->expires_ms;
    uint64_t *oh = c->hashes;
    int64_t ocap = c->cap;

    c->keys = (char **)vs_xcalloc((size_t)ncap, sizeof(char *));
    c->vals = (char **)vs_xcalloc((size_t)ncap, sizeof(char *));
    c->expires_ms = (int64_t *)vs_xcalloc((size_t)ncap, sizeof(int64_t));
    c->hashes = (uint64_t *)vs_xcalloc((size_t)ncap, sizeof(uint64_t));
    c->cap = ncap;
    c->len = 0;

    int64_t now = vs_now_ms();
    uint64_t mask = (uint64_t)(ncap - 1);
    for (int64_t i = 0; i < ocap; i++) {
        if (!ok[i]) continue;
        if (oe[i] > 0 && now >= oe[i]) {
            free(ok[i]);
            free(ov[i]);
            continue;
        }
        uint64_t idx = oh[i] & mask;
        while (c->keys[idx]) idx = (idx + 1) & mask;
        c->keys[idx] = ok[i];
        c->vals[idx] = ov[i];
        c->expires_ms[idx] = oe[i];
        c->hashes[idx] = oh[i];
        c->len++;
    }
    free(ok);
    free(ov);
    free(oe);
    free(oh);
}

static int64_t vs_cache_del_locked(VroteCache *c, const char *key, uint64_t h) {
    uint64_t mask = (uint64_t)(c->cap - 1);
    uint64_t idx = h & mask;
    while (c->keys[idx]) {
        if (c->hashes[idx] == h && strcmp(c->keys[idx], key) == 0) {
            free(c->keys[idx]);
            free(c->vals[idx]);
            c->len--;
            uint64_t hole = idx;
            uint64_t scan = (hole + 1) & mask;
            while (c->keys[scan]) {
                uint64_t home = c->hashes[scan] & mask;
                int shift = (hole < scan) ? (home <= hole || home > scan) : (home <= hole && home > scan);
                if (shift) {
                    c->keys[hole] = c->keys[scan];
                    c->vals[hole] = c->vals[scan];
                    c->expires_ms[hole] = c->expires_ms[scan];
                    c->hashes[hole] = c->hashes[scan];
                    hole = scan;
                }
                scan = (scan + 1) & mask;
            }
            c->keys[hole] = NULL;
            c->vals[hole] = NULL;
            c->expires_ms[hole] = 0;
            c->hashes[hole] = 0;
            return 1;
        }
        idx = (idx + 1) & mask;
    }
    return 0;
}

void vrote_rt_cache_set(VroteCache *c, const char *key, const char *val, int64_t ttl_ms) {
    if (!c) return;
    int64_t exp = ttl_ms > 0 ? vs_now_ms() + ttl_ms : 0;
    uint64_t h = vs_fnv1a(key);

    pthread_mutex_lock(&c->mu);
    if ((c->len + 1) * 10 >= c->cap * 7) vs_cache_rehash(c, c->cap * 2);
    uint64_t mask = (uint64_t)(c->cap - 1);
    uint64_t idx = h & mask;
    while (c->keys[idx]) {
        if (c->hashes[idx] == h && strcmp(c->keys[idx], key) == 0) {
            free(c->vals[idx]);
            c->vals[idx] = vs_strdup(val);
            c->expires_ms[idx] = exp;
            pthread_mutex_unlock(&c->mu);
            return;
        }
        idx = (idx + 1) & mask;
    }
    c->keys[idx] = vs_strdup(key);
    c->vals[idx] = vs_strdup(val);
    c->expires_ms[idx] = exp;
    c->hashes[idx] = h;
    c->len++;
    pthread_mutex_unlock(&c->mu);
}

char *vrote_rt_cache_get(VroteCache *c, const char *key, const char *fallback) {
    if (!c) return vs_strdup(fallback);
    uint64_t h = vs_fnv1a(key);
    int64_t now = vs_now_ms();

    pthread_mutex_lock(&c->mu);
    uint64_t mask = (uint64_t)(c->cap - 1);
    uint64_t idx = h & mask;
    while (c->keys[idx]) {
        if (c->hashes[idx] == h && strcmp(c->keys[idx], key) == 0) {
            if (c->expires_ms[idx] > 0 && now >= c->expires_ms[idx]) {
                vs_cache_del_locked(c, key, h);
                pthread_mutex_unlock(&c->mu);
                return vs_strdup(fallback);
            }
            char *res = vs_strdup(c->vals[idx]);
            pthread_mutex_unlock(&c->mu);
            return res;
        }
        idx = (idx + 1) & mask;
    }
    pthread_mutex_unlock(&c->mu);
    return vs_strdup(fallback);
}

int64_t vrote_rt_cache_has(VroteCache *c, const char *key) {
    if (!c) return 0;
    uint64_t h = vs_fnv1a(key);
    int64_t now = vs_now_ms();

    pthread_mutex_lock(&c->mu);
    uint64_t mask = (uint64_t)(c->cap - 1);
    uint64_t idx = h & mask;
    while (c->keys[idx]) {
        if (c->hashes[idx] == h && strcmp(c->keys[idx], key) == 0) {
            if (c->expires_ms[idx] > 0 && now >= c->expires_ms[idx]) {
                vs_cache_del_locked(c, key, h);
                pthread_mutex_unlock(&c->mu);
                return 0;
            }
            pthread_mutex_unlock(&c->mu);
            return 1;
        }
        idx = (idx + 1) & mask;
    }
    pthread_mutex_unlock(&c->mu);
    return 0;
}

int64_t vrote_rt_cache_del(VroteCache *c, const char *key) {
    if (!c) return 0;
    uint64_t h = vs_fnv1a(key);
    pthread_mutex_lock(&c->mu);
    int64_t res = vs_cache_del_locked(c, key, h);
    pthread_mutex_unlock(&c->mu);
    return res;
}

int64_t vrote_rt_cache_len(VroteCache *c) {
    if (!c) return 0;
    pthread_mutex_lock(&c->mu);
    int64_t len = c->len;
    pthread_mutex_unlock(&c->mu);
    return len;
}
