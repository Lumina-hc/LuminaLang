#include "lumina.h"
#include <errno.h>
#ifdef _WIN32
#include <windows.h>
#include <shellapi.h>
#endif

int64_t lumf_main(void);

int64_t lum_argc_g = 0;
char **lum_argv_g = NULL;

typedef struct LumBlock {
    struct LumBlock *next;
    size_t used;
    size_t cap;
    char *data;
} LumBlock;

static LumBlock *lum_arena = NULL;

void *lum_alloc(size_t n) {
    n = (n + 15u) & ~(size_t)15u;
    if (!lum_arena || lum_arena->used + n > lum_arena->cap) {
        size_t cap = n > 65536u ? n : 65536u;
        LumBlock *b = (LumBlock *)malloc(sizeof(LumBlock) + cap);
        if (!b) {
            fputs("runtime error: out of memory\n", stderr);
            exit(1);
        }
        b->data = (char *)(b + 1);
        b->cap = cap;
        b->used = 0;
        b->next = lum_arena;
        lum_arena = b;
    }
    void *p = lum_arena->data + lum_arena->used;
    lum_arena->used += n;
    return p;
}

void lum_arena_free_all(void) {
    LumBlock *b = lum_arena;
    while (b) {
        LumBlock *n = b->next;
        free(b);
        b = n;
    }
    lum_arena = NULL;
}

int main(int argc, char **argv) {
    lum_argc_g = (int64_t)argc;
    lum_argv_g = argv;
    int64_t rc = lumf_main();
    fflush(stdout);
    lum_arena_free_all();
    return (int)rc;
}

char *lum_dup(const char *s) {
    if (!s) s = "";
    size_t n = strlen(s);
    char *r = (char *)lum_alloc(n + 1);
    memcpy(r, s, n + 1);
    return r;
}

int lum_str_eq(const char *a, const char *b) {
    if (!a) a = "";
    if (!b) b = "";
    return strcmp(a, b) == 0;
}

const char *lum_str_concat(const char *a, const char *b) {
    if (!a) a = "";
    if (!b) b = "";
    size_t la = strlen(a), lb = strlen(b);
    char *r = (char *)lum_alloc(la + lb + 1);
    memcpy(r, a, la);
    memcpy(r + la, b, lb + 1);
    return r;
}

static int utf8_seq_len(unsigned char c) {
    if (c < 0x80) return 1;
    if ((c >> 5) == 0x6) return 2;
    if ((c >> 4) == 0xE) return 3;
    if ((c >> 3) == 0x1E) return 4;
    return 1;
}

int64_t lum_utf8_len(const char *s) {
    if (!s) return 0;
    const unsigned char *p = (const unsigned char *)s;
    int64_t n = 0;
    while (*p) { p += utf8_seq_len(*p); n++; }
    return n;
}

const char *lum_utf8_at(const char *s, int64_t idx) {
    if (!s) return lum_dup("");
    const unsigned char *p = (const unsigned char *)s;
    while (idx > 0 && *p) { p += utf8_seq_len(*p); idx--; }
    if (!*p) return lum_dup("");
    int len = utf8_seq_len(*p);
    char *r = (char *)lum_alloc((size_t)len + 1);
    memcpy(r, p, (size_t)len);
    r[len] = 0;
    return r;
}

int64_t lum_str_len_bytes(const char *s) {
    return s ? (int64_t)strlen(s) : 0;
}

int64_t lum_ord(const char *s) {
    if (!s || !*s) return 0;
    const unsigned char *p = (const unsigned char *)s;
    int len = utf8_seq_len(*p);
    int64_t cp = 0;
    switch (len) {
        case 1: cp = p[0]; break;
        case 2: cp = (int64_t)(p[0] & 0x1F) << 6 | (p[1] & 0x3F); break;
        case 3: cp = (int64_t)(p[0] & 0x0F) << 12 | (int64_t)(p[1] & 0x3F) << 6 | (p[2] & 0x3F); break;
        case 4: cp = (int64_t)(p[0] & 0x07) << 18 | (int64_t)(p[1] & 0x3F) << 12 |
                    (int64_t)(p[2] & 0x3F) << 6 | (p[3] & 0x3F); break;
        default: cp = p[0]; break;
    }
    return cp;
}

const char *lum_chr(int64_t cp) {
    unsigned char b[5];
    int n = 0;
    if (cp < 0) cp = 0xFFFD;
    if (cp < 0x80) {
        b[n++] = (unsigned char)cp;
    } else if (cp < 0x800) {
        b[n++] = (unsigned char)(0xC0 | (cp >> 6));
        b[n++] = (unsigned char)(0x80 | (cp & 0x3F));
    } else if (cp < 0x10000) {
        b[n++] = (unsigned char)(0xE0 | (cp >> 12));
        b[n++] = (unsigned char)(0x80 | ((cp >> 6) & 0x3F));
        b[n++] = (unsigned char)(0x80 | (cp & 0x3F));
    } else if (cp < 0x110000) {
        b[n++] = (unsigned char)(0xF0 | (cp >> 18));
        b[n++] = (unsigned char)(0x80 | ((cp >> 12) & 0x3F));
        b[n++] = (unsigned char)(0x80 | ((cp >> 6) & 0x3F));
        b[n++] = (unsigned char)(0x80 | (cp & 0x3F));
    } else {
        cp = 0xFFFD;
        b[n++] = (unsigned char)(0xE0 | (cp >> 12));
        b[n++] = (unsigned char)(0x80 | ((cp >> 6) & 0x3F));
        b[n++] = (unsigned char)(0x80 | (cp & 0x3F));
    }
    b[n] = 0;
    char *r = (char *)lum_alloc((size_t)n + 1);
    memcpy(r, b, (size_t)n + 1);
    return r;
}

int64_t lum_byte_len(const char *s) { return s ? (int64_t)strlen(s) : 0; }

int64_t lum_byte_at(const char *s, int64_t i) {
    if (!s || i < 0) return -1;
    size_t n = strlen(s);
    if ((size_t)i >= n) return -1;
    return (int64_t)(unsigned char)s[i];
}

const char *lum_slice(const char *s, int64_t start, int64_t end) {
    if (!s) s = "";
    int64_t n = (int64_t)strlen(s);
    if (start < 0) start = 0;
    if (start > n) start = n;
    if (end < start) end = start;
    if (end > n) end = n;
    int64_t len = end - start;
    char *r = (char *)lum_alloc((size_t)len + 1);
    memcpy(r, s + start, (size_t)len);
    r[len] = 0;
    return r;
}

int lum_str_cmp(const char *a, const char *b) {
    if (!a) a = "";
    if (!b) b = "";
    return strcmp(a, b);
}

double lum_str_parse_f64(const char *s) {
    if (!s) return 0.0;
    return strtod(s, NULL);
}

const char *lum_str_format_f64(double v, int64_t prec) {
    if (prec < 0) prec = 0;
    if (prec > 17) prec = 17;
    char buf[64];
    snprintf(buf, sizeof(buf), "%.*f", (int)prec, v);
    size_t n = strlen(buf);
    char *r = (char *)lum_alloc(n + 1);
    memcpy(r, buf, n + 1);
    return r;
}

int64_t lum_div(int64_t a, int64_t b) {
    if (b == 0) {
        fputs("runtime error: division by zero\n", stderr);
        exit(1);
    }
    int64_t q = a / b;
    if ((a % b != 0) && ((a < 0) != (b < 0))) q--;
    return q;
}

int64_t lum_mod(int64_t a, int64_t b) {
    if (b == 0) {
        fputs("runtime error: modulo by zero\n", stderr);
        exit(1);
    }
    int64_t r = a % b;
    if (r != 0 && ((r < 0) != (b < 0))) r += b;
    return r;
}

int lum_truthy(int64_t v) { return v != 0; }

static int64_t lum_promote(const char *s) {
    if (!s) return 0;
    char *end = NULL;
    long long v = strtoll(s, &end, 10);
    if (end == s) return 0;
    return (int64_t)v;
}

int64_t lum_input(void) {
    char buf[64];
    if (scanf("%63s", buf) != 1) return 0;
    return lum_promote(buf);
}

typedef struct {
    int64_t len;
    int64_t cap;
    int64_t data[1];
} LumSlice;

static void lum_slice_oob(int64_t i, int64_t len) {
    fprintf(stderr, "runtime error: slice index %lld out of range (length %lld)\n",
            (long long)i, (long long)len);
    exit(1);
}

int64_t lum_slice_len(const void *s) {
    if (!s) return 0;
    return ((const LumSlice *)s)->len;
}

void *lum_slice_new(int64_t len) {
    if (len < 0) len = 0;
    int64_t cap = len < 1 ? 1 : len;
    LumSlice *s = (LumSlice *)lum_alloc(offsetof(LumSlice, data) +
                                        (size_t)cap * sizeof(int64_t));
    s->len = len;
    s->cap = cap;
    memset(s->data, 0, (size_t)cap * sizeof(int64_t));
    return s;
}

static LumSlice *lum_slice_grow(void *sp) {
    LumSlice *s = (LumSlice *)sp;
    if (!s) {
        s = (LumSlice *)lum_slice_new(1);
        return s;
    }
    if (s->len >= s->cap) {
        int64_t ncap = s->cap * 2;
        LumSlice *ns = (LumSlice *)lum_alloc(offsetof(LumSlice, data) +
                                             (size_t)ncap * sizeof(int64_t));
        ns->len = s->len;
        ns->cap = ncap;
        memcpy(ns->data, s->data, (size_t)s->len * sizeof(int64_t));
        return ns;
    }
    return s;
}

static int64_t lum_slice_get_raw(const void *sp, int64_t i) {
    const LumSlice *s = (const LumSlice *)sp;
    if (!s || i < 0 || i >= s->len) lum_slice_oob(i, s ? s->len : 0);
    return s->data[i];
}

int64_t lum_slice_get_int(const void *s, int64_t i) {
    return lum_slice_get_raw(s, i);
}

double lum_slice_get_f64(const void *s, int64_t i) {
    int64_t bits = lum_slice_get_raw(s, i);
    double d;
    memcpy(&d, &bits, sizeof(double));
    return d;
}

int64_t lum_slice_get_bool(const void *s, int64_t i) {
    return lum_slice_get_raw(s, i) != 0;
}

const char *lum_slice_get_str(const void *s, int64_t i) {
    const char *p = (const char *)(intptr_t)lum_slice_get_raw(s, i);
    return p ? p : "";
}

static LumSlice *lum_slice_set_raw(void *sp, int64_t i, int64_t v) {
    LumSlice *s = (LumSlice *)sp;
    if (!s || i < 0 || i >= s->len) lum_slice_oob(i, s ? s->len : 0);
    s->data[i] = v;
    return s;
}

void lum_slice_set_int(void *s, int64_t i, int64_t v) {
    (void)lum_slice_set_raw(s, i, v);
}

void lum_slice_set_f64(void *s, int64_t i, double v) {
    int64_t bits;
    memcpy(&bits, &v, sizeof(double));
    (void)lum_slice_set_raw(s, i, bits);
}

void lum_slice_set_bool(void *s, int64_t i, int64_t v) {
    (void)lum_slice_set_raw(s, i, v != 0);
}

void lum_slice_set_str(void *s, int64_t i, const char *v) {
    (void)lum_slice_set_raw(s, i, (int64_t)(intptr_t)(v ? v : ""));
}

void *lum_slice_push_int(void *s, int64_t v) {
    LumSlice *ns = lum_slice_grow(s);
    ns->data[ns->len++] = v;
    return ns;
}

void *lum_slice_push_f64(void *s, double v) {
    LumSlice *ns = lum_slice_grow(s);
    int64_t bits;
    memcpy(&bits, &v, sizeof(double));
    ns->data[ns->len++] = bits;
    return ns;
}

void *lum_slice_push_bool(void *s, int64_t v) {
    LumSlice *ns = lum_slice_grow(s);
    ns->data[ns->len++] = v != 0;
    return ns;
}

void *lum_slice_push_str(void *s, const char *v) {
    LumSlice *ns = lum_slice_grow(s);
    ns->data[ns->len++] = (int64_t)(intptr_t)(v ? v : "");
    return ns;
}

typedef struct LumMapEntry {
    char *key;
    char *val;
    struct LumMapEntry *next;
} LumMapEntry;

typedef struct LumMap {
    int64_t count;
    int64_t nbuckets;
    LumMapEntry **buckets;
} LumMap;

static uint64_t lum_map_hash(const char *s) {
    uint64_t h = 1469598103934665603ULL;
    while (*s) {
        h ^= (unsigned char)*s++;
        h *= 1099511628211ULL;
    }
    return h;
}

void *lum_map_new(void) {
    LumMap *m = (LumMap *)lum_alloc(sizeof(LumMap));
    m->count = 0;
    m->nbuckets = 0;
    m->buckets = NULL;
    return m;
}

static void lum_map_rehash(LumMap *m) {
    int64_t nb = m->nbuckets ? m->nbuckets * 2 : 8;
    LumMapEntry **bk = (LumMapEntry **)lum_alloc((size_t)nb * sizeof(LumMapEntry *));
    memset(bk, 0, (size_t)nb * sizeof(LumMapEntry *));
    for (int64_t i = 0; i < m->nbuckets; i++) {
        LumMapEntry *e = m->buckets[i];
        while (e) {
            LumMapEntry *next = e->next;
            int64_t h = (int64_t)(lum_map_hash(e->key) & (uint64_t)(nb - 1));
            e->next = bk[h];
            bk[h] = e;
            e = next;
        }
    }
    m->buckets = bk;
    m->nbuckets = nb;
}

static LumMapEntry *lum_map_find(LumMap *m, const char *k, int64_t *bucket) {
    if (!m || m->nbuckets == 0) return NULL;
    int64_t h = (int64_t)(lum_map_hash(k) & (uint64_t)(m->nbuckets - 1));
    if (bucket) *bucket = h;
    LumMapEntry *e = m->buckets[h];
    while (e) {
        if (strcmp(e->key, k) == 0) return e;
        e = e->next;
    }
    return NULL;
}

void lum_map_set(void *mp, const char *k, const char *v) {
    LumMap *m = (LumMap *)mp;
    if (!m) {
        fputs("runtime error: nil map\n", stderr);
        exit(1);
    }
    if (!k) k = "";
    if (!v) v = "";
    LumMapEntry *e = lum_map_find(m, k, NULL);
    if (e) {
        e->val = lum_dup(v);
        return;
    }
    if (m->nbuckets == 0 || (m->count + 1) * 4 >= m->nbuckets * 3) lum_map_rehash(m);
    int64_t h = (int64_t)(lum_map_hash(k) & (uint64_t)(m->nbuckets - 1));
    e = (LumMapEntry *)lum_alloc(sizeof(LumMapEntry));
    e->key = lum_dup(k);
    e->val = lum_dup(v);
    e->next = m->buckets[h];
    m->buckets[h] = e;
    m->count++;
}

const char *lum_map_get(void *mp, const char *k) {
    if (!k) k = "";
    LumMapEntry *e = lum_map_find((LumMap *)mp, k, NULL);
    return e ? e->val : "";
}

int64_t lum_map_has(void *mp, const char *k) {
    if (!k) k = "";
    return lum_map_find((LumMap *)mp, k, NULL) ? 1 : 0;
}

int64_t lum_map_del(void *mp, const char *k) {
    LumMap *m = (LumMap *)mp;
    if (!k) k = "";
    if (!m || m->nbuckets == 0) return 0;
    int64_t h = 0;
    LumMapEntry *e = lum_map_find(m, k, &h);
    if (!e) return 0;
    LumMapEntry **pp = &m->buckets[h];
    while (*pp) {
        if (*pp == e) {
            *pp = e->next;
            m->count--;
            return 1;
        }
        pp = &(*pp)->next;
    }
    return 0;
}

int64_t lum_map_len(void *mp) {
    LumMap *m = (LumMap *)mp;
    return m ? m->count : 0;
}

void lum_map_clear(void *mp) {
    LumMap *m = (LumMap *)mp;
    if (!m) return;
    if (m->buckets) memset(m->buckets, 0, (size_t)m->nbuckets * sizeof(LumMapEntry *));
    m->count = 0;
}

void *lum_map_keys(void *mp) {
    LumMap *m = (LumMap *)mp;
    int64_t n = m ? m->count : 0;
    void *s = lum_slice_new(n);
    if (!m || n == 0) return s;
    int64_t i = 0;
    for (int64_t b = 0; b < m->nbuckets; b++) {
        for (LumMapEntry *e = m->buckets[b]; e; e = e->next) {
            lum_slice_set_str(s, i++, e->key);
        }
    }
    return s;
}

const char *lum_fmt_int(int64_t v) {
    char buf[32];
    snprintf(buf, sizeof(buf), "%lld", (long long)v);
    return lum_dup(buf);
}

const char *lum_fmt_f64(double v) {
    char buf[64];
    snprintf(buf, sizeof(buf), "%g", v);
    return lum_dup(buf);
}

const char *lum_fmt_bool(int v) {
    return lum_dup(v ? "true" : "false");
}

void lum_panic(const char *msg) {
    fflush(stdout);
    fprintf(stderr, "runtime error: %s\n", msg ? msg : "");
    exit(1);
}

static int64_t cli_argc = -1;
static char **cli_argv = NULL;
static char *cli_progname = NULL;

static void cli_init(void) {
    if (cli_argc >= 0) return;
#ifdef _WIN32
    int wargc = 0;
    LPWSTR *wargv = CommandLineToArgvW(GetCommandLineW(), &wargc);
    if (!wargv || wargc < 1) {
        cli_argc = 0;
        cli_argv = NULL;
        cli_progname = lum_dup("program");
        return;
    }
    cli_argc = wargc - 1;
    cli_argv = (char **)lum_alloc((size_t)(cli_argc > 0 ? cli_argc : 1) * sizeof(char *));
    cli_progname = lum_dup("program");
    for (int i = 0; i < wargc; i++) {
        int n = WideCharToMultiByte(CP_UTF8, 0, wargv[i], -1, NULL, 0, NULL, NULL);
        char *buf = (char *)lum_alloc((size_t)(n > 0 ? n : 1));
        if (n > 0) WideCharToMultiByte(CP_UTF8, 0, wargv[i], -1, buf, n, NULL, NULL);
        else buf[0] = 0;
        if (i == 0) cli_progname = buf;
        else cli_argv[i - 1] = buf;
    }
    LocalFree(wargv);
#else
    cli_argc = lum_argc_g > 0 ? lum_argc_g - 1 : 0;
    cli_argv = (lum_argv_g && lum_argc_g > 0) ? lum_argv_g + 1 : NULL;
    cli_progname = lum_dup((lum_argv_g && lum_argc_g > 0 && lum_argv_g[0]) ? lum_argv_g[0] : "program");
#endif
}

static const char *cli_prog(void) {
    cli_init();
    const char *p = cli_progname ? cli_progname : "program";
    const char *b = p;
    for (const char *q = p; *q; q++) {
        if (*q == '/' || *q == '\\') b = q + 1;
    }
    return b[0] ? b : "program";
}

typedef struct {
    char *name;
    int kind;
    int req;
    char *def;
} CliRec;

typedef struct {
    int64_t n;
    CliRec *rec;
    char **strs;
    int64_t *ints;
    double *f64s;
    int *bools;
    int *given;
    void **slices;
    int64_t slice_rec;
    char *cmdname;
    int with_name;
} LumCli;

static LumCli *cli_cur = NULL;

#define CLI_ARRAY(k) ((k) >= 5)

static char *cli_ndup(const char *s, size_t n) {
    char *r = (char *)lum_alloc(n + 1);
    if (n) memcpy(r, s, n);
    r[n] = 0;
    return r;
}

static int cli_kind_code(char ch) {
    switch (ch) {
        case 's': return 0;
        case 'i': return 1;
        case 'l': return 2;
        case 'f': return 3;
        case 'b': return 4;
        case 'S': return 5;
        case 'I': return 6;
        case 'L': return 6;
        case 'F': return 7;
        case 'B': return 8;
    }
    return 0;
}

static const char *cli_type_hint(int kind) {
    switch (kind) {
        case 0: return "string";
        case 1: return "i32";
        case 2: return "i64";
        case 3: return "f64";
        case 5: return "string";
        case 6: return "i32";
        case 7: return "f64";
        case 8: return "bool";
    }
    return "";
}

static void cli_parse_spec(LumCli *c, const char *spec) {
    int64_t cap = 1;
    for (const char *p = spec; *p; p++) if (*p == '\x1e') cap++;
    c->rec = (CliRec *)lum_alloc((size_t)cap * sizeof(CliRec));
    const char *p = spec;
    while (*p) {
        const char *end = p;
        while (*end && *end != '\x1e') end++;
        const char *q = p;
        int nf = 0;
        CliRec *r = &c->rec[c->n];
        r->name = NULL;
        r->kind = 0;
        r->req = 0;
        r->def = NULL;
        while (nf < 4 && q <= end) {
            const char *bar = q;
            while (bar < end && *bar != '\x1f') bar++;
            char *val = cli_ndup(q, (size_t)(bar - q));
            if (nf == 0) r->name = val;
            else if (nf == 1) r->kind = cli_kind_code(val[0]);
            else if (nf == 2) r->req = (val[0] == 'r');
            else r->def = val;
            nf++;
            if (bar >= end) break;
            q = bar + 1;
        }
        c->n++;
        if (!*end) break;
        p = end + 1;
    }
}

static char *cli_part(const char *s, int64_t idx) {
    int64_t k = 0;
    const char *p = s ? s : "";
    while (k < idx) {
        const char *e = strchr(p, '\x1e');
        if (!e) return lum_dup("");
        p = e + 1;
        k++;
    }
    const char *e = strchr(p, '\x1e');
    size_t n = e ? (size_t)(e - p) : strlen(p);
    return cli_ndup(p, n);
}

static void cli_print_help(const LumCli *c, const char *cmdname, const char *desc) {
    const char *prog = cli_prog();
    printf("usage: %s", prog);
    if (c->with_name && cmdname && *cmdname) printf(" %s", cmdname);
    int hasopt = 0;
    for (int64_t i = 0; i < c->n; i++) {
        if (!CLI_ARRAY(c->rec[i].kind)) hasopt = 1;
    }
    if (hasopt) printf(" [options]");
    for (int64_t i = 0; i < c->n; i++) {
        if (CLI_ARRAY(c->rec[i].kind)) printf(" <%s...>", c->rec[i].name + 2);
    }
    printf("\n");
    if (desc && *desc) printf("\n%s\n", desc);
    printf("\noptions:\n");
    int w = 12;
    for (int64_t i = 0; i < c->n; i++) {
        const CliRec *r = &c->rec[i];
        char lab[160];
        if (CLI_ARRAY(r->kind)) snprintf(lab, sizeof lab, "  <%s...>", r->name + 2);
        else if (r->kind == 4) snprintf(lab, sizeof lab, "  %s", r->name);
        else snprintf(lab, sizeof lab, "  %s <%s>", r->name, cli_type_hint(r->kind));
        int l = (int)strlen(lab);
        if (l > w) w = l;
    }
    for (int64_t i = 0; i < c->n; i++) {
        const CliRec *r = &c->rec[i];
        char lab[160];
        char note[256];
        if (CLI_ARRAY(r->kind)) {
            snprintf(lab, sizeof lab, "  <%s...>", r->name + 2);
            snprintf(note, sizeof note, "positional arguments");
        } else if (r->kind == 4) {
            snprintf(lab, sizeof lab, "  %s", r->name);
            snprintf(note, sizeof note, "default: %s", r->def ? r->def : "false");
        } else if (r->req) {
            snprintf(lab, sizeof lab, "  %s <%s>", r->name, cli_type_hint(r->kind));
            snprintf(note, sizeof note, "required");
        } else {
            snprintf(lab, sizeof lab, "  %s <%s>", r->name, cli_type_hint(r->kind));
            if (r->kind == 0) snprintf(note, sizeof note, "default: \"%s\"", r->def ? r->def : "");
            else snprintf(note, sizeof note, "default: %s", r->def ? r->def : "");
        }
        printf("%-*s  %s\n", w, lab, note);
    }
    printf("%-*s  %s\n", w, "  -h, --help", "show this help");
}

static void cli_list_impl(FILE *fp, int64_t n, const char *names, const char *descs) {
    const char *prog = cli_prog();
    fprintf(fp, "usage: %s <command> [options]\n\ncommands:\n", prog);
    int w = 0;
    for (int64_t i = 0; i < n; i++) {
        char *nm = cli_part(names, i);
        int l = (int)strlen(nm);
        if (l > w) w = l;
    }
    for (int64_t i = 0; i < n; i++) {
        char *nm = cli_part(names, i);
        char *ds = cli_part(descs, i);
        fprintf(fp, "  %-*s  %s\n", w, nm, ds);
    }
    fprintf(fp, "\nRun '%s <command> --help' for command options.\n", prog);
}

int64_t lum_cli_argc(void) {
    cli_init();
    return cli_argc;
}

const char *lum_cli_argv(int64_t i) {
    cli_init();
    if (i < 0 || i >= cli_argc || !cli_argv) return "";
    return cli_argv[i];
}

void lum_cli_list(int64_t n, const char *names, const char *descs) {
    cli_list_impl(stdout, n, names, descs);
    fflush(stdout);
}

void lum_cli_unknown(const char *arg, int64_t n, const char *names, const char *descs) {
    fprintf(stderr, "error: unknown command '%s'\n\n", arg ? arg : "");
    cli_list_impl(stderr, n, names, descs);
    fflush(stderr);
}

static int64_t cli_fail(LumCli *c, const char *msg) {
    const char *prog = cli_prog();
    fprintf(stderr, "error: %s\n", msg);
    if (c && c->with_name && c->cmdname && c->cmdname[0]) fprintf(stderr, "Try '%s %s --help' for more information.\n", prog, c->cmdname);
    else fprintf(stderr, "Try '%s --help' for more information.\n", prog);
    fflush(stderr);
    return 2;
}

static int cli_parse_int(const char *s, int64_t *out, int range32) {
    if (!s || !*s) return 0;
    errno = 0;
    char *end = NULL;
    long long v = strtoll(s, &end, 10);
    if (end == s || *end != 0 || errno == ERANGE) return 0;
    if (range32 && (v < -2147483648LL || v > 2147483647LL)) return 0;
    *out = (int64_t)v;
    return 1;
}

static int cli_parse_f64v(const char *s, double *out) {
    if (!s || !*s) return 0;
    char *end = NULL;
    double v = strtod(s, &end);
    if (end == s || *end != 0) return 0;
    *out = v;
    return 1;
}

static int cli_find_opt(const LumCli *c, const char *key) {
    for (int64_t i = 0; i < c->n; i++) {
        if (c->rec[i].name && strcmp(c->rec[i].name, key) == 0) return (int)i;
    }
    return -1;
}

static int cli_store_scalar(LumCli *c, int idx, const char *val, char *err, size_t errsz) {
    CliRec *r = &c->rec[idx];
    if (r->kind == 0) {
        c->strs[idx] = (char *)val;
        c->given[idx] = 1;
        return 1;
    }
    if (r->kind == 1 || r->kind == 2) {
        int64_t v = 0;
        if (!cli_parse_int(val, &v, r->kind == 1)) {
            snprintf(err, errsz, "invalid value '%s' for %s: expected %s", val, r->name, cli_type_hint(r->kind));
            return 0;
        }
        c->ints[idx] = v;
        c->given[idx] = 1;
        return 1;
    }
    if (r->kind == 3) {
        double v = 0;
        if (!cli_parse_f64v(val, &v)) {
            snprintf(err, errsz, "invalid value '%s' for %s: expected f64", val, r->name);
            return 0;
        }
        c->f64s[idx] = v;
        c->given[idx] = 1;
        return 1;
    }
    return 1;
}

int64_t lum_cli_parse(int64_t start, const char *cmdname, const char *desc, const char *spec) {
    cli_init();
    LumCli *c = (LumCli *)lum_alloc(sizeof(LumCli));
    memset(c, 0, sizeof(LumCli));
    c->slice_rec = -1;
    c->cmdname = lum_dup(cmdname ? cmdname : "");
    c->with_name = start > 0 ? 1 : 0;
    cli_parse_spec(c, spec ? spec : "");
    cli_cur = c;
    int64_t n = c->n;
    c->strs = (char **)lum_alloc((size_t)(n + 1) * sizeof(char *));
    c->ints = (int64_t *)lum_alloc((size_t)(n + 1) * sizeof(int64_t));
    c->f64s = (double *)lum_alloc((size_t)(n + 1) * sizeof(double));
    c->bools = (int *)lum_alloc((size_t)(n + 1) * sizeof(int));
    c->given = (int *)lum_alloc((size_t)(n + 1) * sizeof(int));
    c->slices = (void **)lum_alloc((size_t)(n + 1) * sizeof(void *));
    memset(c->strs, 0, (size_t)(n + 1) * sizeof(char *));
    memset(c->ints, 0, (size_t)(n + 1) * sizeof(int64_t));
    memset(c->f64s, 0, (size_t)(n + 1) * sizeof(double));
    memset(c->bools, 0, (size_t)(n + 1) * sizeof(int));
    memset(c->given, 0, (size_t)(n + 1) * sizeof(int));
    memset(c->slices, 0, (size_t)(n + 1) * sizeof(void *));
    for (int64_t i = 0; i < n; i++) {
        CliRec *r = &c->rec[i];
        if (CLI_ARRAY(r->kind)) {
            c->slice_rec = i;
        } else if (r->kind == 4) {
            c->bools[i] = (r->def && strcmp(r->def, "true") == 0) ? 1 : 0;
        } else if (!r->req && r->def) {
            c->strs[i] = r->def;
            if (r->kind == 1 || r->kind == 2) cli_parse_int(r->def, &c->ints[i], 0);
            else if (r->kind == 3) cli_parse_f64v(r->def, &c->f64s[i]);
        }
    }
    char **pos = NULL;
    int64_t npos = 0, cappos = 0;
    int endopts = 0;
    char buf[512];
    for (int64_t ai = start; ai < cli_argc; ai++) {
        const char *a = cli_argv[ai];
        if (!endopts && strcmp(a, "--") == 0) {
            endopts = 1;
            continue;
        }
        if (!endopts && (strcmp(a, "-h") == 0 || strcmp(a, "--help") == 0)) {
            cli_print_help(c, cmdname, desc);
            fflush(stdout);
            return 1;
        }
        if (!endopts && a[0] == '-' && a[1] == '-' && a[2]) {
            const char *eq = strchr(a + 2, '=');
            size_t nlen = eq ? (size_t)(eq - a) : strlen(a);
            char *key = cli_ndup(a, nlen);
            int idx = cli_find_opt(c, key);
            if (idx < 0) {
                snprintf(buf, sizeof buf, "unknown option '%s'", key);
                return cli_fail(c, buf);
            }
            CliRec *r = &c->rec[idx];
            if (CLI_ARRAY(r->kind)) {
                snprintf(buf, sizeof buf, "option '%s' is positional and takes no '--' form", key);
                return cli_fail(c, buf);
            }
            if (r->kind == 4) {
                if (eq) {
                    const char *v = eq + 1;
                    if (strcmp(v, "true") == 0 || strcmp(v, "1") == 0) c->bools[idx] = 1;
                    else if (strcmp(v, "false") == 0 || strcmp(v, "0") == 0) c->bools[idx] = 0;
                    else {
                        snprintf(buf, sizeof buf, "invalid value '%s' for %s: expected true or false", v, r->name);
                        return cli_fail(c, buf);
                    }
                } else {
                    c->bools[idx] = 1;
                }
                c->given[idx] = 1;
                continue;
            }
            const char *val = NULL;
            if (eq) {
                val = eq + 1;
            } else {
                if (ai + 1 >= cli_argc) {
                    snprintf(buf, sizeof buf, "option %s requires a value", r->name);
                    return cli_fail(c, buf);
                }
                val = cli_argv[++ai];
            }
            if (!cli_store_scalar(c, idx, val, buf, sizeof buf)) return cli_fail(c, buf);
            continue;
        }
        if (!endopts && a[0] == '-' && a[1] && ((a[1] >= 'a' && a[1] <= 'z') || (a[1] >= 'A' && a[1] <= 'Z'))) {
            snprintf(buf, sizeof buf, "unknown option '%s'", a);
            return cli_fail(c, buf);
        }
        if (c->slice_rec < 0) {
            snprintf(buf, sizeof buf, "unexpected argument '%s'", a);
            return cli_fail(c, buf);
        }
        if (npos == cappos) {
            int64_t ncap = cappos ? cappos * 2 : 8;
            char **np = (char **)lum_alloc((size_t)ncap * sizeof(char *));
            if (pos) memcpy(np, pos, (size_t)npos * sizeof(char *));
            pos = np;
            cappos = ncap;
        }
        pos[npos++] = (char *)a;
    }
    for (int64_t i = 0; i < n; i++) {
        CliRec *r = &c->rec[i];
        if (CLI_ARRAY(r->kind) || r->kind == 4) continue;
        if (r->req && !c->given[i]) {
            snprintf(buf, sizeof buf, "missing required option %s", r->name);
            return cli_fail(c, buf);
        }
    }
    if (c->slice_rec >= 0) {
        int64_t si = c->slice_rec;
        int kind = c->rec[si].kind;
        void *s = lum_slice_new(npos);
        for (int64_t k = 0; k < npos; k++) {
            if (kind == 5) {
                lum_slice_set_str(s, k, pos[k]);
            } else if (kind == 6) {
                int64_t v = 0;
                if (!cli_parse_int(pos[k], &v, 0)) {
                    snprintf(buf, sizeof buf, "invalid integer argument '%s'", pos[k]);
                    return cli_fail(c, buf);
                }
                lum_slice_set_int(s, k, v);
            } else if (kind == 7) {
                double v = 0;
                if (!cli_parse_f64v(pos[k], &v)) {
                    snprintf(buf, sizeof buf, "invalid number argument '%s'", pos[k]);
                    return cli_fail(c, buf);
                }
                lum_slice_set_f64(s, k, v);
            } else {
                int b = 0;
                if (strcmp(pos[k], "true") == 0 || strcmp(pos[k], "1") == 0) b = 1;
                else if (strcmp(pos[k], "false") == 0 || strcmp(pos[k], "0") == 0) b = 0;
                else {
                    snprintf(buf, sizeof buf, "invalid boolean argument '%s'", pos[k]);
                    return cli_fail(c, buf);
                }
                lum_slice_set_bool(s, k, b);
            }
        }
        c->slices[si] = s;
    }
    return 0;
}

const char *lum_cli_str(int64_t i) {
    if (!cli_cur || i < 0 || i >= cli_cur->n || !cli_cur->strs[i]) return "";
    return cli_cur->strs[i];
}

int64_t lum_cli_int(int64_t i) {
    if (!cli_cur || i < 0 || i >= cli_cur->n) return 0;
    return cli_cur->ints[i];
}

double lum_cli_f64(int64_t i) {
    if (!cli_cur || i < 0 || i >= cli_cur->n) return 0.0;
    return cli_cur->f64s[i];
}

int64_t lum_cli_bool(int64_t i) {
    if (!cli_cur || i < 0 || i >= cli_cur->n) return 0;
    return cli_cur->bools[i];
}

const void *lum_cli_slice(int64_t i) {
    if (!cli_cur || i < 0 || i >= cli_cur->n) return NULL;
    return cli_cur->slices[i];
}
