// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

//go:build !js

package interp

import (
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

// stdinFile is the runner's standard input: an [*os.File], which
// subprocesses can inherit and whose reads [os.File.SetReadDeadline] can
// cancel, or any other reader.
//
// agent9: upstream requires an [*os.File], copying any other reader into
// an [os.Pipe] from a goroutine that races with the caller and that a
// workflow cannot schedule. A subprocess given another reader has
// [os/exec] copy it instead.
type stdinFile interface {
	io.ReadCloser
	SetReadDeadline(t time.Time) error
}

// readerFile adapts a plain reader into a stdinFile, its reads never
// cancelled by a deadline.
type readerFile struct{ io.Reader }

func (r readerFile) Close() error {
	if c, ok := r.Reader.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

func (readerFile) SetReadDeadline(time.Time) error { return nil }

func asStdinFile(r io.Reader) stdinFile {
	if f, ok := r.(stdinFile); ok {
		return f
	}
	return readerFile{r}
}

// newPipe returns an OS pipe; both ends are [*os.File] so they can
// be inherited by subprocesses.
func newPipe() (stdinFile, *os.File, error) {
	pr, pw, err := os.Pipe()
	return pr, pw, err
}

// newStdinFile converts a reader into the runner's stdin. Readers
// other than [*os.File] require an [os.Pipe] and a copying goroutine,
// as an [os.File] is the only way to share a reader with subprocesses.
func newStdinFile(r io.Reader) (stdinFile, error) {
	switch r := r.(type) {
	case *os.File:
		return r, nil
	case nil:
		return nil, nil
	default:
		return readerFile{r}, nil // agent9: no copying goroutine
	}
}

// stdinTerminal returns the file descriptor of the shell's stdin
// if it is a terminal.
// Note that we only call [os.File.Fd] on character devices,
// as it stops [os.File.SetReadDeadline] from working,
// which [Runner.readLine] needs to cancel blocking reads.
func stdinTerminal(stdin stdinFile) (int, bool) {
	f, ok := stdin.(*os.File)
	if !ok || f == nil {
		return -1, false
	}
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return -1, false
	}
	fd := int(f.Fd())
	return fd, term.IsTerminal(fd)
}
