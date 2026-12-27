# LuminaLang v2.0.0

A small strongly-typed compiled language for native tools and scripts. LuminaLang
source (`.lum`) is translated to LLVM IR and compiled to a native executable with
`clang` — there is no interpreter and no Go runtime in the produced binary.
Programs link only against a tiny C runtime; a hello world is a few hundred KB on
Windows and needs nothing installed on the target machine.

## Features

- Strong static typing with the core types `i32`, `i64`, `f64`, `bool`, `string`,
  `map` (string to string hash map) and dynamically-sized slices (`[]i32`,
  `[]f64`, `[]bool`, `[]string`) with literals, indexing, `len` and `push`/`append`
- Block-scoped variables with shadowing
- Full control flow: `if` / `elif` / `else`, `while`, `for ... in` (strings,
  slices and maps), `halt`, `skip`
- Arithmetic (integer and floating-point), comparison, logical and bitwise operators
- Functions with parameters and return values, including recursion
- String interpolation: `$"hello {name}, n={count + 1}"`
- Command declarations (`cmd`): a function signature *is* the CLI — typed
  `--flags`, defaults, positional arguments, auto-generated `--help`,
  subcommands and exit codes are produced by the compiler
- C FFI: declare foreign functions with `extern fn` and pull in libraries with
  `link "user32"` — any C library, Win32 included, is callable from `.lum`
- `panic` and `assert` for script-style fail-fast errors
- Modules: the standard library plus user modules in sibling `.lum` files
- A standard library written in LuminaLang itself (`math`, `bits`, `cast`,
  `strings`, `strconv`, `collections`, `encoding`, `json`, `os`, `time`, `file`,
  `fs`, `random`, `process`, `io`, `win`) on top of a thin `sys` C layer
- Windows automation helpers in `win`: message boxes, clipboard, native
  open/save dialogs, registry, screen and cursor queries, URL launching
- A decentralised package manager (`pho`) with a manifest, lockfile and
  precompiled `.lumc` libraries
- Diagnostics with `line:column` positions
- `luminalang run file.lum [args...]` for compile-and-run scripting
- Compiles to a single native executable that depends only on the OS runtime

## Requirements

- [LLVM](https://releases.llvm.org/) / `clang` on your `PATH`
  (set `LUMINA_CC` to override the `clang` executable)

Building the compiler itself needs Go 1.21+.

## Building the compiler

```bash
go build -o luminalang.exe .
```

## Usage

```bash
luminalang <file.lum> [options]
luminalang run <file.lum> [program args...]
```

| Option | Description |
| ------ | ----------- |
| `run <file.lum> [args...]` | compile and execute immediately, forwarding args to the program |
| `-o <path>` | output executable path |
| `-S`, `--emit-llvm` | write LLVM IR instead of compiling |
| `-c <module.lum>` | compile a module to a `.lumc` library |
| `--build-lib` | compile every stdlib `.lum` module to `.lumc` |
| `-I <dir>` | add a module search directory (repeatable) |
| `-O <level>` | clang optimisation level `0`–`3` (default `2`) |
| `--version` | print the version |
| `-h`, `--help` | print help |

```bash
luminalang run examples/tools/notes.lum set --key lang --value LuminaLang
luminalang run examples/tools/notes.lum get --key lang
luminalang run examples/tools/notes.lum --help
```

```bash
luminalang examples/test_bool_literals.lum
./test_bool_literals.exe

luminalang examples/test_bool_literals.lum -o greeting.exe
./greeting.exe

luminalang -S examples/test_bool_literals.lum   # emit .ll IR
```

## Syntax overview

Every program is a set of functions. Execution starts at `main`, which
returns an `i32` exit code via `back`. A program may instead declare top-level
commands with `cmd`, in which case the compiler generates `main` and the
command-line parsing (see "Commands (`cmd`)").

```lum
fn main() i32 {
    out "Hello, World!"
    back 0
}
```

### Output

`out` prints a value followed by a newline.

```lum
fn main() i32 {
    out "Hello, World!"
    out 3 + 5
    out true
    back 0
}
```

### Variables and types

`let name: type = value`. The types are `i32`, `i64`, `f64`, `bool`, `string`,
`map`, plus slices `[]i32`, `[]f64`, `[]bool`, and `[]string`.
Declarations are block-scoped: a name may be redeclared in a nested block
(shadowing), but not twice in the same block.

`i32` is the everyday integer. `i64` is a wider integer, useful for timestamps,
file offsets and Win32 handles; `i32` values widen to `i64` automatically, and
`cast::to_i64` / `cast::to_i32` convert explicitly.

```lum
use cast::to_i32

fn main() i32 {
    let count: i32 = 10
    let big: i64 = 9000000000
    let ratio: f64 = 3.5
    let is_ready: bool = true
    let name: string = "Lumina"
    let cfg: map = map_new()
    count = count + 1
    big = big + count
    out to_i32(big)
    back 0
}
```

### String interpolation

A `$"..."` string embeds expressions in `{...}`. Any `i32`, `i64`, `f64`,
`bool` or `string` value can be interpolated. Literal braces are written `{{`
and `}}`.

```lum
fn main() i32 {
    let name: string = "Lumina"
    let n: i32 = 42
    out $"hello {name}, n={n}, next={n + 1}"
    out $"{{braces}} are literal"
    back 0
}
```

### Maps

`map` is a hash map from `string` to `string`, created with `map_new()`. Index
syntax reads and writes entries; a missing key reads as `""`.

- `m["k"]`, `m["k"] = "v"` — index read and write (same as `map_get`, `map_set`)
- `map_has(m, "k")`, `map_del(m, "k")`, `map_clear(m)`
- `map_keys(m)` returns a `[]string`, `len(m)` returns the entry count
- `for k in m` iterates the keys

```lum
fn main() i32 {
    let m: map = map_new()
    m["host"] = "localhost"
    m["port"] = "8080"
    out len(m)
    out m["host"]
    out map_has(m, "port")
    for k in m {
        out $"{k}={m[k]}"
    }
    back 0
}
```

### panic and assert

`panic("message")` prints `runtime error: message` to stderr and exits with
status 1. `assert(cond, "message")` panics when the condition is false.

```lum
fn main() i32 {
    let n: i32 = 3
    assert(n > 0, "n must be positive")
    if n > 10 {
        panic("n is too large")
    }
    back 0
}
```

### Operators

| Kind | Operators |
| ---- | --------- |
| Arithmetic (`i32`) | `+` `-` `*` `/` `%` |
| Arithmetic (`f64`) | `+` `-` `*` `/` (operands must both be `f64`) |
| Unary | `-x`, `~x` (bitwise not), `not x` |
| Comparison | `==` `!=` `<` `>` `<=` `>=` (yield `bool`) |
| Logical (`bool`) | `and`, `or` (short-circuit), `not` |
| Bitwise (`i32`) | `&` `|` `^` `~` `<<` `>>` (arithmetic shift) |
| String | `+` (concatenation) |

Parentheses group sub-expressions.

```lum
fn main() i32 {
    out 7 % 3
    out 6 & 3
    out 1 << 4
    out (1 < 2) and (3 > 2)
    out "a" + "b"
    back 0
}
```

### Conditionals

```lum
fn main() i32 {
    let score: i32 = 85
    if score >= 90 {
        out "Excellent"
    } elif score >= 60 {
        out "Pass"
    } else {
        out "Fail"
    }
    back 0
}
```

### Loops

```lum
fn main() i32 {
    let i: i32 = 0
    while i < 5 {
        out i
        i = i + 1
    }

    for ch in "hello" {
        out ch
    }
    back 0
}
```

`for ... in` iterates over a string (by Unicode code point, binding each
character), a slice (by element) or a map (by key).

```lum
fn main() i32 {
    let nums: []i32 = [4, 5, 6]
    let total: i32 = 0
    for n in nums {
        total = total + n
    }
    out total
    back 0
}
```

### Control keywords

Inside a loop `halt` breaks out and `skip` jumps to the next iteration.
Outside a loop `halt` exits the program.

```lum
fn main() i32 {
    let i: i32 = 0
    while i < 5 {
        i = i + 1
        if i == 3 {
            skip
        }
        out i
        if i == 5 {
            halt
        }
    }
    back 0
}
```

### Functions

Parameters are written as `name: type`; the return type follows the closing
parenthesis. Functions return a value with `back`.

```lum
fn add(a: i32, b: i32) i32 {
    back a + b
}

fn is_positive(n: i32) bool {
    back n > 0
}

fn main() i32 {
    out add(2, 3)
    out is_positive(5)
    back 0
}
```

### Slices

A slice is a dynamically-sized, ordered sequence of one element type, written
`[]i32`, `[]f64`, `[]bool` or `[]string`. Slices are heap-allocated and grow
automatically; a slice variable holds a reference, so reassign it after a `push`.

- `[a, b, c]` builds a slice literal. An empty literal `[]` needs an explicit
  type from its declaration or return type.
- `s[i]` reads an element (0-based) and `s[i] = v` writes one.
- `len(s)` returns the number of elements (also works on `string`).
- `push(s, v)` / `append(s, v)` return a new slice with `v` added; assign it
  back to the variable.
- Indexing outside `0 .. len(s)-1` is a runtime error that stops the program.

```lum
fn sum(a: []i32) i32 {
    let total: i32 = 0
    let i: i32 = 0
    while i < len(a) {
        total = total + a[i]
        i = i + 1
    }
    back total
}

fn main() i32 {
    let nums: []i32 = [1, 2, 3]
    nums[1] = 9
    nums = push(nums, 4)
    out len(nums)
    out sum(nums)
    back 0
}
```

### Imports

The standard library is organized into modules. Import individual functions
with `use module::function` (separate several with commas) and call them
directly. A function may be renamed locally with `as`, and `module::*` imports
everything the module exports.

```lum
use os::getenv
use io::readline, println
use strings::len as length

fn main() i32 {
    let path: string = getenv("PATH")
    out path
    out length("hello")
    back 0
}
```

#### User modules

A `use name::...` first looks for `name.lum` next to the file being compiled;
if none exists it falls back to the standard library. So a project can be split
across files:

```lum
// geometry.lum
fn area(w: i32, h: i32) i32 {
    back w * h
}
```

```lum
// main.lum
use geometry::area

fn main() i32 {
    out area(3, 4)
    back 0
}
```

Modules may import other modules (including each other's dependencies); a
module's `main` (if any) is ignored.

#### Compiled libraries (`.lumc`)

A module can be compiled ahead of time into a `.lumc` binary library. The
compiler reads only the embedded signature table and links the module's LLVM IR,
so downstream programs never re-parse the module's source.

```bash
luminalang -c geometry.lum -o geometry.lumc   # compile one module
luminalang --build-lib                        # compile every stdlib module
```

When resolving `use name::...`, the compiler looks for `name.lumc` before
`name.lum`, first next to the file being compiled, then in the standard library.
The shipped stdlib is already precompiled (`.lumc` alongside `.lum`), and the
`.lum` sources remain as the fallback and as the build input for `--build-lib`.

A `.lumc` file holds: the `LUMC` magic, a version, a JSON signature table
(module name, a hash of the source it was built from, its `use` dependencies,
and each exported function's parameter names/types and return type), and the
module's target-independent LLVM IR.

The stored source hash keeps libraries honest: if a `.lum` sits next to its
`.lumc` and no longer matches the hash, the compiler ignores the stale `.lumc`
and compiles from source instead (so editing a module always takes effect, even
without rebuilding). Run `-c`/`--build-lib` again to refresh the `.lumc`.

`-S` emits a single self-contained `.ll`: the compiled modules' IR is inlined
(with their string constants namespaced and duplicate declarations removed), so
the output links on its own against the stdlib C sources.

Each `-c`/`--build-lib` run also writes a sibling `name.lumi` declaration file
(a plain-text `module`/`fn` signature list, useful for editors and tooling).
When no `.lumc` or `.lum` is found, the compiler can load a module from its
`.lumi` alone: calls type-check against the declared signatures and expect an
external implementation at link time.

### Calling C and Win32 (`extern fn`)

Foreign functions are declared at the top level with `extern fn`; they have no
body and are resolved at link time using the C ABI. `link "name"` passes
`-lname` to clang. The ABI mapping is: `i32` → C `int` (32-bit), `i64` → C
`int64_t`/`long long`, `f64` → `double`, `bool` → C `int`, `string` → `const
char *` (UTF-8), `map` and slices → opaque pointers.

```lum
link "user32"

extern fn MessageBoxA(hwnd: i32, text: string, caption: string, flags: i32) i32
extern fn GetSystemMetrics(index: i32) i32
extern fn GetTickCount() i32

fn main() i32 {
    let t: i32 = GetTickCount()
    out $"up {t / 1000}s, screen {GetSystemMetrics(0)}x{GetSystemMetrics(1)}"
    let r: i32 = MessageBoxA(0, "hello from C", "LuminaLang", 0)
    out r
    back 0
}
```

C libraries linked by default on Windows: `user32`, `shell32`, `advapi32`,
`comdlg32`. On other platforms `-lm` is linked; use `link "m"`, `link
"pthread"` and so on for more. Functions from the C standard library (`strlen`,
`abs`, `llabs`, `memcmp`, ...) need no `link` line. The compiler itself is
written in Go and the standard library C sources are linked into every program,
so keep foreign names distinct from `lum_`-prefixed runtime symbols.

### Commands (`cmd`)

A top-level `cmd` declaration turns a function into a complete command-line
tool. The compiler parses `argv`, validates every value, prints help and calls
the body — no argument-parsing boilerplate.

```lum
cmd greet "Say hello" (who: string, times: i32 = 1, loud: bool = false, rest: []string) i32 {
    let i: i32 = 0
    while i < times {
        if loud {
            out $"HELLO {who}"
        } else {
            out $"hello {who}"
        }
        i = i + 1
    }
    back 0
}
```

The syntax is `cmd name "description" (params) i32 { body }`. The description
string is optional. Parameters map onto the command line as follows:

| Parameter | Command line | Notes |
| --------- | ------------ | ----- |
| `name: string` | `--name <value>` | required unless a default is given |
| `name: i32` / `i64` / `f64` | `--name <number>` | validated and converted; bad values exit `2` |
| `name: bool` | `--name` (or `--name=false`) | a switch, default `false` |
| `= default` | optional | default must be a literal (`1`, `-2.5`, `"x"`, `true`) |
| last param of slice type (`[]string`, `[]i32`, ...) | positional arguments | at most one, must be last, elements converted |

Both `--flag value` and `--flag=value` are accepted; `--` ends option parsing
(so `-7` after it is a positional value); `-h` / `--help` prints the generated
usage. `back` sets the process exit code, and parse errors print a message to
stderr and exit with code `2`.

A file with a single `cmd` behaves as one command. A file with several `cmd`
declarations is a subcommand tool: the first argument selects the command
(`notes add --key k --value v`), bare invocation and `--help` list all
commands, and `tool <cmd> --help` shows that command's options and
description. `cmd` cannot be combined with `fn main` and is only allowed in
the main file, not in imported modules. Typical output:

```
usage: notes.exe add [options]

Add a note

options:
  --key <string>    required
  --value <string>  default: ""
  -h, --help        show this help
```

### Comments

```lum
// This is a line comment.

/*
This is a
block comment.
*/
```

## Standard library

Most modules are pure LuminaLang (`stdlib/lib/<module>.lum`). Modules that need
the operating system or C (`os`, `time`, `file`, `win`, `math` f64 helpers,
`encoding`, the reading half of `io`) are thin LuminaLang wrappers over
low-level `sys` C primitives.

```lum
use strings::upper
use math::sqrt
```

| Module | Functions |
| ------ | --------- |
| `math` | `abs`, `max`, `min`, `pow`, `sqrt`, `gcd`, `lcm`, `mod`, `clamp`, `sign`, `absdiff`, and f64: `sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2`, `sqrt_f`, `pow_f`, `fabs`, `ln`, `log10`, `log2`, `exp`, `floor`, `ceil`, `round`, `trunc`, `fmod`, `hypot`, `pi`, `e`, `tau` |
| `bits` | `bit`, `setbit`, `clrbit`, `toggle`, `popcount`, `parity` |
| `cast` | `to_i64`, `to_i32` |
| `strings` | `len`, `len_bytes`, `char_at`, `upper`, `lower`, `trim`, `trim_left`, `trim_right`, `index`, `contains`, `startswith`, `endswith`, `repeat`, `substr`, `replace`, `reverse`, `count`, `split`, `split_lines`, `pad_left`, `pad_right` |
| `strconv` | `itoa`, `atoi`, `atof`, `ftoa`, `fstr`, `hex`, `bin`, `from_base`, `parse_hex`, `boolstr` |
| `collections` | `zeros`, `filled`, `sum`, `product`, `min`, `max`, `index_of`, `contains`, `count`, `reverse`, `sort`, `unique`, `range`, `sum_f`, `min_f`, `max_f`, `avg_f`, `index_of_s`, `contains_s`, `reverse_s`, `sort_s`, `join` |
| `encoding` | `md5`, `sha1`, `sha256`, `crc32`, `base64_encode`, `base64_decode` |
| `json` | `escape`, `unescape`, `quote`, `valid`, `kind`, `parse_int`, `parse_f64`, `parse_bool`, `num`, `numf`, `boolean`, `array_int`, `array_f64`, `array_bool`, `array_string` |
| `io` | `print`, `println`, `eprint`, `eprintln`, `write`, `newline`, `flush`, `readline`, `readint`, `readchar`, `readall` |
| `os` | `getenv`, `setenv`, `cwd`, `chdir`, `pid`, `ppid`, `args_count`, `arg`, `exit`, `sep`, `is_windows`, `hostname`, `temp_dir`, `username`, `arch`, `home_dir`, `is_admin`, `page_size`, `uname` |
| `time` | `now`, `now_ms`, `year`, `month`, `day`, `hour`, `minute`, `second`, `weekday`, `yearday`, `sleep_ms`, `unix_f`, `now_str`, `utc_offset` |
| `file` | `exists`, `read`, `write`, `append`, `remove`, `rename`, `size` |
| `fs` | `is_dir`, `is_file`, `mkdir`, `rmdir`, `list`, `join`, `abs` |
| `random` | `seed`, `int`, `float` |
| `process` | `system`, `exit`, `args_count`, `arg`, `getenv`, `args`, `exec`, `which` |
| `win` | `msgbox`, `beep`, `tick_ms`, `console_title`, `last_error`, `sleep_ms`, `clip_get`, `clip_set`, `open_file`, `save_file`, `reg_read`, `reg_write`, `screen_width`, `screen_height`, `cursor_x`, `cursor_y`, `open_url` |

Language-level builtins (no import needed): `len`, `push`, `append`,
`map_new`, `map_get`, `map_set`, `map_has`, `map_del`, `map_keys`,
`map_clear`, `panic`, `assert`.

The `win` helpers take a root for registry calls: `0` is `HKEY_CURRENT_USER`,
`1` `HKEY_LOCAL_MACHINE`, `2` `HKEY_CLASSES_ROOT`, `3` `HKEY_USERS`. Dialog
filters are a semicolon list such as `"*.txt;*.md"`. Non-Windows builds compile
the same code; the `win` calls return zero values there.

Note: the bitwise helpers `and` / `or` / `xor` / `not` / `shl` / `shr` are now
language operators (`&` `|` `^` `~` `<<` `>>`) rather than functions, and
`strconv.bool` is available as `strconv.boolstr` (the former name is a keyword).

## Packages (photon)

`photon` is the package manager. A package is just a git repository (usually on
GitHub), and `pho` can look packages up by name in a static registry that costs
nothing to host: `Lumina-hc/photon-index`, served from GitHub Pages, jsDelivr
and raw.githubusercontent.com. The command is `pho`.

```bash
pho init myapp                     # create lumina.toml and src/main.lum
pho search json                    # search the registry by name, tag or description
pho add github:user/geometry@v0.1.0  # add a dependency by spec and install it
pho add geometry                   # or add the registered version by name
pho install                        # resolve and install everything
pho build                          # compile src/main.lum with luminalang
pho list                           # show declared dependencies
pho remove geometry                # drop a dependency
pho update                         # refresh the cached registry index
pho upgrade [name...]              # move dependencies to the newest version in the index
pho publish                        # generate packages/<name>.json for the registry
```

Browse the live registry at <https://lumina-hc.github.io/photon-index/>.
Registered packages: `path` (normalize/join/split paths), `json` (query, inspect
and build JSON), `semver` (version compare and ranges), `template` ({key}
templates), `dotenv` (.env files), `url` (percent-encoding and query strings),
`uuid` (v4 UUIDs and short ids), plus the `sample_package` test package. Install
any of them by name, e.g. `pho add path`.

The registry is an ordinary GitHub repository of JSON files (`index.json` plus
`packages/<name>.json`), so there is no server, database or bill. `pho` tries
GitHub Pages, then jsDelivr, then raw.githubusercontent.com, and caches the last
good index in `~/.photon/index.json`, so searches and `pho add <name>` work
offline. Set `PHOTON_INDEX` to override the mirror list (comma separated, local
file paths allowed) and `PHOTON_HOME` to move the cache. To publish a package,
tag a release, run `pho publish` and open a pull request against `photon-index`
(`pho publish --pr` with `GITHUB_TOKEN` does it for you), or tag your repository
with the `luminalang-package` topic and let its daily workflow pick it up. The
client side of all this lives in `photon/registry.go`; the registry repository
itself is [Lumina-hc/photon-index](https://github.com/Lumina-hc/photon-index)
with a staging copy in [registry/](registry/README.md).

A dependency spec is one of `github:owner/repo[@ref]`, `owner/repo[@ref]`
(assumed GitHub), `https://host/owner/repo[@ref]`, `git@host:owner/repo[@ref]`,
or a local path. `@ref` is a tag, branch or commit; without it the repository's
default branch is used.

A package is one repository, laid out as:

```
geometry/                  # = one git repository
├── lumina.toml            # manifest
├── include/geometry.lumi  # declaration-only signatures
└── src/geometry.lum       # source
```

`lumina.toml`:

```toml
[package]
name = "geometry"
version = "0.1.0"
description = "2D geometry helpers"
license = "MIT"
authors = ["Ada"]

[lib]
modules = ["geometry"]

[dependencies]
util = "github:user/util@v1.0.0"
```

`pho install` fetches each dependency into a global cache (`~/.photon/cache`,
overridable with `PHOTON_HOME`), copies it into `packages/<name>/`, and writes
`photon.lock` pinning every dependency to an exact commit so builds are
reproducible. Transitive dependencies (a package's own `[dependencies]`) are
resolved recursively.

A dependency's identity is its name (the manifest key), and installed packages
live at `packages/<name>`, so names must be unique in a project. Two
repositories that share a name are not merged: adding a second source under an
already-used name is refused, and you give it an alias instead:

```bash
pho add github:alice/util
pho add github:bob/util --name util_b   # otherwise: "util already exists ... use --name"
```

If two different packages in the graph require the same name from different
sources, the install aborts with an explicit error rather than guessing.

`pho build` runs `luminalang` on `src/main.lum` with every installed package's
`src/`, `include/` and root directory on the module search path, so `use
geometry::area` finds the installed package. (The same search path can be set by
hand with `LUMINA_PATH` or `luminalang -I <dir>`.)

If you want to **publish** a package of your own, see the developer guide:
[PACKAGES.md](PACKAGES.md) and the registry repository scaffold in
[registry/](registry/README.md).

## Diagnostics

Errors are reported with a `line:column` prefix:

```
3:14: compile error: variable 'x' declared as i32 but initialised with string
5:4: syntax error, unexpected character '!'
```

## Testing

Golden tests live under `tests/`: each `tests/<name>.lum` (or
`tests/<name>/main.lum`) is compiled and run, and its output is compared with
the matching `.out` file. Programs under `tests/fail/` must fail to compile.

```bash
go test ./...
```

The test harness needs `clang` on `PATH`.

## Project structure

```
LuminaLang/
├── main.go              CLI entry point
├── go.mod
├── golden_test.go       Golden/regression test runner
├── token/               Token definitions
├── lexer/               Lexer (tokenizer)
├── ast/                 Abstract syntax tree nodes
├── parser/              Parser (source to AST)
├── compiler/            LLVM IR code generator
│   ├── compiler.go      Entry point, .lum/.lumc/.lumi module loader
│   ├── lumc.go          .lumc compiled-library format and builder
│   ├── decl.go          .lumi declaration file reader/writer
│   ├── types.go         Types, sys builtins, LLVM type mapping
│   ├── codegen.go       AST to LLVM IR generation
│   └── infer.go         Type inference
├── photon/              Package manager format and installer
│   ├── manifest.go      lumina.toml parsing/encoding
│   ├── spec.go          dependency spec parsing (github/URL/ssh/local)
│   ├── lock.go          photon.lock parsing/encoding
│   └── install.go       git fetch, cache, install into packages/
├── cmd/pho/             `pho` CLI (init/add/install/build/list/remove)
├── docs/                Documentation
│   └── index.html       GitHub Pages landing page
├── PACKAGES.md          Guide for third-party package authors (EN/中文)
├── stdlib/              Standard library
│   ├── lumina.toml      Package manifest for the standard library
│   ├── embed.go         Embeds lib/ for a self-contained binary
│   └── lib/
│       ├── *.lum        Modules written in LuminaLang
│       ├── *.lumc       Precompiled module libraries (--build-lib)
│       ├── *.lumi       Declaration-only signatures
│       ├── runtime.c    Entry point and core primitives
│       └── *.c          sys C layer (io, os, time, file, fs, random,
│                        process, win, math, encoding, json)
├── tests/               Golden tests and expected outputs
├── examples/            Example programs and regression tests
│   └── tools/           Real small tools (batch_rename, notes, pick_file, msgbox_ffi)
├── LICENSE              Apache License 2.0
└── README.md
```

## Building with a different clang

```bash
LUMINA_CC=/usr/bin/clang luminalang prog.lum
```

The standard library is embedded in the binary and extracted on demand, but an
on-disk `stdlib/lib` next to the compiler (or selected with `LUMINALANG_LIB`)
takes precedence — handy while developing the library itself.

## Examples

The `examples/` directory contains runnable programs and regression tests.
`examples/tools/` collects small real-world tools built with the v2 features:

- `batch_rename.lum` — rename every matching file in a folder to `prefix_001.ext`
- `notes.lum` — a `key=value` notes store built from four `cmd` subcommands
  (`set`, `get`, `del`, `list`) with typed flags and auto-generated help
- `pick_file.lum` — native open/save dialog, file IO and clipboard
- `msgbox_ffi.lum` — raw `extern fn` calls into Win32 `user32`

Compile and run any of them, for example:

```bash
luminalang run examples/tools/notes.lum set --key lang --value LuminaLang
luminalang run examples/tools/notes.lum get --key lang
luminalang run examples/tools/notes.lum --help
luminalang examples/test_bool_literals.lum
./test_bool_literals.exe
```

## License

LuminaLang is licensed under the [Apache License 2.0](LICENSE).
