/*
 * vrote_rt.c — Space- and time-optimized runtime library for vrote.
 *
 * All containers use flat contiguous memory (no per-node heap allocations),
 * iterative algorithms (no recursion stack overflow), and cache-friendly layouts.
 */

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <limits.h>

#define VROTE_INF ((int64_t)4000000000000000000LL)

static void vrote_die(const char *msg) {
    fprintf(stderr, "vrote runtime error: %s\n", msg);
    exit(1);
}

static void *vrote_xmalloc(size_t n) {
    void *p = malloc(n ? n : 1);
    if (!p) vrote_die("out of memory");
    return p;
}

static void *vrote_xcalloc(size_t count, size_t size) {
    void *p = calloc(count ? count : 1, size ? size : 1);
    if (!p) vrote_die("out of memory");
    return p;
}

static void *vrote_xrealloc(void *p, size_t n) {
    void *q = realloc(p, n ? n : 1);
    if (!q) vrote_die("out of memory");
    return q;
}

static int64_t vrote_next_pow2(int64_t x) {
    int64_t p = 1;
    while (p < x) p <<= 1;
    return p;
}

/* ============================================================================
 * Fast Buffered Stdin Reader (64 KiB static buffer)
 * ============================================================================ */

#define VROTE_IO_BUF_SIZE (1 << 16)
static unsigned char vrote_in_buf[VROTE_IO_BUF_SIZE];
static size_t vrote_in_pos = 0;
static size_t vrote_in_len = 0;

static inline int vrote_gc(void) {
    if (vrote_in_pos >= vrote_in_len) {
        vrote_in_len = fread(vrote_in_buf, 1, VROTE_IO_BUF_SIZE, stdin);
        vrote_in_pos = 0;
        if (vrote_in_len == 0) return EOF;
    }
    return vrote_in_buf[vrote_in_pos++];
}

static inline int vrote_peek_c(void) {
    if (vrote_in_pos >= vrote_in_len) {
        vrote_in_len = fread(vrote_in_buf, 1, VROTE_IO_BUF_SIZE, stdin);
        vrote_in_pos = 0;
        if (vrote_in_len == 0) return EOF;
    }
    return vrote_in_buf[vrote_in_pos];
}

int64_t vrote_rt_has_next(void) {
    for (;;) {
        int c = vrote_peek_c();
        if (c == EOF) return 0;
        if (c > ' ') return 1;
        vrote_in_pos++;
    }
}

int64_t vrote_rt_read_int(void) {
    int c = vrote_gc();
    while (c != EOF && c <= ' ') c = vrote_gc();
    if (c == EOF) vrote_die("unexpected EOF in read_int()");
    int64_t sign = 1;
    if (c == '-') {
        sign = -1;
        c = vrote_gc();
    } else if (c == '+') {
        c = vrote_gc();
    }
    if (c < '0' || c > '9') vrote_die("invalid integer in read_int()");
    uint64_t x = 0;
    while (c >= '0' && c <= '9') {
        x = x * 10 + (uint64_t)(c - '0');
        c = vrote_gc();
    }
    return (sign < 0) ? -(int64_t)x : (int64_t)x;
}

char *vrote_rt_read_word(void) {
    int c = vrote_gc();
    while (c != EOF && c <= ' ') c = vrote_gc();
    if (c == EOF) {
        char *empty = (char *)vrote_xmalloc(1);
        empty[0] = '\0';
        return empty;
    }
    size_t cap = 32, len = 0;
    char *s = (char *)vrote_xmalloc(cap);
    while (c != EOF && c > ' ') {
        if (len + 1 >= cap) {
            cap *= 2;
            s = (char *)vrote_xrealloc(s, cap);
        }
        s[len++] = (char)c;
        c = vrote_gc();
    }
    s[len] = '\0';
    return s;
}

/* ============================================================================
 * Dynamic Array: vec (contiguous i64 buffer, amortized O(1) push)
 * ============================================================================ */

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
} VroteVec;

VroteVec *vrote_rt_vec_new(void) {
    VroteVec *v = (VroteVec *)vrote_xmalloc(sizeof(VroteVec));
    v->data = NULL;
    v->len = 0;
    v->cap = 0;
    return v;
}

VroteVec *vrote_rt_vec_with_cap(int64_t cap) {
    if (cap < 0) vrote_die("vec_with_cap: negative capacity");
    VroteVec *v = (VroteVec *)vrote_xmalloc(sizeof(VroteVec));
    v->data = cap > 0 ? (int64_t *)vrote_xmalloc((size_t)cap * sizeof(int64_t)) : NULL;
    v->len = 0;
    v->cap = cap;
    return v;
}

VroteVec *vrote_rt_vec_with_size(int64_t n, int64_t val) {
    if (n < 0) vrote_die("vec_with_size: negative size");
    VroteVec *v = vrote_rt_vec_with_cap(n);
    v->len = n;
    if (val == 0 && n > 0) {
        memset(v->data, 0, (size_t)n * sizeof(int64_t));
    } else {
        for (int64_t i = 0; i < n; i++) v->data[i] = val;
    }
    return v;
}

void vrote_rt_vec_free(VroteVec *v) {
    if (!v) return;
    free(v->data);
    free(v);
}

int64_t vrote_rt_vec_len(VroteVec *v) { return v->len; }
int64_t vrote_rt_vec_cap(VroteVec *v) { return v->cap; }

void vrote_rt_vec_reserve(VroteVec *v, int64_t cap) {
    if (cap <= v->cap) return;
    v->data = (int64_t *)vrote_xrealloc(v->data, (size_t)cap * sizeof(int64_t));
    v->cap = cap;
}

void vrote_rt_vec_clear(VroteVec *v) { v->len = 0; }

void vrote_rt_vec_push(VroteVec *v, int64_t x) {
    if (v->len == v->cap) {
        int64_t ncap = v->cap ? v->cap * 2 : 8;
        v->data = (int64_t *)vrote_xrealloc(v->data, (size_t)ncap * sizeof(int64_t));
        v->cap = ncap;
    }
    v->data[v->len++] = x;
}

int64_t vrote_rt_vec_pop(VroteVec *v) {
    if (v->len == 0) vrote_die("vec_pop on empty vec");
    return v->data[--v->len];
}

int64_t vrote_rt_vec_get(VroteVec *v, int64_t i) {
    if (i < 0 || i >= v->len) vrote_die("vec_get index out of bounds");
    return v->data[i];
}

void vrote_rt_vec_set(VroteVec *v, int64_t i, int64_t x) {
    if (i < 0 || i >= v->len) vrote_die("vec_set index out of bounds");
    v->data[i] = x;
}

int64_t vrote_rt_vec_back(VroteVec *v) {
    if (v->len == 0) vrote_die("vec_back on empty vec");
    return v->data[v->len - 1];
}

void vrote_rt_vec_swap(VroteVec *v, int64_t i, int64_t j) {
    if (i < 0 || i >= v->len || j < 0 || j >= v->len) vrote_die("vec_swap index out of bounds");
    int64_t tmp = v->data[i];
    v->data[i] = v->data[j];
    v->data[j] = tmp;
}

void vrote_rt_vec_reverse(VroteVec *v) {
    int64_t l = 0, r = v->len - 1;
    while (l < r) {
        int64_t tmp = v->data[l];
        v->data[l++] = v->data[r];
        v->data[r--] = tmp;
    }
}

void vrote_rt_vec_print(VroteVec *v) {
    for (int64_t i = 0; i < v->len; i++) {
        if (i > 0) putchar(' ');
        printf("%lld", (long long)v->data[i]);
    }
    putchar('\n');
}

/* Introsort: guaranteed O(n log n) worst-case, O(log n) stack space. */

static void vrote_insertion_sort(int64_t *a, int64_t lo, int64_t hi, int desc) {
    for (int64_t i = lo + 1; i <= hi; i++) {
        int64_t key = a[i];
        int64_t j = i - 1;
        if (!desc) {
            while (j >= lo && a[j] > key) {
                a[j + 1] = a[j];
                j--;
            }
        } else {
            while (j >= lo && a[j] < key) {
                a[j + 1] = a[j];
                j--;
            }
        }
        a[j + 1] = key;
    }
}

static void vrote_sift_down_range(int64_t *a, int64_t n, int64_t i, int desc) {
    int64_t val = a[i];
    for (;;) {
        int64_t child = 2 * i + 1;
        if (child >= n) break;
        if (child + 1 < n) {
            int take_right = desc ? (a[child + 1] < a[child]) : (a[child + 1] > a[child]);
            if (take_right) child++;
        }
        int ok = desc ? (val <= a[child]) : (val >= a[child]);
        if (ok) break;
        a[i] = a[child];
        i = child;
    }
    a[i] = val;
}

static void vrote_heapsort_range(int64_t *a, int64_t lo, int64_t hi, int desc) {
    int64_t *base = a + lo;
    int64_t n = hi - lo + 1;
    for (int64_t i = n / 2 - 1; i >= 0; i--) {
        vrote_sift_down_range(base, n, i, desc);
    }
    for (int64_t i = n - 1; i > 0; i--) {
        int64_t tmp = base[0];
        base[0] = base[i];
        base[i] = tmp;
        vrote_sift_down_range(base, i, 0, desc);
    }
}

static inline int64_t vrote_median3(int64_t a, int64_t b, int64_t c, int desc) {
    if (!desc) {
        if (a < b) {
            if (b < c) return b;
            return a < c ? c : a;
        }
        if (a < c) return a;
        return b < c ? c : b;
    } else {
        if (a > b) {
            if (b > c) return b;
            return a > c ? c : a;
        }
        if (a > c) return a;
        return b > c ? c : b;
    }
}

static void vrote_introsort(int64_t *a, int64_t lo, int64_t hi, int depth, int desc) {
    while (hi - lo > 16) {
        if (depth == 0) {
            vrote_heapsort_range(a, lo, hi, desc);
            return;
        }
        depth--;
        int64_t mid = lo + ((hi - lo) >> 1);
        int64_t pivot = vrote_median3(a[lo], a[mid], a[hi], desc);
        int64_t i = lo, j = hi;
        for (;;) {
            if (!desc) {
                while (a[i] < pivot) i++;
                while (a[j] > pivot) j--;
            } else {
                while (a[i] > pivot) i++;
                while (a[j] < pivot) j--;
            }
            if (i >= j) break;
            int64_t tmp = a[i];
            a[i] = a[j];
            a[j] = tmp;
            i++;
            j--;
        }
        /* Recurse on the smaller partition to guarantee O(log n) stack space. */
        if (j - lo < hi - (j + 1)) {
            vrote_introsort(a, lo, j, depth, desc);
            lo = j + 1;
        } else {
            vrote_introsort(a, j + 1, hi, depth, desc);
            hi = j;
        }
    }
    if (hi > lo) vrote_insertion_sort(a, lo, hi, desc);
}

static void vrote_sort_vec_impl(VroteVec *v, int desc) {
    if (v->len <= 1) return;
    int depth = 2 * (63 - __builtin_clzll((unsigned long long)v->len));
    vrote_introsort(v->data, 0, v->len - 1, depth, desc);
}

void vrote_rt_vec_sort(VroteVec *v) { vrote_sort_vec_impl(v, 0); }
void vrote_rt_vec_sort_desc(VroteVec *v) { vrote_sort_vec_impl(v, 1); }

int64_t vrote_rt_vec_unique(VroteVec *v) {
    if (v->len <= 1) return v->len;
    int64_t w = 1;
    for (int64_t i = 1; i < v->len; i++) {
        if (v->data[i] != v->data[w - 1]) {
            v->data[w++] = v->data[i];
        }
    }
    v->len = w;
    return w;
}

int64_t vrote_rt_vec_lower_bound(VroteVec *v, int64_t x) {
    int64_t l = 0, r = v->len;
    while (l < r) {
        int64_t m = l + ((r - l) >> 1);
        if (v->data[m] < x) l = m + 1;
        else r = m;
    }
    return l;
}

int64_t vrote_rt_vec_upper_bound(VroteVec *v, int64_t x) {
    int64_t l = 0, r = v->len;
    while (l < r) {
        int64_t m = l + ((r - l) >> 1);
        if (v->data[m] <= x) l = m + 1;
        else r = m;
    }
    return l;
}

int64_t vrote_rt_vec_binary_search(VroteVec *v, int64_t x) {
    int64_t idx = vrote_rt_vec_lower_bound(v, x);
    return (idx < v->len && v->data[idx] == x) ? 1 : 0;
}

VroteVec *vrote_rt_vec_prefix_sum(VroteVec *v) {
    VroteVec *p = vrote_rt_vec_with_cap(v->len + 1);
    p->len = v->len + 1;
    p->data[0] = 0;
    for (int64_t i = 0; i < v->len; i++) {
        p->data[i + 1] = p->data[i] + v->data[i];
    }
    return p;
}

/* ============================================================================
 * Circular Ring-Buffer Deque: deque (power-of-2 bitmask indexing)
 * ============================================================================ */

typedef struct {
    int64_t *data;
    int64_t head;
    int64_t len;
    int64_t cap; /* always 0 or a power of 2 */
} VroteDeque;

VroteDeque *vrote_rt_deque_new(void) {
    VroteDeque *d = (VroteDeque *)vrote_xmalloc(sizeof(VroteDeque));
    d->data = NULL;
    d->head = 0;
    d->len = 0;
    d->cap = 0;
    return d;
}

void vrote_rt_deque_free(VroteDeque *d) {
    if (!d) return;
    free(d->data);
    free(d);
}

int64_t vrote_rt_deque_len(VroteDeque *d) { return d->len; }
int64_t vrote_rt_deque_empty(VroteDeque *d) { return d->len == 0; }
void vrote_rt_deque_clear(VroteDeque *d) { d->head = 0; d->len = 0; }

static void vrote_deque_grow(VroteDeque *d) {
    int64_t ncap = d->cap ? d->cap * 2 : 8;
    int64_t *nd = (int64_t *)vrote_xmalloc((size_t)ncap * sizeof(int64_t));
    int64_t mask = d->cap - 1;
    for (int64_t i = 0; i < d->len; i++) {
        nd[i] = d->data[(d->head + i) & mask];
    }
    free(d->data);
    d->data = nd;
    d->head = 0;
    d->cap = ncap;
}

void vrote_rt_deque_push_back(VroteDeque *d, int64_t x) {
    if (d->len == d->cap) vrote_deque_grow(d);
    d->data[(d->head + d->len) & (d->cap - 1)] = x;
    d->len++;
}

void vrote_rt_deque_push_front(VroteDeque *d, int64_t x) {
    if (d->len == d->cap) vrote_deque_grow(d);
    d->head = (d->head - 1) & (d->cap - 1);
    d->data[d->head] = x;
    d->len++;
}

int64_t vrote_rt_deque_pop_back(VroteDeque *d) {
    if (d->len == 0) vrote_die("deque_pop_back on empty deque");
    d->len--;
    return d->data[(d->head + d->len) & (d->cap - 1)];
}

int64_t vrote_rt_deque_pop_front(VroteDeque *d) {
    if (d->len == 0) vrote_die("deque_pop_front on empty deque");
    int64_t val = d->data[d->head];
    d->head = (d->head + 1) & (d->cap - 1);
    d->len--;
    return val;
}

int64_t vrote_rt_deque_front(VroteDeque *d) {
    if (d->len == 0) vrote_die("deque_front on empty deque");
    return d->data[d->head];
}

int64_t vrote_rt_deque_back(VroteDeque *d) {
    if (d->len == 0) vrote_die("deque_back on empty deque");
    return d->data[(d->head + d->len - 1) & (d->cap - 1)];
}

int64_t vrote_rt_deque_get(VroteDeque *d, int64_t i) {
    if (i < 0 || i >= d->len) vrote_die("deque_get index out of bounds");
    return d->data[(d->head + i) & (d->cap - 1)];
}

/* ============================================================================
 * Binary Heap: minheap / maxheap (shared flat implementation)
 * ============================================================================ */

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
    int is_max;
} VroteHeap;

static VroteHeap *vrote_heap_new_impl(int is_max) {
    VroteHeap *h = (VroteHeap *)vrote_xmalloc(sizeof(VroteHeap));
    h->data = NULL;
    h->len = 0;
    h->cap = 0;
    h->is_max = is_max;
    return h;
}

static inline int vrote_heap_before(VroteHeap *h, int64_t a, int64_t b) {
    return h->is_max ? (a > b) : (a < b);
}

static void vrote_heap_sift_down(VroteHeap *h, int64_t i) {
    int64_t val = h->data[i];
    for (;;) {
        int64_t c = 2 * i + 1;
        if (c >= h->len) break;
        if (c + 1 < h->len && vrote_heap_before(h, h->data[c + 1], h->data[c])) c++;
        if (!vrote_heap_before(h, h->data[c], val)) break;
        h->data[i] = h->data[c];
        i = c;
    }
    h->data[i] = val;
}

/* Floyd's O(n) heapify */
static VroteHeap *vrote_heap_from_vec_impl(VroteVec *v, int is_max) {
    VroteHeap *h = vrote_heap_new_impl(is_max);
    if (v->len > 0) {
        h->data = (int64_t *)vrote_xmalloc((size_t)v->len * sizeof(int64_t));
        memcpy(h->data, v->data, (size_t)v->len * sizeof(int64_t));
        h->len = v->len;
        h->cap = v->len;
        for (int64_t i = h->len / 2 - 1; i >= 0; i--) {
            vrote_heap_sift_down(h, i);
        }
    }
    return h;
}

static void vrote_heap_push_impl(VroteHeap *h, int64_t x) {
    if (h->len == h->cap) {
        int64_t ncap = h->cap ? h->cap * 2 : 8;
        h->data = (int64_t *)vrote_xrealloc(h->data, (size_t)ncap * sizeof(int64_t));
        h->cap = ncap;
    }
    int64_t i = h->len++;
    while (i > 0) {
        int64_t p = (i - 1) >> 1;
        if (!vrote_heap_before(h, x, h->data[p])) break;
        h->data[i] = h->data[p];
        i = p;
    }
    h->data[i] = x;
}

static int64_t vrote_heap_pop_impl(VroteHeap *h) {
    if (h->len == 0) vrote_die("heap pop on empty heap");
    int64_t top = h->data[0];
    h->len--;
    if (h->len > 0) {
        h->data[0] = h->data[h->len];
        vrote_heap_sift_down(h, 0);
    }
    return top;
}

static void vrote_heap_free_impl(VroteHeap *h) {
    if (!h) return;
    free(h->data);
    free(h);
}

VroteHeap *vrote_rt_minheap_new(void) { return vrote_heap_new_impl(0); }
VroteHeap *vrote_rt_minheap_from_vec(VroteVec *v) { return vrote_heap_from_vec_impl(v, 0); }
void vrote_rt_minheap_free(VroteHeap *h) { vrote_heap_free_impl(h); }
int64_t vrote_rt_minheap_len(VroteHeap *h) { return h->len; }
int64_t vrote_rt_minheap_empty(VroteHeap *h) { return h->len == 0; }
void vrote_rt_minheap_clear(VroteHeap *h) { h->len = 0; }
void vrote_rt_minheap_push(VroteHeap *h, int64_t x) { vrote_heap_push_impl(h, x); }
int64_t vrote_rt_minheap_pop(VroteHeap *h) { return vrote_heap_pop_impl(h); }
int64_t vrote_rt_minheap_top(VroteHeap *h) {
    if (h->len == 0) vrote_die("minheap_top on empty heap");
    return h->data[0];
}

VroteHeap *vrote_rt_maxheap_new(void) { return vrote_heap_new_impl(1); }
VroteHeap *vrote_rt_maxheap_from_vec(VroteVec *v) { return vrote_heap_from_vec_impl(v, 1); }
void vrote_rt_maxheap_free(VroteHeap *h) { vrote_heap_free_impl(h); }
int64_t vrote_rt_maxheap_len(VroteHeap *h) { return h->len; }
int64_t vrote_rt_maxheap_empty(VroteHeap *h) { return h->len == 0; }
void vrote_rt_maxheap_clear(VroteHeap *h) { h->len = 0; }
void vrote_rt_maxheap_push(VroteHeap *h, int64_t x) { vrote_heap_push_impl(h, x); }
int64_t vrote_rt_maxheap_pop(VroteHeap *h) { return vrote_heap_pop_impl(h); }
int64_t vrote_rt_maxheap_top(VroteHeap *h) {
    if (h->len == 0) vrote_die("maxheap_top on empty heap");
    return h->data[0];
}

/* ============================================================================
 * Disjoint Set Union: dsu
 * Single flat array: negative entries store -(component size) for roots,
 * non-negative entries store parent index. Half the memory of parent[]+size[].
 * ============================================================================ */

typedef struct {
    int64_t *data;
    int64_t n;
    int64_t components;
} VroteDSU;

VroteDSU *vrote_rt_dsu_new(int64_t n) {
    if (n < 0) vrote_die("dsu_new: negative size");
    VroteDSU *d = (VroteDSU *)vrote_xmalloc(sizeof(VroteDSU));
    d->data = (int64_t *)vrote_xmalloc((size_t)(n ? n : 1) * sizeof(int64_t));
    for (int64_t i = 0; i < n; i++) d->data[i] = -1;
    d->n = n;
    d->components = n;
    return d;
}

void vrote_rt_dsu_free(VroteDSU *d) {
    if (!d) return;
    free(d->data);
    free(d);
}

int64_t vrote_rt_dsu_find(VroteDSU *d, int64_t x) {
    if (x < 0 || x >= d->n) vrote_die("dsu_find index out of bounds");
    /* Iterative path halving: zero recursion overhead. */
    while (d->data[x] >= 0) {
        int64_t p = d->data[x];
        if (d->data[p] >= 0) d->data[x] = d->data[p];
        x = p;
    }
    return x;
}

int64_t vrote_rt_dsu_union(VroteDSU *d, int64_t a, int64_t b) {
    a = vrote_rt_dsu_find(d, a);
    b = vrote_rt_dsu_find(d, b);
    if (a == b) return 0;
    /* Union by size (values are negative, so smaller value = larger set). */
    if (d->data[a] > d->data[b]) {
        int64_t tmp = a;
        a = b;
        b = tmp;
    }
    d->data[a] += d->data[b];
    d->data[b] = a;
    d->components--;
    return 1;
}

int64_t vrote_rt_dsu_same(VroteDSU *d, int64_t a, int64_t b) {
    return vrote_rt_dsu_find(d, a) == vrote_rt_dsu_find(d, b);
}

int64_t vrote_rt_dsu_size(VroteDSU *d, int64_t x) {
    return -d->data[vrote_rt_dsu_find(d, x)];
}

int64_t vrote_rt_dsu_components(VroteDSU *d) { return d->components; }

/* ============================================================================
 * Fenwick Tree / Binary Indexed Tree: bit (0-based public API)
 * ============================================================================ */

typedef struct {
    int64_t *tree;
    int64_t n;
} VroteBIT;

VroteBIT *vrote_rt_bit_new(int64_t n) {
    if (n < 0) vrote_die("bit_new: negative size");
    VroteBIT *b = (VroteBIT *)vrote_xmalloc(sizeof(VroteBIT));
    b->tree = (int64_t *)vrote_xcalloc((size_t)(n + 1), sizeof(int64_t));
    b->n = n;
    return b;
}

/* O(n) linear-time Fenwick construction */
VroteBIT *vrote_rt_bit_from_vec(VroteVec *v) {
    VroteBIT *b = vrote_rt_bit_new(v->len);
    for (int64_t i = 1; i <= b->n; i++) {
        b->tree[i] += v->data[i - 1];
        int64_t p = i + (i & -i);
        if (p <= b->n) b->tree[p] += b->tree[i];
    }
    return b;
}

void vrote_rt_bit_free(VroteBIT *b) {
    if (!b) return;
    free(b->tree);
    free(b);
}

void vrote_rt_bit_add(VroteBIT *b, int64_t i, int64_t delta) {
    if (i < 0 || i >= b->n) vrote_die("bit_add index out of bounds");
    for (i++; i <= b->n; i += i & -i) b->tree[i] += delta;
}

int64_t vrote_rt_bit_prefix_sum(VroteBIT *b, int64_t i) {
    if (i < 0) return 0;
    if (i >= b->n) i = b->n - 1;
    int64_t s = 0;
    for (i++; i > 0; i -= i & -i) s += b->tree[i];
    return s;
}

int64_t vrote_rt_bit_range_sum(VroteBIT *b, int64_t l, int64_t r) {
    if (l > r) return 0;
    return vrote_rt_bit_prefix_sum(b, r) - (l > 0 ? vrote_rt_bit_prefix_sum(b, l - 1) : 0);
}

/* O(log n) binary lifting: smallest index i in [0, n) with prefix_sum(i) >= target, or n. */
int64_t vrote_rt_bit_lower_bound(VroteBIT *b, int64_t target) {
    if (target <= 0) return 0;
    int64_t idx = 0;
    int64_t bit = 1;
    while ((bit << 1) <= b->n) bit <<= 1;
    for (; bit > 0; bit >>= 1) {
        int64_t next = idx + bit;
        if (next <= b->n && b->tree[next] < target) {
            target -= b->tree[next];
            idx = next;
        }
    }
    return idx;
}

/* ============================================================================
 * Iterative Bottom-Up Segment Tree: segtree (exact 2*n memory, zero recursion)
 * ============================================================================ */

enum { VROTE_SEG_SUM = 0, VROTE_SEG_MIN = 1, VROTE_SEG_MAX = 2 };

typedef struct {
    int64_t *tree;
    int64_t n;
    int mode;
} VroteSegTree;

static inline int64_t vrote_seg_id(int mode) {
    if (mode == VROTE_SEG_MIN) return VROTE_INF;
    if (mode == VROTE_SEG_MAX) return -VROTE_INF;
    return 0;
}

static inline int64_t vrote_seg_merge(int mode, int64_t a, int64_t b) {
    if (mode == VROTE_SEG_MIN) return a < b ? a : b;
    if (mode == VROTE_SEG_MAX) return a > b ? a : b;
    return a + b;
}

static VroteSegTree *vrote_seg_new_impl(int64_t n, int mode) {
    if (n < 0) vrote_die("segtree_new: negative size");
    VroteSegTree *st = (VroteSegTree *)vrote_xmalloc(sizeof(VroteSegTree));
    st->n = n;
    st->mode = mode;
    int64_t sz = n > 0 ? 2 * n : 1;
    st->tree = (int64_t *)vrote_xmalloc((size_t)sz * sizeof(int64_t));
    int64_t id = vrote_seg_id(mode);
    if (id == 0) {
        memset(st->tree, 0, (size_t)sz * sizeof(int64_t));
    } else {
        for (int64_t i = 0; i < sz; i++) st->tree[i] = id;
    }
    return st;
}

static VroteSegTree *vrote_seg_from_vec_impl(VroteVec *v, int mode) {
    VroteSegTree *st = vrote_seg_new_impl(v->len, mode);
    if (v->len == 0) return st;
    memcpy(st->tree + st->n, v->data, (size_t)v->len * sizeof(int64_t));
    for (int64_t i = st->n - 1; i > 0; i--) {
        st->tree[i] = vrote_seg_merge(mode, st->tree[i << 1], st->tree[i << 1 | 1]);
    }
    return st;
}

VroteSegTree *vrote_rt_segtree_sum(int64_t n) { return vrote_seg_new_impl(n, VROTE_SEG_SUM); }
VroteSegTree *vrote_rt_segtree_min(int64_t n) { return vrote_seg_new_impl(n, VROTE_SEG_MIN); }
VroteSegTree *vrote_rt_segtree_max(int64_t n) { return vrote_seg_new_impl(n, VROTE_SEG_MAX); }
VroteSegTree *vrote_rt_segtree_sum_from_vec(VroteVec *v) { return vrote_seg_from_vec_impl(v, VROTE_SEG_SUM); }
VroteSegTree *vrote_rt_segtree_min_from_vec(VroteVec *v) { return vrote_seg_from_vec_impl(v, VROTE_SEG_MIN); }
VroteSegTree *vrote_rt_segtree_max_from_vec(VroteVec *v) { return vrote_seg_from_vec_impl(v, VROTE_SEG_MAX); }

void vrote_rt_segtree_free(VroteSegTree *st) {
    if (!st) return;
    free(st->tree);
    free(st);
}

int64_t vrote_rt_segtree_get(VroteSegTree *st, int64_t i) {
    if (i < 0 || i >= st->n) vrote_die("segtree_get index out of bounds");
    return st->tree[st->n + i];
}

void vrote_rt_segtree_set(VroteSegTree *st, int64_t i, int64_t val) {
    if (i < 0 || i >= st->n) vrote_die("segtree_set index out of bounds");
    int64_t p = st->n + i;
    st->tree[p] = val;
    for (p >>= 1; p > 0; p >>= 1) {
        st->tree[p] = vrote_seg_merge(st->mode, st->tree[p << 1], st->tree[p << 1 | 1]);
    }
}

void vrote_rt_segtree_add(VroteSegTree *st, int64_t i, int64_t delta) {
    if (i < 0 || i >= st->n) vrote_die("segtree_add index out of bounds");
    vrote_rt_segtree_set(st, i, st->tree[st->n + i] + delta);
}

/* Inclusive range query [l..r] */
int64_t vrote_rt_segtree_query(VroteSegTree *st, int64_t l, int64_t r) {
    if (l > r || r < 0 || l >= st->n) return vrote_seg_id(st->mode);
    if (l < 0) l = 0;
    if (r >= st->n) r = st->n - 1;
    int64_t res = vrote_seg_id(st->mode);
    for (l += st->n, r += st->n + 1; l < r; l >>= 1, r >>= 1) {
        if (l & 1) res = vrote_seg_merge(st->mode, res, st->tree[l++]);
        if (r & 1) res = vrote_seg_merge(st->mode, res, st->tree[--r]);
    }
    return res;
}

/* ============================================================================
 * Open-Addressing Hash Map: hashmap (i64 -> i64)
 * - SplitMix64 hash (immune to anti-hash hacks)
 * - Separate keys[]/vals[]/used[] arrays: 17 bytes/slot (no struct padding!)
 * - Tombstone-free backward-shift deletion
 * ============================================================================ */

typedef struct {
    int64_t *keys;
    int64_t *vals;
    uint8_t *used;
    int64_t len;
    int64_t cap; /* power of 2 */
} VroteHashMap;

/* Fixed randomized seed + SplitMix64 finalizer */
static inline uint64_t vrote_hash_i64(int64_t x) {
    uint64_t z = (uint64_t)x + 0x9e3779b97f4a7c15ULL;
    z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ULL;
    z = (z ^ (z >> 27)) * 0x94d049bb133111ebULL;
    return z ^ (z >> 31);
}

static VroteHashMap *vrote_hm_alloc(int64_t cap) {
    VroteHashMap *m = (VroteHashMap *)vrote_xmalloc(sizeof(VroteHashMap));
    if (cap < 8) cap = 8;
    cap = vrote_next_pow2(cap);
    m->keys = (int64_t *)vrote_xmalloc((size_t)cap * sizeof(int64_t));
    m->vals = (int64_t *)vrote_xmalloc((size_t)cap * sizeof(int64_t));
    m->used = (uint8_t *)vrote_xcalloc((size_t)cap, sizeof(uint8_t));
    m->len = 0;
    m->cap = cap;
    return m;
}

VroteHashMap *vrote_rt_hashmap_new(void) { return vrote_hm_alloc(16); }

VroteHashMap *vrote_rt_hashmap_with_cap(int64_t expected) {
    if (expected < 0) vrote_die("hashmap_with_cap: negative capacity");
    /* Target max load factor ~0.66 */
    return vrote_hm_alloc((expected * 3) / 2 + 2);
}

void vrote_rt_hashmap_free(VroteHashMap *m) {
    if (!m) return;
    free(m->keys);
    free(m->vals);
    free(m->used);
    free(m);
}

int64_t vrote_rt_hashmap_len(VroteHashMap *m) { return m->len; }

void vrote_rt_hashmap_clear(VroteHashMap *m) {
    memset(m->used, 0, (size_t)m->cap * sizeof(uint8_t));
    m->len = 0;
}

static void vrote_hm_rehash(VroteHashMap *m, int64_t ncap) {
    int64_t *ok = m->keys;
    int64_t *ov = m->vals;
    uint8_t *ou = m->used;
    int64_t ocap = m->cap;

    m->keys = (int64_t *)vrote_xmalloc((size_t)ncap * sizeof(int64_t));
    m->vals = (int64_t *)vrote_xmalloc((size_t)ncap * sizeof(int64_t));
    m->used = (uint8_t *)vrote_xcalloc((size_t)ncap, sizeof(uint8_t));
    m->cap = ncap;

    uint64_t mask = (uint64_t)(ncap - 1);
    for (int64_t i = 0; i < ocap; i++) {
        if (!ou[i]) continue;
        uint64_t idx = vrote_hash_i64(ok[i]) & mask;
        while (m->used[idx]) idx = (idx + 1) & mask;
        m->used[idx] = 1;
        m->keys[idx] = ok[i];
        m->vals[idx] = ov[i];
    }
    free(ok);
    free(ov);
    free(ou);
}

void vrote_rt_hashmap_set(VroteHashMap *m, int64_t key, int64_t val) {
    if ((m->len + 1) * 10 >= m->cap * 7) {
        vrote_hm_rehash(m, m->cap * 2);
    }
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = vrote_hash_i64(key) & mask;
    while (m->used[idx]) {
        if (m->keys[idx] == key) {
            m->vals[idx] = val;
            return;
        }
        idx = (idx + 1) & mask;
    }
    m->used[idx] = 1;
    m->keys[idx] = key;
    m->vals[idx] = val;
    m->len++;
}

int64_t vrote_rt_hashmap_get(VroteHashMap *m, int64_t key, int64_t fallback) {
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = vrote_hash_i64(key) & mask;
    while (m->used[idx]) {
        if (m->keys[idx] == key) return m->vals[idx];
        idx = (idx + 1) & mask;
    }
    return fallback;
}

int64_t vrote_rt_hashmap_has(VroteHashMap *m, int64_t key) {
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = vrote_hash_i64(key) & mask;
    while (m->used[idx]) {
        if (m->keys[idx] == key) return 1;
        idx = (idx + 1) & mask;
    }
    return 0;
}

int64_t vrote_rt_hashmap_inc(VroteHashMap *m, int64_t key, int64_t delta) {
    if ((m->len + 1) * 10 >= m->cap * 7) {
        vrote_hm_rehash(m, m->cap * 2);
    }
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = vrote_hash_i64(key) & mask;
    while (m->used[idx]) {
        if (m->keys[idx] == key) {
            m->vals[idx] += delta;
            return m->vals[idx];
        }
        idx = (idx + 1) & mask;
    }
    m->used[idx] = 1;
    m->keys[idx] = key;
    m->vals[idx] = delta;
    m->len++;
    return delta;
}

/* Tombstone-free backward-shift deletion */
int64_t vrote_rt_hashmap_del(VroteHashMap *m, int64_t key) {
    uint64_t mask = (uint64_t)(m->cap - 1);
    uint64_t idx = vrote_hash_i64(key) & mask;
    while (m->used[idx]) {
        if (m->keys[idx] == key) {
            m->len--;
            uint64_t hole = idx;
            uint64_t scan = (hole + 1) & mask;
            while (m->used[scan]) {
                uint64_t home = vrote_hash_i64(m->keys[scan]) & mask;
                /* Check if scan is displaced past hole in circular order */
                int should_shift = (hole < scan)
                    ? (home <= hole || home > scan)
                    : (home <= hole && home > scan);
                if (should_shift) {
                    m->keys[hole] = m->keys[scan];
                    m->vals[hole] = m->vals[scan];
                    hole = scan;
                }
                scan = (scan + 1) & mask;
            }
            m->used[hole] = 0;
            return 1;
        }
        idx = (idx + 1) & mask;
    }
    return 0;
}

/* ============================================================================
 * Forward-Star Weighted Graph: graph (flat cache-friendly adjacency arrays)
 * ============================================================================ */

typedef struct {
    int64_t n;
    int64_t m;
    int64_t cap;
    int64_t *head;
    int64_t *to;
    int64_t *next;
    int64_t *weight;
} VroteGraph;

VroteGraph *vrote_rt_graph_new(int64_t n, int64_t cap_edges) {
    if (n < 0 || cap_edges < 0) vrote_die("graph_new: negative size");
    VroteGraph *g = (VroteGraph *)vrote_xmalloc(sizeof(VroteGraph));
    g->n = n;
    g->m = 0;
    g->cap = cap_edges > 0 ? cap_edges : 8;
    g->head = (int64_t *)vrote_xmalloc((size_t)(n ? n : 1) * sizeof(int64_t));
    for (int64_t i = 0; i < n; i++) g->head[i] = -1;
    g->to = (int64_t *)vrote_xmalloc((size_t)g->cap * sizeof(int64_t));
    g->next = (int64_t *)vrote_xmalloc((size_t)g->cap * sizeof(int64_t));
    g->weight = (int64_t *)vrote_xmalloc((size_t)g->cap * sizeof(int64_t));
    return g;
}

void vrote_rt_graph_free(VroteGraph *g) {
    if (!g) return;
    free(g->head);
    free(g->to);
    free(g->next);
    free(g->weight);
    free(g);
}

void vrote_rt_graph_add_edge(VroteGraph *g, int64_t u, int64_t v, int64_t w) {
    if (u < 0 || u >= g->n || v < 0 || v >= g->n) vrote_die("graph_add_edge vertex out of bounds");
    if (g->m == g->cap) {
        int64_t ncap = g->cap * 2;
        g->to = (int64_t *)vrote_xrealloc(g->to, (size_t)ncap * sizeof(int64_t));
        g->next = (int64_t *)vrote_xrealloc(g->next, (size_t)ncap * sizeof(int64_t));
        g->weight = (int64_t *)vrote_xrealloc(g->weight, (size_t)ncap * sizeof(int64_t));
        g->cap = ncap;
    }
    int64_t e = g->m++;
    g->to[e] = v;
    g->weight[e] = w;
    g->next[e] = g->head[u];
    g->head[u] = e;
}

void vrote_rt_graph_add_undirected(VroteGraph *g, int64_t u, int64_t v, int64_t w) {
    vrote_rt_graph_add_edge(g, u, v, w);
    vrote_rt_graph_add_edge(g, v, u, w);
}

VroteVec *vrote_rt_graph_bfs(VroteGraph *g, int64_t src) {
    if (src < 0 || src >= g->n) vrote_die("graph_bfs src out of bounds");
    VroteVec *dist = vrote_rt_vec_with_size(g->n, -1);
    int64_t *q = (int64_t *)vrote_xmalloc((size_t)(g->n ? g->n : 1) * sizeof(int64_t));
    int64_t qh = 0, qt = 0;
    dist->data[src] = 0;
    q[qt++] = src;
    while (qh < qt) {
        int64_t u = q[qh++];
        int64_t du = dist->data[u] + 1;
        for (int64_t e = g->head[u]; e != -1; e = g->next[e]) {
            int64_t v = g->to[e];
            if (dist->data[v] == -1) {
                dist->data[v] = du;
                q[qt++] = v;
            }
        }
    }
    free(q);
    return dist;
}

typedef struct {
    int64_t dist;
    int64_t node;
} VrotePQItem;

VroteVec *vrote_rt_graph_dijkstra(VroteGraph *g, int64_t src) {
    if (src < 0 || src >= g->n) vrote_die("graph_dijkstra src out of bounds");
    VroteVec *dist = vrote_rt_vec_with_size(g->n, VROTE_INF);
    dist->data[src] = 0;

    int64_t pq_cap = g->n > 8 ? g->n : 8;
    int64_t pq_len = 0;
    VrotePQItem *pq = (VrotePQItem *)vrote_xmalloc((size_t)pq_cap * sizeof(VrotePQItem));

    pq[pq_len++] = (VrotePQItem){0, src};

    while (pq_len > 0) {
        VrotePQItem cur = pq[0];
        pq_len--;
        if (pq_len > 0) {
            VrotePQItem last = pq[pq_len];
            int64_t i = 0;
            for (;;) {
                int64_t c = 2 * i + 1;
                if (c >= pq_len) break;
                if (c + 1 < pq_len && pq[c + 1].dist < pq[c].dist) c++;
                if (pq[c].dist >= last.dist) break;
                pq[i] = pq[c];
                i = c;
            }
            pq[i] = last;
        }
        if (cur.dist != dist->data[cur.node]) continue;
        for (int64_t e = g->head[cur.node]; e != -1; e = g->next[e]) {
            int64_t w = g->weight[e];
            if (w < 0) vrote_die("graph_dijkstra: negative edge weight");
            int64_t v = g->to[e];
            int64_t nd = cur.dist + w;
            if (nd < dist->data[v]) {
                dist->data[v] = nd;
                if (pq_len == pq_cap) {
                    pq_cap *= 2;
                    pq = (VrotePQItem *)vrote_xrealloc(pq, (size_t)pq_cap * sizeof(VrotePQItem));
                }
                int64_t i = pq_len++;
                while (i > 0) {
                    int64_t p = (i - 1) >> 1;
                    if (pq[p].dist <= nd) break;
                    pq[i] = pq[p];
                    i = p;
                }
                pq[i] = (VrotePQItem){nd, v};
            }
        }
    }
    free(pq);
    return dist;
}

VroteVec *vrote_rt_graph_topo_sort(VroteGraph *g) {
    int64_t *indeg = (int64_t *)vrote_xcalloc((size_t)(g->n ? g->n : 1), sizeof(int64_t));
    for (int64_t e = 0; e < g->m; e++) indeg[g->to[e]]++;

    VroteVec *order = vrote_rt_vec_with_cap(g->n);
    int64_t qh = 0;
    for (int64_t i = 0; i < g->n; i++) {
        if (indeg[i] == 0) vrote_rt_vec_push(order, i);
    }
    while (qh < order->len) {
        int64_t u = order->data[qh++];
        for (int64_t e = g->head[u]; e != -1; e = g->next[e]) {
            int64_t v = g->to[e];
            if (--indeg[v] == 0) vrote_rt_vec_push(order, v);
        }
    }
    free(indeg);
    return order;
}

/* ============================================================================
 * Math, Bit Manipulation & Number Theory
 * ============================================================================ */

int64_t vrote_rt_abs(int64_t a) { return a < 0 ? -a : a; }
int64_t vrote_rt_min(int64_t a, int64_t b) { return a < b ? a : b; }
int64_t vrote_rt_max(int64_t a, int64_t b) { return a > b ? a : b; }

int64_t vrote_rt_popcount(int64_t x) { return (int64_t)__builtin_popcountll((unsigned long long)x); }
int64_t vrote_rt_ctz(int64_t x) { return x == 0 ? 64 : (int64_t)__builtin_ctzll((unsigned long long)x); }
int64_t vrote_rt_clz(int64_t x) { return x == 0 ? 64 : (int64_t)__builtin_clzll((unsigned long long)x); }

int64_t vrote_rt_gcd(int64_t a, int64_t b) {
    if (a < 0) a = -a;
    if (b < 0) b = -b;
    while (b != 0) {
        int64_t t = a % b;
        a = b;
        b = t;
    }
    return a;
}

int64_t vrote_rt_lcm(int64_t a, int64_t b) {
    if (a == 0 || b == 0) return 0;
    int64_t g = vrote_rt_gcd(a, b);
    int64_t res = (a / g) * b;
    return res < 0 ? -res : res;
}

static uint64_t vrote_mul_mod(uint64_t a, uint64_t b, uint64_t mod) {
    return (uint64_t)(((__uint128_t)a * b) % mod);
}

static uint64_t vrote_pow_mod_u64(uint64_t base, uint64_t exp, uint64_t mod) {
    uint64_t res = 1 % mod;
    base %= mod;
    while (exp > 0) {
        if (exp & 1) res = vrote_mul_mod(res, base, mod);
        base = vrote_mul_mod(base, base, mod);
        exp >>= 1;
    }
    return res;
}

int64_t vrote_rt_mod_pow(int64_t base, int64_t exp, int64_t mod) {
    if (mod <= 0) vrote_die("mod_pow: mod must be positive");
    if (exp < 0) vrote_die("mod_pow: negative exponent");
    int64_t b = base % mod;
    if (b < 0) b += mod;
    return (int64_t)vrote_pow_mod_u64((uint64_t)b, (uint64_t)exp, (uint64_t)mod);
}

/* Extended Euclidean modular inverse (works for any coprime mod > 0). */
int64_t vrote_rt_mod_inv(int64_t a, int64_t mod) {
    if (mod <= 0) vrote_die("mod_inv: mod must be positive");
    int64_t t = 0, newt = 1;
    int64_t r = mod, newr = a % mod;
    if (newr < 0) newr += mod;
    while (newr != 0) {
        int64_t q = r / newr;
        int64_t tmp = t - q * newt;
        t = newt;
        newt = tmp;
        tmp = r - q * newr;
        r = newr;
        newr = tmp;
    }
    if (r != 1) vrote_die("mod_inv: value is not invertible modulo mod");
    if (t < 0) t += mod;
    return t;
}

/* Deterministic Miller-Rabin primality test for all 64-bit signed integers. */
int64_t vrote_rt_is_prime(int64_t n) {
    if (n < 2) return 0;
    static const uint64_t small[] = {2, 3, 5, 7, 11, 13, 17, 19, 23, 29, 31, 37};
    for (int i = 0; i < 12; i++) {
        if ((uint64_t)n == small[i]) return 1;
        if ((uint64_t)n % small[i] == 0) return 0;
    }
    uint64_t u = (uint64_t)n;
    uint64_t d = u - 1;
    int s = 0;
    while ((d & 1) == 0) {
        d >>= 1;
        s++;
    }
    for (int i = 0; i < 12; i++) {
        uint64_t a = small[i];
        if (a >= u) break;
        uint64_t x = vrote_pow_mod_u64(a, d, u);
        if (x == 1 || x == u - 1) continue;
        int composite = 1;
        for (int r = 1; r < s; r++) {
            x = vrote_mul_mod(x, x, u);
            if (x == u - 1) {
                composite = 0;
                break;
            }
        }
        if (composite) return 0;
    }
    return 1;
}

/* Bit-packed odd-only Sieve of Eratosthenes: uses only n/16 bytes! */
VroteVec *vrote_rt_sieve(int64_t n) {
    VroteVec *primes = vrote_rt_vec_new();
    if (n < 2) return primes;
    vrote_rt_vec_push(primes, 2);
    if (n == 2) return primes;

    int64_t half = (n - 1) >> 1; /* represents odd number 2*i + 1 for i in [1..half] */
    size_t nbytes = (size_t)((half >> 3) + 1);
    uint8_t *comp = (uint8_t *)vrote_xcalloc(nbytes, 1);

    for (int64_t p = 3; p * p <= n; p += 2) {
        int64_t idx = p >> 1;
        if (comp[idx >> 3] & (1u << (idx & 7))) continue;
        for (int64_t m = p * p; m <= n; m += 2 * p) {
            int64_t midx = m >> 1;
            comp[midx >> 3] |= (uint8_t)(1u << (midx & 7));
        }
    }
    for (int64_t i = 1; i <= half; i++) {
        if (!(comp[i >> 3] & (1u << (i & 7)))) {
            vrote_rt_vec_push(primes, 2 * i + 1);
        }
    }
    free(comp);
    return primes;
}

/* ============================================================================
 * String Algorithms: KMP & Z-Function (O(n + m) time)
 * ============================================================================ */

int64_t vrote_rt_str_len(const char *s) { return (int64_t)strlen(s); }

char *vrote_rt_str_concat(const char *a, const char *b) {
    size_t la = strlen(a);
    size_t lb = strlen(b);
    char *out = (char *)vrote_xmalloc(la + lb + 1);
    memcpy(out, a, la);
    memcpy(out + la, b, lb);
    out[la + lb] = '\0';
    return out;
}

int64_t vrote_rt_str_char_at(const char *s, int64_t i) {
    int64_t n = (int64_t)strlen(s);
    if (i < 0 || i >= n) vrote_die("str_char_at index out of bounds");
    return (int64_t)(unsigned char)s[i];
}

static int64_t *vrote_kmp_lps(const char *pat, int64_t m) {
    int64_t *lps = (int64_t *)vrote_xcalloc((size_t)(m ? m : 1), sizeof(int64_t));
    for (int64_t i = 1, j = 0; i < m; i++) {
        while (j > 0 && pat[i] != pat[j]) j = lps[j - 1];
        if (pat[i] == pat[j]) j++;
        lps[i] = j;
    }
    return lps;
}

int64_t vrote_rt_str_kmp_search(const char *text, const char *pat) {
    int64_t n = (int64_t)strlen(text);
    int64_t m = (int64_t)strlen(pat);
    if (m == 0) return 0;
    if (m > n) return -1;
    int64_t *lps = vrote_kmp_lps(pat, m);
    int64_t res = -1;
    for (int64_t i = 0, j = 0; i < n; i++) {
        while (j > 0 && text[i] != pat[j]) j = lps[j - 1];
        if (text[i] == pat[j]) {
            j++;
            if (j == m) {
                res = i - m + 1;
                break;
            }
        }
    }
    free(lps);
    return res;
}

int64_t vrote_rt_str_kmp_count(const char *text, const char *pat) {
    int64_t n = (int64_t)strlen(text);
    int64_t m = (int64_t)strlen(pat);
    if (m == 0) return n + 1;
    if (m > n) return 0;
    int64_t *lps = vrote_kmp_lps(pat, m);
    int64_t count = 0;
    for (int64_t i = 0, j = 0; i < n; i++) {
        while (j > 0 && text[i] != pat[j]) j = lps[j - 1];
        if (text[i] == pat[j]) {
            j++;
            if (j == m) {
                count++;
                j = lps[j - 1];
            }
        }
    }
    free(lps);
    return count;
}

VroteVec *vrote_rt_str_z_array(const char *s) {
    int64_t n = (int64_t)strlen(s);
    VroteVec *z = vrote_rt_vec_with_size(n, 0);
    if (n == 0) return z;
    z->data[0] = n;
    for (int64_t i = 1, l = 0, r = 0; i < n; i++) {
        if (i < r) {
            int64_t k = r - i;
            z->data[i] = z->data[i - l] < k ? z->data[i - l] : k;
        }
        while (i + z->data[i] < n && s[z->data[i]] == s[i + z->data[i]]) {
            z->data[i]++;
        }
        if (i + z->data[i] > r) {
            l = i;
            r = i + z->data[i];
        }
    }
    return z;
}

/* ============================================================================
 * Lazy Segment Tree: lseg (range-add + range-sum, 0-based inclusive [l..r])
 * ============================================================================ */

typedef struct {
    int64_t *tree;
    int64_t *lazy;
    int64_t n;
} VroteLSeg;

VroteLSeg *vrote_rt_lseg_sum(int64_t n) {
    if (n < 0) vrote_die("lseg_sum: negative size");
    VroteLSeg *st = (VroteLSeg *)vrote_xmalloc(sizeof(VroteLSeg));
    st->n = n;
    size_t sz = n > 0 ? (size_t)(4 * n) : 1;
    st->tree = (int64_t *)vrote_xcalloc(sz, sizeof(int64_t));
    st->lazy = (int64_t *)vrote_xcalloc(sz, sizeof(int64_t));
    return st;
}

static void vrote_lseg_build(VroteLSeg *st, const int64_t *a, int64_t node, int64_t l, int64_t r) {
    if (l == r) {
        st->tree[node] = a[l];
        return;
    }
    int64_t mid = l + ((r - l) >> 1);
    vrote_lseg_build(st, a, node << 1, l, mid);
    vrote_lseg_build(st, a, node << 1 | 1, mid + 1, r);
    st->tree[node] = st->tree[node << 1] + st->tree[node << 1 | 1];
}

VroteLSeg *vrote_rt_lseg_sum_from_vec(VroteVec *v) {
    VroteLSeg *st = vrote_rt_lseg_sum(v->len);
    if (v->len > 0) vrote_lseg_build(st, v->data, 1, 0, v->len - 1);
    return st;
}

void vrote_rt_lseg_free(VroteLSeg *st) {
    if (!st) return;
    free(st->tree);
    free(st->lazy);
    free(st);
}

static void vrote_lseg_push(VroteLSeg *st, int64_t node, int64_t l, int64_t r) {
    int64_t d = st->lazy[node];
    if (d == 0) return;
    int64_t mid = l + ((r - l) >> 1);
    st->tree[node << 1] += d * (mid - l + 1);
    st->lazy[node << 1] += d;
    st->tree[node << 1 | 1] += d * (r - mid);
    st->lazy[node << 1 | 1] += d;
    st->lazy[node] = 0;
}

static void vrote_lseg_add_rec(VroteLSeg *st, int64_t node, int64_t l, int64_t r, int64_t ql, int64_t qr, int64_t d) {
    if (qr < l || r < ql) return;
    if (ql <= l && r <= qr) {
        st->tree[node] += d * (r - l + 1);
        st->lazy[node] += d;
        return;
    }
    vrote_lseg_push(st, node, l, r);
    int64_t mid = l + ((r - l) >> 1);
    vrote_lseg_add_rec(st, node << 1, l, mid, ql, qr, d);
    vrote_lseg_add_rec(st, node << 1 | 1, mid + 1, r, ql, qr, d);
    st->tree[node] = st->tree[node << 1] + st->tree[node << 1 | 1];
}

static int64_t vrote_lseg_query_rec(VroteLSeg *st, int64_t node, int64_t l, int64_t r, int64_t ql, int64_t qr) {
    if (qr < l || r < ql) return 0;
    if (ql <= l && r <= qr) return st->tree[node];
    vrote_lseg_push(st, node, l, r);
    int64_t mid = l + ((r - l) >> 1);
    return vrote_lseg_query_rec(st, node << 1, l, mid, ql, qr) +
           vrote_lseg_query_rec(st, node << 1 | 1, mid + 1, r, ql, qr);
}

void vrote_rt_lseg_add(VroteLSeg *st, int64_t l, int64_t r, int64_t delta) {
    if (!st || st->n == 0 || l > r) return;
    if (l < 0) l = 0;
    if (r >= st->n) r = st->n - 1;
    vrote_lseg_add_rec(st, 1, 0, st->n - 1, l, r, delta);
}

int64_t vrote_rt_lseg_query(VroteLSeg *st, int64_t l, int64_t r) {
    if (!st || st->n == 0 || l > r) return 0;
    if (l < 0) l = 0;
    if (r >= st->n) r = st->n - 1;
    return vrote_lseg_query_rec(st, 1, 0, st->n - 1, l, r);
}

/* ============================================================================
 * Advanced Graph Algorithms: SCC (iterative Kosaraju), Bellman-Ford, MST
 * ============================================================================ */

VroteVec *vrote_rt_graph_scc(VroteGraph *g) {
    int64_t n = g->n;
    VroteVec *comp = vrote_rt_vec_with_size(n, -1);
    if (n == 0) return comp;

    /* Build reverse graph head/to/next */
    int64_t *rhead = (int64_t *)vrote_xmalloc((size_t)n * sizeof(int64_t));
    for (int64_t i = 0; i < n; i++) rhead[i] = -1;
    int64_t *rto = (int64_t *)vrote_xmalloc((size_t)(g->m ? g->m : 1) * sizeof(int64_t));
    int64_t *rnext = (int64_t *)vrote_xmalloc((size_t)(g->m ? g->m : 1) * sizeof(int64_t));
    int64_t rm = 0;
    for (int64_t u = 0; u < n; u++) {
        for (int64_t e = g->head[u]; e != -1; e = g->next[e]) {
            int64_t v = g->to[e];
            rto[rm] = u;
            rnext[rm] = rhead[v];
            rhead[v] = rm++;
        }
    }

    /* Iterative DFS pass 1: compute finish order */
    uint8_t *vis = (uint8_t *)vrote_xcalloc((size_t)n, 1);
    int64_t *order = (int64_t *)vrote_xmalloc((size_t)n * sizeof(int64_t));
    int64_t ord_len = 0;
    int64_t *st_u = (int64_t *)vrote_xmalloc((size_t)n * sizeof(int64_t));
    int64_t *st_e = (int64_t *)vrote_xmalloc((size_t)n * sizeof(int64_t));

    for (int64_t s = 0; s < n; s++) {
        if (vis[s]) continue;
        int64_t top = 0;
        vis[s] = 1;
        st_u[top] = s;
        st_e[top] = g->head[s];
        top++;
        while (top > 0) {
            int64_t u = st_u[top - 1];
            int64_t e = st_e[top - 1];
            if (e == -1) {
                order[ord_len++] = u;
                top--;
            } else {
                st_e[top - 1] = g->next[e];
                int64_t v = g->to[e];
                if (!vis[v]) {
                    vis[v] = 1;
                    st_u[top] = v;
                    st_e[top] = g->head[v];
                    top++;
                }
            }
        }
    }

    /* Iterative DFS pass 2 on reverse graph */
    int64_t cid = 0;
    int64_t *stk = st_u;
    for (int64_t i = ord_len - 1; i >= 0; i--) {
        int64_t s = order[i];
        if (comp->data[s] != -1) continue;
        int64_t top = 0;
        comp->data[s] = cid;
        stk[top++] = s;
        while (top > 0) {
            int64_t u = stk[--top];
            for (int64_t e = rhead[u]; e != -1; e = rnext[e]) {
                int64_t v = rto[e];
                if (comp->data[v] == -1) {
                    comp->data[v] = cid;
                    stk[top++] = v;
                }
            }
        }
        cid++;
    }

    free(rhead);
    free(rto);
    free(rnext);
    free(vis);
    free(order);
    free(st_u);
    free(st_e);
    return comp;
}

VroteVec *vrote_rt_graph_bellman_ford(VroteGraph *g, int64_t src) {
    if (src < 0 || src >= g->n) vrote_die("graph_bellman_ford src out of bounds");
    VroteVec *dist = vrote_rt_vec_with_size(g->n, VROTE_INF);
    dist->data[src] = 0;

    int64_t *from = (int64_t *)vrote_xmalloc((size_t)(g->m ? g->m : 1) * sizeof(int64_t));
    for (int64_t u = 0; u < g->n; u++) {
        for (int64_t e = g->head[u]; e != -1; e = g->next[e]) from[e] = u;
    }

    int updated = 0;
    for (int64_t iter = 0; iter < g->n; iter++) {
        updated = 0;
        for (int64_t e = 0; e < g->m; e++) {
            int64_t u = from[e], v = g->to[e], w = g->weight[e];
            if (dist->data[u] < VROTE_INF && dist->data[u] + w < dist->data[v]) {
                dist->data[v] = dist->data[u] + w;
                updated = 1;
            }
        }
        if (!updated) break;
    }
    free(from);
    if (updated) {
        /* Negative cycle reachable from src: return empty vec */
        dist->len = 0;
    }
    return dist;
}

typedef struct {
    int64_t w;
    int64_t u;
    int64_t v;
} VroteEdge;

static int vrote_edge_cmp(const void *a, const void *b) {
    int64_t wa = ((const VroteEdge *)a)->w;
    int64_t wb = ((const VroteEdge *)b)->w;
    return (wa > wb) - (wa < wb);
}

int64_t vrote_rt_graph_mst(VroteGraph *g) {
    if (g->n <= 1 || g->m == 0) return 0;
    VroteEdge *edges = (VroteEdge *)vrote_xmalloc((size_t)g->m * sizeof(VroteEdge));
    for (int64_t u = 0; u < g->n; u++) {
        for (int64_t e = g->head[u]; e != -1; e = g->next[e]) {
            edges[e].u = u;
            edges[e].v = g->to[e];
            edges[e].w = g->weight[e];
        }
    }
    qsort(edges, (size_t)g->m, sizeof(VroteEdge), vrote_edge_cmp);
    VroteDSU *d = vrote_rt_dsu_new(g->n);
    int64_t total = 0;
    for (int64_t i = 0; i < g->m; i++) {
        if (vrote_rt_dsu_union(d, edges[i].u, edges[i].v)) {
            total += edges[i].w;
            if (d->components == 1) break;
        }
    }
    vrote_rt_dsu_free(d);
    free(edges);
    return total;
}

/* ============================================================================
 * Combinatorics, Number Theory & Extra String Algorithms
 * ============================================================================ */

int64_t vrote_rt_nck(int64_t n, int64_t k, int64_t mod) {
    if (mod <= 0) vrote_die("nck: mod must be positive");
    if (k < 0 || k > n) return 0;
    if (k > n - k) k = n - k;
    int64_t num = 1, den = 1;
    for (int64_t i = 0; i < k; i++) {
        num = (int64_t)(((__int128)num * ((n - i) % mod)) % mod);
        den = (int64_t)(((__int128)den * ((i + 1) % mod)) % mod);
    }
    return (int64_t)(((__int128)num * vrote_rt_mod_inv(den, mod)) % mod);
}

VroteVec *vrote_rt_ext_gcd(int64_t a, int64_t b) {
    int64_t old_r = a, r = b;
    int64_t old_s = 1, s = 0;
    int64_t old_t = 0, t = 1;
    while (r != 0) {
        int64_t q = old_r / r;
        int64_t tmp;
        tmp = old_r - q * r; old_r = r; r = tmp;
        tmp = old_s - q * s; old_s = s; s = tmp;
        tmp = old_t - q * t; old_t = t; t = tmp;
    }
    VroteVec *res = vrote_rt_vec_with_cap(3);
    vrote_rt_vec_push(res, old_r);
    vrote_rt_vec_push(res, old_s);
    vrote_rt_vec_push(res, old_t);
    return res;
}

int64_t vrote_rt_euler_phi(int64_t n) {
    if (n <= 0) return 0;
    int64_t res = n;
    for (int64_t p = 2; p * p <= n; p++) {
        if (n % p == 0) {
            while (n % p == 0) n /= p;
            res -= res / p;
        }
    }
    if (n > 1) res -= res / n;
    return res;
}

VroteVec *vrote_rt_divisors(int64_t n) {
    VroteVec *small = vrote_rt_vec_new();
    VroteVec *large = vrote_rt_vec_new();
    if (n <= 0) { vrote_rt_vec_free(large); return small; }
    for (int64_t i = 1; i * i <= n; i++) {
        if (n % i == 0) {
            vrote_rt_vec_push(small, i);
            if (i * i != n) vrote_rt_vec_push(large, n / i);
        }
    }
    for (int64_t i = large->len - 1; i >= 0; i--) {
        vrote_rt_vec_push(small, large->data[i]);
    }
    vrote_rt_vec_free(large);
    return small;
}

VroteVec *vrote_rt_prime_factors(int64_t n) {
    VroteVec *f = vrote_rt_vec_new();
    if (n <= 1) return f;
    while ((n & 1) == 0) { vrote_rt_vec_push(f, 2); n >>= 1; }
    for (int64_t p = 3; p * p <= n; p += 2) {
        while (n % p == 0) {
            vrote_rt_vec_push(f, p);
            n /= p;
        }
    }
    if (n > 1) vrote_rt_vec_push(f, n);
    return f;
}

int64_t vrote_rt_isqrt(int64_t n) {
    if (n < 0) vrote_die("isqrt: negative input");
    if (n < 2) return n;
    uint64_t u = (uint64_t)n;
    uint64_t lo = 1, hi = u < 3037000499ULL ? u : 3037000499ULL;
    uint64_t ans = 1;
    while (lo <= hi) {
        uint64_t mid = lo + ((hi - lo) >> 1);
        if (mid * mid <= u) {
            ans = mid;
            lo = mid + 1;
        } else {
            hi = mid - 1;
        }
    }
    return (int64_t)ans;
}

/* Fast doubling Fibonacci mod m: O(log n) for n up to 10^18 */
int64_t vrote_rt_fib_mod(int64_t n, int64_t mod) {
    if (mod <= 0) vrote_die("fib_mod: mod must be positive");
    if (n <= 0) return 0;
    uint64_t a = 0, b = 1, m = (uint64_t)mod;
    for (int bit = 63 - __builtin_clzll((unsigned long long)n); bit >= 0; bit--) {
        uint64_t two_b_minus_a = (2 * b + m - a) % m;
        uint64_t c = vrote_mul_mod(a, two_b_minus_a, m);
        uint64_t d = (vrote_mul_mod(a, a, m) + vrote_mul_mod(b, b, m)) % m;
        if ((n >> bit) & 1) {
            a = d;
            b = (c + d) % m;
        } else {
            a = c;
            b = d;
        }
    }
    return (int64_t)a;
}

/* Manacher's O(n) longest palindromic substring length */
int64_t vrote_rt_str_manacher(const char *s) {
    int64_t n = (int64_t)strlen(s);
    if (n <= 1) return n;
    int64_t *d1 = (int64_t *)vrote_xcalloc((size_t)n, sizeof(int64_t));
    int64_t *d2 = (int64_t *)vrote_xcalloc((size_t)n, sizeof(int64_t));
    int64_t best = 1;
    for (int64_t i = 0, l = 0, r = -1; i < n; i++) {
        int64_t k = (i > r) ? 1 : (d1[l + r - i] < r - i + 1 ? d1[l + r - i] : r - i + 1);
        while (i - k >= 0 && i + k < n && s[i - k] == s[i + k]) k++;
        d1[i] = k--;
        if (i + k > r) { l = i - k; r = i + k; }
        if (2 * d1[i] - 1 > best) best = 2 * d1[i] - 1;
    }
    for (int64_t i = 0, l = 0, r = -1; i < n; i++) {
        int64_t k = (i > r) ? 0 : (d2[l + r - i + 1] < r - i + 1 ? d2[l + r - i + 1] : r - i + 1);
        while (i - k - 1 >= 0 && i + k < n && s[i - k - 1] == s[i + k]) k++;
        d2[i] = k--;
        if (i + k > r) { l = i - k - 1; r = i + k; }
        if (2 * d2[i] > best) best = 2 * d2[i];
    }
    free(d1);
    free(d2);
    return best;
}

/* 64-bit polynomial rolling hash mod 2^61 - 1 (Mersenne prime) */
int64_t vrote_rt_str_rolling_hash(const char *s) {
    const uint64_t MOD = (1ULL << 61) - 1;
    const uint64_t BASE = 1315423911ULL;
    uint64_t h = 0;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        h = (uint64_t)(((__uint128_t)h * BASE + (uint64_t)(*p + 1)) % MOD);
    }
    return (int64_t)h;
}
