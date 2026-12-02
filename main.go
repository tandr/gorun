package main

import (
	"crypto/sha1"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const version = "0.1.2"

func usage() {
	fmt.Fprintf(os.Stderr, `gorun %s — compile-on-change runner for Go programs

Usage:
  gorun <script.go> [args...]
  gorun <package-dir> [args...]
  gorun --clean              Remove all cached binaries
  gorun --list               List cached binaries
  gorun --version            Print version

Cache:
  Binaries are cached at $GORUN_CACHE (default: ~/.cache/gorun).
  Each source path has one cached executable. Go decides when to rebuild it.

Environment:
  GORUN_CACHE    Override cache directory
  GORUN_FLAGS    Extra flags passed to "go build" (e.g. "-ldflags=-s -w")

`, version)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		os.Exit(1)
	}

	switch args[0] {
	case "--help", "-h":
		usage()
		return
	case "--version", "-v":
		fmt.Println(version)
		return
	case "--clean":
		clean()
		return
	case "--list":
		list()
		return
	}

	src := args[0]
	rest := args[1:]

	abs, err := filepath.Abs(src)
	if err != nil {
		die("resolving path: %v", err)
	}

	info, err := os.Stat(abs)
	if err != nil {
		die("%v", err)
	}
	dir := ""
	target := abs
	if info.IsDir() {
		// Go locates the module through the build directory's parents.
		abs, err = filepath.EvalSymlinks(abs)
		if err != nil {
			die("%v", err)
		}
		dir, target = abs, "."
	} else if !strings.HasSuffix(src, ".go") {
		die("%s is not a .go file or package directory", src)
	}

	cache, err := filepath.Abs(cacheDir())
	if err != nil {
		die("resolving cache dir: %v", err)
	}
	if err := os.MkdirAll(cache, 0755); err != nil {
		die("creating cache dir: %v", err)
	}
	lock, err := os.Open(cache)
	if err != nil {
		die("opening cache dir: %v", err)
	}
	defer lock.Close()
	// Go may copy the output in place. Hold the lock through exec, which closes it.
	for {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		die("locking cache dir: %v", err)
	}

	bin := cachePath(cache, abs)
	buildArgs := []string{"build", "-buildmode=exe", "-o", bin}
	buildArgs = append(buildArgs, strings.Fields(os.Getenv("GORUN_FLAGS"))...)
	cmd := exec.Command("go", append(buildArgs, target)...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		die("build failed: %v", err)
	}
	run(bin, rest, lock)
}

func run(bin string, rest []string, lock *os.File) {
	// Exec replaces this process — no child process overhead
	execErr := syscall.Exec(bin, append([]string{bin}, rest...), os.Environ())
	// If exec fails (shouldn't happen), fall back to cmd
	if execErr != nil {
		cmd := exec.Command(bin, rest...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := cmd.Start()
		lock.Close()
		if err == nil {
			err = cmd.Wait()
		}
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				os.Exit(exit.ExitCode())
			}
			os.Exit(1)
		}
	}
}

func cachePath(cacheDir, abs string) string {
	h := sha1.Sum([]byte(abs))
	base := strings.TrimSuffix(filepath.Base(abs), ".go")
	return filepath.Join(cacheDir, fmt.Sprintf("%x-%s", h[:8], base))
}

func cacheDir() string {
	if d := os.Getenv("GORUN_CACHE"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "gorun")
}

func clean() {
	dir := cacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gorun: cache dir %s: %v\n", dir, err)
		return
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() {
			os.Remove(filepath.Join(dir, e.Name()))
			count++
		}
	}
	fmt.Printf("Removed %d cached binaries from %s\n", count, dir)
}

func list() {
	dir := cacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gorun: cache dir %s: %v\n", dir, err)
		return
	}
	if len(entries) == 0 {
		fmt.Printf("No cached binaries in %s\n", dir)
		return
	}
	total := int64(0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, _ := e.Info()
		size := int64(0)
		if info != nil {
			size = info.Size()
		}
		total += size
		fmt.Printf("  %s  %s\n", humanSize(size), e.Name())
	}
	fmt.Printf("\n  %s total in %s\n", humanSize(total), dir)
}

func humanSize(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%5.1fM", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%5.1fK", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%5dB", b)
	}
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gorun: "+format+"\n", args...)
	os.Exit(1)
}
