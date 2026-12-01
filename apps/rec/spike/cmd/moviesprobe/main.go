// Command moviesprobe answers M0 question g: launched as its own app bundle (so it is its own TCC responsible process), it creates ~/Movies/nsgo-rec-spike, writes, renames, lists and reads a file there, and logs each step's duration to the path in its first argument.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	logf, err := os.Create(os.Args[1])
	if err != nil {
		os.Exit(2)
	}
	defer logf.Close()
	step := func(name string, fn func() error) {
		t := time.Now()
		err := fn()
		fmt.Fprintf(logf, "%-8s %-10v err=%v\n", name, time.Since(t).Round(time.Microsecond), err)
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Movies", "nsgo-rec-spike")
	tmp, final := filepath.Join(dir, "probe.tmp"), filepath.Join(dir, "Recording probe.mp4")
	data := bytes.Repeat([]byte{0x5a}, 1<<20)
	fmt.Fprintf(logf, "pid=%d ppid=%d exe=%s\n", os.Getpid(), os.Getppid(), os.Args[0])
	step("mkdir", func() error { return os.MkdirAll(dir, 0o755) })
	step("write", func() error { return os.WriteFile(tmp, data, 0o644) })
	step("rename", func() error { return os.Rename(tmp, final) })
	step("list", func() error {
		e, err := os.ReadDir(dir)
		fmt.Fprintf(logf, "entries=%d\n", len(e))
		return err
	})
	step("read", func() error {
		b, err := os.ReadFile(final)
		if err == nil && !bytes.Equal(b, data) {
			err = fmt.Errorf("content mismatch")
		}
		return err
	})
}
