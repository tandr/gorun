package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPackage(t *testing.T) {
	root := t.TempDir()
	caller := filepath.Join(root, "caller")
	runner := filepath.Join(root, "gorun")
	if out, err := exec.Command("go", "build", "-o", runner, ".").CombinedOutput(); err != nil {
		t.Fatalf("build gorun: %v\n%s", err, out)
	}

	write := func(name, contents string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("caller/.keep", "")
	write("project/go.mod", "module example.com/project\n\ngo 1.22\n")
	write("project/cmd/app/main.go", `package main
import (
	"fmt"
	"io"
	"os"
)
func main() {
	cwd, _ := os.Getwd()
	input, _ := io.ReadAll(os.Stdin)
	fmt.Printf("%s|%s|%s|%s", renderMessage(), cwd, os.Args[1], input)
}
`)
	const helper = "project/cmd/app/helper.go"
	const message = "project/internal/message/message.go"
	helperSource := func(prefix string) string {
		return `//go:build runner

package main
import "example.com/project/internal/message"
func renderMessage() string { return "` + prefix + ` " + message.Text }
`
	}
	write(helper, helperSource("first"))
	write(message, "package message\nconst Text = \"one\"\n")
	write("project/library/library.go", "package library\n")

	run := func(path string) (string, error) {
		cmd := exec.Command(runner, path, "--literal argument")
		cmd.Dir = caller
		cmd.Env = append(cmd.Environ(), "GORUN_CACHE=cache", "GORUN_FLAGS=-tags=runner -buildvcs=false", "GOWORK=off", "GOFLAGS=")
		cmd.Stdin = strings.NewReader("stdin")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	check := func(want string) {
		t.Helper()
		out, err := run("../project/cmd/app")
		want += "|" + caller + "|--literal argument|stdin"
		if err != nil || out != want {
			t.Fatalf("gorun package = %q, %v; want %q", out, err, want)
		}
	}
	check("first one")
	cached := cachePath(filepath.Join(caller, "cache"), filepath.Join(root, "project/cmd/app"))
	first, err := os.Stat(cached)
	if err != nil {
		t.Fatal(err)
	}
	check("first one")
	if current, err := os.Stat(cached); err != nil || !os.SameFile(first, current) {
		t.Fatalf("warm build replaced cached binary: %v", err)
	}
	write(helper, helperSource("second"))
	check("second one")
	write(message, "package message\nconst Text = \"two\"\n")
	check("second two")
	if entries, err := os.ReadDir(filepath.Dir(cached)); err != nil || len(entries) != 1 {
		t.Fatalf("expected a single cached executable, got %v, %v", entries, err)
	}

	write(helper, "package main\nfunc renderMessage() string { return undefined }\n")
	if out, err := run("../project/cmd/app"); err == nil || !strings.Contains(out, "gorun: build failed:") {
		t.Fatalf("expected compiler failure, got %q, %v", out, err)
	}
	if out, err := run("../project/library"); err == nil || out == "" {
		t.Fatalf("expected non-main build failure, got %q, %v", out, err)
	}
}

func TestCachePath_Deterministic(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "hello.go")
	a := cachePath("/tmp/cache", src)
	b := cachePath("/tmp/cache", src)
	if a != b {
		t.Fatalf("cachePath not deterministic: %q != %q", a, b)
	}
}

func TestCachePath_ChangesOnDifferentPath(t *testing.T) {
	dir := t.TempDir()

	f1 := filepath.Join(dir, "a.go")
	f2 := filepath.Join(dir, "b.go")
	p1 := cachePath("/tmp/cache", f1)
	p2 := cachePath("/tmp/cache", f2)
	if p1 == p2 {
		t.Fatal("different source paths should produce different cache paths")
	}
}

func TestCacheDir_Default(t *testing.T) {
	t.Setenv("GORUN_CACHE", "")
	dir := cacheDir()
	home, _ := os.UserHomeDir()
	want := filepath.Join(home, ".cache", "gorun")
	if dir != want {
		t.Fatalf("cacheDir() = %q, want %q", dir, want)
	}
}

func TestCacheDir_EnvOverride(t *testing.T) {
	t.Setenv("GORUN_CACHE", "/custom/cache")
	dir := cacheDir()
	if dir != "/custom/cache" {
		t.Fatalf("cacheDir() = %q, want /custom/cache", dir)
	}
}

func TestHumanSize(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "    0B"},
		{512, "  512B"},
		{1024, "  1.0K"},
		{1536, "  1.5K"},
		{1 << 20, "  1.0M"},
		{3 << 20, "  3.0M"},
	}
	for _, tt := range tests {
		got := humanSize(tt.in)
		if got != tt.want {
			t.Errorf("humanSize(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
