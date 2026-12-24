package main

import (
	"luminalang/compiler"
	"luminalang/lexer"
	"luminalang/parser"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildCli(t *testing.T, src string) string {
	t.Helper()
	toks, err := lexer.New(src).Tokenize()
	if err != nil {
		t.Fatalf("lex: %v", err)
	}
	prog, err := parser.New(toks).Parse()
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "cli")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := compiler.CompileFile(prog, exe, "2", dir); err != nil {
		t.Fatalf("compile: %v", err)
	}
	return exe
}

func runCli(t *testing.T, exe string, args ...string) (string, string, int) {
	t.Helper()
	c := exec.Command(exe, args...)
	var out, errb strings.Builder
	c.Stdout = &out
	c.Stderr = &errb
	err := c.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run: %v", err)
		}
		code = ee.ExitCode()
	}
	return strings.ReplaceAll(out.String(), "\r\n", "\n"), strings.ReplaceAll(errb.String(), "\r\n", "\n"), code
}

func expectCli(t *testing.T, exe string, wantCode int, wantOut, wantErr string, args ...string) {
	t.Helper()
	out, errb, code := runCli(t, exe, args...)
	if code != wantCode {
		t.Fatalf("args %v: exit code %d, want %d\nstdout: %s\nstderr: %s", args, code, wantCode, out, errb)
	}
	if wantOut != "" && out != wantOut {
		t.Fatalf("args %v: stdout\n--- got ---\n%s--- want ---\n%s", args, out, wantOut)
	}
	if wantErr != "" && !strings.Contains(errb, wantErr) {
		t.Fatalf("args %v: stderr %q does not contain %q", args, errb, wantErr)
	}
}

const singleCliSrc = `cmd sum "Add numbers" (label: string, base: i32 = 10, big: i64 = 9000000000, scale: f64 = 2.5, verbose: bool, nums: []i32) i32 {
    let t: i64 = big
    let i: i32 = 0
    while i < len(nums) {
        t = t + nums[i]
        i = i + 1
    }
    if verbose {
        out $"label={label} base={base} big={big} scale={scale} total={t}"
    }
    back 0
}
`

func TestCmdSingle(t *testing.T) {
	exe := buildCli(t, singleCliSrc)
	expectCli(t, exe, 0, "label=hi base=10 big=9000000000 scale=2.5 total=9000000006\n", "", "--label", "hi", "--verbose", "1", "2", "3")
	expectCli(t, exe, 0, "label=x base=-5 big=-9000000000 scale=0.5 total=-9000000003\n", "", "--label=x", "--base", "-5", "--big", "-9000000000", "--scale", "0.5", "--verbose=true", "--", "-7", "4")
	expectCli(t, exe, 0, "", "", "--help")
	out, _, code := runCli(t, exe, "--help")
	if code != 0 || !strings.Contains(out, "usage: cli") || !strings.Contains(out, " [options] <nums...>") || !strings.Contains(out, "Add numbers") || !strings.Contains(out, "--label <string>") || !strings.Contains(out, "required") || !strings.Contains(out, "default: 10") {
		t.Fatalf("unexpected help output:\n%s", out)
	}
	expectCli(t, exe, 2, "", "missing required option --label")
	expectCli(t, exe, 2, "", "invalid value '99999999999' for --base: expected i32", "--label", "a", "--base", "99999999999")
	expectCli(t, exe, 2, "", "invalid integer argument 'x'", "--label", "a", "1", "x")
	expectCli(t, exe, 2, "", "unknown option '--nope'", "--label", "a", "--nope")
	expectCli(t, exe, 2, "", "unknown option '-z'", "--label", "a", "-z")
	expectCli(t, exe, 2, "", "invalid value 'maybe' for --verbose: expected true or false", "--label", "a", "--verbose=maybe")
}

const multiCliSrc = `cmd add "Add item" (key: string, value: string = "v") i32 {
    out $"add {key} {value}"
    back 0
}

cmd ping "Ping server" (times: i32 = 1) i32 {
    let i: i32 = 0
    while i < times {
        out "pong"
        i = i + 1
    }
    back 7
}

fn internal() string {
    back "x"
}
`

func TestCmdMulti(t *testing.T) {
	exe := buildCli(t, multiCliSrc)
	out, _, code := runCli(t, exe)
	if code != 0 || !strings.Contains(out, "commands:") || !strings.Contains(out, "add   Add item") || !strings.Contains(out, "ping  Ping server") {
		t.Fatalf("unexpected command list (exit %d):\n%s", code, out)
	}
	out, _, code = runCli(t, exe, "--help")
	if code != 0 || !strings.Contains(out, "<command> [options]") {
		t.Fatalf("unexpected top-level help (exit %d):\n%s", code, out)
	}
	expectCli(t, exe, 0, "add k v\n", "", "add", "--key", "k")
	expectCli(t, exe, 0, "add k2 v2\n", "", "add", "--key=k2", "--value", "v2")
	expectCli(t, exe, 7, "pong\npong\n", "", "ping", "--times", "2")
	expectCli(t, exe, 7, "pong\n", "", "ping")
	expectCli(t, exe, 2, "", "missing required option --key", "add")
	out, _, code = runCli(t, exe, "add", "--help")
	if code != 0 || !strings.Contains(out, "usage: cli") || !strings.Contains(out, " add [options]") || !strings.Contains(out, "Add item") {
		t.Fatalf("unexpected subcommand help (exit %d):\n%s", code, out)
	}
	expectCli(t, exe, 2, "", "unknown command 'zap'", "zap")
	expectCli(t, exe, 2, "", "unexpected argument 'extra'", "add", "--key", "k", "extra")
}
