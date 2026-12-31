/*
 * vrote_core_ext.c — Higher-order functional combinators (first-class fn pointers),
 * custom-comparator sort, stderr diagnostics (eprint), and panic.
 */

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
} VcVec;

typedef struct {
    char **data;
    int64_t len;
    int64_t cap;
} VcStrVec;

extern VcVec *vrote_rt_vec_new(void);
extern VcVec *vrote_rt_vec_with_cap(int64_t cap);
extern void vrote_rt_vec_push(VcVec *v, int64_t x);
extern VcStrVec *vrote_rt_strvec_new(void);
extern void vrote_rt_strvec_push(VcStrVec *v, const char *s);

/* ============================================================================
 * Diagnostics: eprint & panic
 * ============================================================================ */

void vrote_rt_eprint_str(const char *s) {
    fprintf(stderr, "%s\n", s ? s : "");
    fflush(stderr);
}

void vrote_rt_eprint_int(int64_t x) {
    fprintf(stderr, "%lld\n", (long long)x);
    fflush(stderr);
}

void vrote_rt_eprint_float(double x) {
    fprintf(stderr, "%.10g\n", x);
    fflush(stderr);
}

void vrote_rt_eprint_bool(int64_t x) {
    fprintf(stderr, "%s\n", x ? "true" : "false");
    fflush(stderr);
}

void vrote_rt_panic(const char *msg) {
    fprintf(stderr, "vrote panic: %s\n", msg ? msg : "");
    fflush(stderr);
    exit(1);
}

/* ============================================================================
 * Higher-Order Functional Combinators on vec
 * Note: vrote bool-returning functions return LLVM i1 (0/1 in low bit).
 * ============================================================================ */

typedef int64_t (*VcIntToInt)(int64_t);
typedef int64_t (*VcIntToBool)(int64_t);
typedef int64_t (*VcIntIntToInt)(int64_t, int64_t);
typedef void    (*VcIntToVoid)(int64_t);
typedef int64_t (*VcIntIntToBool)(int64_t, int64_t);

VcVec *vrote_rt_vec_map(VcVec *v, VcIntToInt fn) {
    VcVec *out = vrote_rt_vec_with_cap(v->len);
    for (int64_t i = 0; i < v->len; i++) {
        vrote_rt_vec_push(out, fn(v->data[i]));
    }
    return out;
}

VcVec *vrote_rt_vec_filter(VcVec *v, VcIntToBool pred) {
    VcVec *out = vrote_rt_vec_new();
    for (int64_t i = 0; i < v->len; i++) {
        if (pred(v->data[i]) & 1) vrote_rt_vec_push(out, v->data[i]);
    }
    return out;
}

int64_t vrote_rt_vec_reduce(VcVec *v, int64_t init, VcIntIntToInt fn) {
    int64_t acc = init;
    for (int64_t i = 0; i < v->len; i++) {
        acc = fn(acc, v->data[i]);
    }
    return acc;
}

void vrote_rt_vec_for_each(VcVec *v, VcIntToVoid fn) {
    for (int64_t i = 0; i < v->len; i++) {
        fn(v->data[i]);
    }
}

int64_t vrote_rt_vec_any(VcVec *v, VcIntToBool pred) {
    for (int64_t i = 0; i < v->len; i++) {
        if (pred(v->data[i]) & 1) return 1;
    }
    return 0;
}

int64_t vrote_rt_vec_all(VcVec *v, VcIntToBool pred) {
    for (int64_t i = 0; i < v->len; i++) {
        if (!(pred(v->data[i]) & 1)) return 0;
    }
    return 1;
}

/* Top-down merge sort with custom comparator cmp(a, b) -> bool (true if a before b). */
static void vc_mergesort(int64_t *a, int64_t *tmp, int64_t l, int64_t r, VcIntIntToBool cmp) {
    if (r - l <= 1) return;
    int64_t m = l + ((r - l) >> 1);
    vc_mergesort(a, tmp, l, m, cmp);
    vc_mergesort(a, tmp, m, r, cmp);
    int64_t i = l, j = m, k = l;
    while (i < m && j < r) {
        if (cmp(a[i], a[j]) & 1) tmp[k++] = a[i++];
        else tmp[k++] = a[j++];
    }
    while (i < m) tmp[k++] = a[i++];
    while (j < r) tmp[k++] = a[j++];
    memcpy(a + l, tmp + l, (size_t)(r - l) * sizeof(int64_t));
}

void vrote_rt_vec_sort_by(VcVec *v, VcIntIntToBool cmp) {
    if (v->len <= 1) return;
    int64_t *tmp = (int64_t *)malloc((size_t)v->len * sizeof(int64_t));
    if (!tmp) {
        fprintf(stderr, "vrote runtime error: out of memory\n");
        exit(1);
    }
    vc_mergesort(v->data, tmp, 0, v->len, cmp);
    free(tmp);
}

/* ============================================================================
 * Higher-Order Functional Combinators on strvec
 * ============================================================================ */

typedef char   *(*VcStrToStr)(const char *);
typedef int64_t (*VcStrToBool)(const char *);

VcStrVec *vrote_rt_strvec_map(VcStrVec *v, VcStrToStr fn) {
    VcStrVec *out = vrote_rt_strvec_new();
    for (int64_t i = 0; i < v->len; i++) {
        vrote_rt_strvec_push(out, fn(v->data[i]));
    }
    return out;
}

VcStrVec *vrote_rt_strvec_filter(VcStrVec *v, VcStrToBool pred) {
    VcStrVec *out = vrote_rt_strvec_new();
    for (int64_t i = 0; i < v->len; i++) {
        if (pred(v->data[i]) & 1) vrote_rt_strvec_push(out, v->data[i]);
    }
    return out;
}
