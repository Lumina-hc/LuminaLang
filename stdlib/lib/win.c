#include "lumina.h"

#ifdef _WIN32
#include <windows.h>
#include <commdlg.h>
#include <shellapi.h>
#include <wchar.h>

static wchar_t *lum_u2w(const char *s) {
    if (!s) s = "";
    int n = MultiByteToWideChar(CP_UTF8, 0, s, -1, NULL, 0);
    if (n <= 0) {
        wchar_t *w = (wchar_t *)malloc(sizeof(wchar_t));
        w[0] = 0;
        return w;
    }
    wchar_t *w = (wchar_t *)malloc((size_t)n * sizeof(wchar_t));
    MultiByteToWideChar(CP_UTF8, 0, s, -1, w, n);
    return w;
}

static char *lum_w2u(const wchar_t *w) {
    if (!w) return lum_dup("");
    int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, NULL, 0, NULL, NULL);
    if (n <= 0) return lum_dup("");
    char *r = (char *)lum_alloc((size_t)n);
    WideCharToMultiByte(CP_UTF8, 0, w, -1, r, n, NULL, NULL);
    return r;
}

int64_t lum_win_msgbox(const char *text, const char *title) {
    wchar_t *wt = lum_u2w(text);
    wchar_t *wc = lum_u2w(title ? title : "LuminaLang");
    int64_t r = (int64_t)MessageBoxW(NULL, wt, wc, MB_OK | MB_ICONINFORMATION);
    free(wt);
    free(wc);
    return r;
}

int64_t lum_win_beep(int64_t freq, int64_t ms) {
    return Beep((DWORD)freq, (DWORD)ms) ? 1 : 0;
}

int64_t lum_win_tick_ms(void) { return (int64_t)GetTickCount64(); }

int64_t lum_win_console_title(const char *title) {
    wchar_t *w = lum_u2w(title ? title : "");
    int64_t r = SetConsoleTitleW(w) ? 1 : 0;
    free(w);
    return r;
}

int64_t lum_win_last_error(void) { return (int64_t)GetLastError(); }

int64_t lum_win_sleep_ms(int64_t ms) { Sleep((DWORD)(ms < 0 ? 0 : ms)); return 0; }

const char *lum_win_clip_get(void) {
    if (!OpenClipboard(NULL)) return lum_dup("");
    char *r = lum_dup("");
    HANDLE h = GetClipboardData(CF_UNICODETEXT);
    if (h) {
        const wchar_t *p = (const wchar_t *)GlobalLock(h);
        if (p) {
            r = lum_w2u(p);
            GlobalUnlock(h);
        }
    }
    CloseClipboard();
    return r;
}

int lum_win_clip_set(const char *s) {
    wchar_t *w = lum_u2w(s);
    if (!OpenClipboard(NULL)) {
        free(w);
        return 0;
    }
    EmptyClipboard();
    size_t n = (wcslen(w) + 1) * sizeof(wchar_t);
    HGLOBAL h = GlobalAlloc(GMEM_MOVEABLE, n);
    int ok = 0;
    if (h) {
        void *dst = GlobalLock(h);
        if (dst) {
            memcpy(dst, w, n);
            GlobalUnlock(h);
            ok = SetClipboardData(CF_UNICODETEXT, h) ? 1 : 0;
        }
        if (!ok) GlobalFree(h);
    }
    CloseClipboard();
    free(w);
    return ok;
}

static void lum_filter(const char *spec, wchar_t *out, size_t cap) {
    wchar_t *wp = (spec && *spec) ? lum_u2w(spec) : NULL;
    const wchar_t *pat = wp ? wp : L"*.*";
    size_t n = 0;
    const wchar_t *label = L"Files";
    size_t l = wcslen(label) + 1;
    memcpy(out + n, label, l * sizeof(wchar_t));
    n += l;
    l = wcslen(pat) + 1;
    if (n + l + 16 < cap) {
        memcpy(out + n, pat, l * sizeof(wchar_t));
        n += l;
    }
    label = L"All Files";
    l = wcslen(label) + 1;
    if (n + l + 4 < cap) {
        memcpy(out + n, label, l * sizeof(wchar_t));
        n += l;
    }
    pat = L"*.*";
    if (n + 5 < cap) {
        memcpy(out + n, pat, 4 * sizeof(wchar_t));
        n += 4;
    }
    out[n++] = 0;
    free(wp);
}

static const char *lum_dialog(const char *title, const char *filter, int save) {
    wchar_t fbuf[1024];
    lum_filter(filter, fbuf, 1024);
    wchar_t path[1024];
    path[0] = 0;
    wchar_t *wt = lum_u2w(title ? title : "");
    OPENFILENAMEW ofn;
    ZeroMemory(&ofn, sizeof(ofn));
    ofn.lStructSize = sizeof(ofn);
    ofn.hwndOwner = GetConsoleWindow();
    ofn.lpstrFilter = fbuf;
    ofn.lpstrFile = path;
    ofn.nMaxFile = 1024;
    ofn.lpstrTitle = wt[0] ? wt : NULL;
    ofn.Flags = OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR | (save ? OFN_OVERWRITEPROMPT : OFN_FILEMUSTEXIST);
    BOOL ok = save ? GetSaveFileNameW(&ofn) : GetOpenFileNameW(&ofn);
    free(wt);
    if (!ok) return lum_dup("");
    return lum_w2u(path);
}

const char *lum_win_open_file(const char *title, const char *filter) {
    return lum_dialog(title, filter, 0);
}

const char *lum_win_save_file(const char *title, const char *filter) {
    return lum_dialog(title, filter, 1);
}

static HKEY lum_reg_root(int64_t r) {
    switch (r) {
    case 0: return HKEY_CURRENT_USER;
    case 1: return HKEY_LOCAL_MACHINE;
    case 2: return HKEY_CLASSES_ROOT;
    case 3: return HKEY_USERS;
    }
    return HKEY_CURRENT_USER;
}

const char *lum_win_reg_read(int64_t root, const char *path, const char *name) {
    wchar_t *wp = lum_u2w(path ? path : "");
    wchar_t *wn = lum_u2w(name ? name : "");
    HKEY key;
    const char *res = lum_dup("");
    if (RegOpenKeyExW(lum_reg_root(root), wp, 0, KEY_READ, &key) == ERROR_SUCCESS) {
        DWORD type = 0;
        DWORD size = 0;
        if (RegQueryValueExW(key, wn, NULL, &type, NULL, &size) == ERROR_SUCCESS) {
            if ((type == REG_SZ || type == REG_EXPAND_SZ) && size > 0) {
                wchar_t *buf = (wchar_t *)malloc((size_t)size + 2);
                memset(buf, 0, (size_t)size + 2);
                if (RegQueryValueExW(key, wn, NULL, &type, (LPBYTE)buf, &size) == ERROR_SUCCESS) {
                    res = lum_w2u(buf);
                }
                free(buf);
            } else if (type == REG_DWORD && size == 4) {
                DWORD v = 0;
                if (RegQueryValueExW(key, wn, NULL, &type, (LPBYTE)&v, &size) == ERROR_SUCCESS) {
                    char b[32];
                    snprintf(b, sizeof(b), "%lu", (unsigned long)v);
                    res = lum_dup(b);
                }
            }
        }
        RegCloseKey(key);
    }
    free(wp);
    free(wn);
    return res;
}

int lum_win_reg_write(int64_t root, const char *path, const char *name, const char *value) {
    wchar_t *wp = lum_u2w(path ? path : "");
    wchar_t *wn = lum_u2w(name ? name : "");
    wchar_t *wv = lum_u2w(value ? value : "");
    HKEY key;
    int ok = 0;
    if (RegCreateKeyExW(lum_reg_root(root), wp, 0, NULL, 0, KEY_WRITE, NULL, &key, NULL) == ERROR_SUCCESS) {
        DWORD size = (DWORD)((wcslen(wv) + 1) * sizeof(wchar_t));
        if (RegSetValueExW(key, wn, 0, REG_SZ, (const BYTE *)wv, size) == ERROR_SUCCESS) ok = 1;
        RegCloseKey(key);
    }
    free(wp);
    free(wn);
    free(wv);
    return ok;
}

int64_t lum_win_screen_w(void) { return (int64_t)GetSystemMetrics(SM_CXSCREEN); }

int64_t lum_win_screen_h(void) { return (int64_t)GetSystemMetrics(SM_CYSCREEN); }

int64_t lum_win_cursor_x(void) {
    POINT p;
    GetCursorPos(&p);
    return (int64_t)p.x;
}

int64_t lum_win_cursor_y(void) {
    POINT p;
    GetCursorPos(&p);
    return (int64_t)p.y;
}

int lum_win_open_url(const char *url) {
    wchar_t *w = lum_u2w(url ? url : "");
    HINSTANCE r = ShellExecuteW(NULL, L"open", w, NULL, NULL, SW_SHOWNORMAL);
    free(w);
    return ((INT_PTR)r > 32) ? 1 : 0;
}

#else

int64_t lum_win_msgbox(const char *text, const char *title) { (void)text; (void)title; return 0; }
int64_t lum_win_beep(int64_t freq, int64_t ms) { (void)freq; (void)ms; return 0; }
int64_t lum_win_tick_ms(void) { return 0; }
int64_t lum_win_console_title(const char *title) { (void)title; return 0; }
int64_t lum_win_last_error(void) { return 0; }
int64_t lum_win_sleep_ms(int64_t ms) { (void)ms; return 0; }
const char *lum_win_clip_get(void) { return lum_dup(""); }
int lum_win_clip_set(const char *s) { (void)s; return 0; }
const char *lum_win_open_file(const char *title, const char *filter) { (void)title; (void)filter; return lum_dup(""); }
const char *lum_win_save_file(const char *title, const char *filter) { (void)title; (void)filter; return lum_dup(""); }
const char *lum_win_reg_read(int64_t root, const char *path, const char *name) { (void)root; (void)path; (void)name; return lum_dup(""); }
int lum_win_reg_write(int64_t root, const char *path, const char *name, const char *value) { (void)root; (void)path; (void)name; (void)value; return 0; }
int64_t lum_win_screen_w(void) { return 0; }
int64_t lum_win_screen_h(void) { return 0; }
int64_t lum_win_cursor_x(void) { return 0; }
int64_t lum_win_cursor_y(void) { return 0; }
int lum_win_open_url(const char *url) { (void)url; return 0; }

#endif