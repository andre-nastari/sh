package interp_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// refusing is a file which takes any write and refuses them all as it closes.
type refusing struct{}

func (refusing) Read([]byte) (int, error)    { return 0, io.EOF }
func (refusing) Write(p []byte) (int, error) { return len(p), nil }
func (refusing) Close() error                { return errors.New("refused") }

func runAgent9(t *testing.T, src string) (string, error) {
	t.Helper()
	file, err := syntax.NewParser().Parse(strings.NewReader(src), "")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	r, err := interp.New(interp.StdIO(nil, &out, &out), interp.OpenHandler(
		func(context.Context, string, int, os.FileMode) (io.ReadWriteCloser, error) { return refusing{}, nil }))
	if err != nil {
		t.Fatal(err)
	}
	err = r.Run(context.Background(), file)
	return out.String(), err
}

func TestARedirectionThatDoesNotCloseFailsItsStatement(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"echo x >f; echo $?", "refused\n1\n"},
		{"echo x >f && echo no; echo on", "refused\non\n"},
		{"{ echo x; } >f || echo handled", "refused\nhandled\n"},
		{"set -e; echo x >f; echo no", "refused\n"},
		{"set -e; echo x >f || echo handled", "refused\nhandled\n"},
	} {
		if got, _ := runAgent9(t, tc.src); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.src, got, tc.want)
		}
	}
}

func TestASeededShellsSubshellsRepeat(t *testing.T) {
	const src = "RANDOM=42; echo $RANDOM; (echo $RANDOM $SRANDOM); echo $(echo $RANDOM); echo $RANDOM | read x; echo $RANDOM"
	first, err := runAgent9(t, src)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if again, _ := runAgent9(t, src); again != first {
			t.Fatalf("got %q, then %q", first, again)
		}
	}
}

func TestAStmtHandlerStopsLoopsThatCallNoCommand(t *testing.T) {
	stop := errors.New("enough")
	for _, src := range []string{
		"while ((1)); do ((i++)); done",
		"for ((;;)); do x=1; done",
		"while [[ 1 ]]; do [[ 1 ]]; done",
		"(while ((1)); do ((i++)); done)",
		"x=$(while ((1)); do ((i++)); done)",
	} {
		file, err := syntax.NewParser().Parse(strings.NewReader(src), "")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		r, err := interp.New(interp.StmtHandler(func(context.Context) error {
			if n++; n > 100 {
				return stop
			}
			return nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Run(context.Background(), file); !errors.Is(err, stop) {
			t.Errorf("%s: %v", src, err)
		}
	}
}
