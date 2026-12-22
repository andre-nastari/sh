package interp_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

func TestTimeReadsTheClock(t *testing.T) {
	file, err := syntax.NewParser().Parse(strings.NewReader("time :; (time :)"), "")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	now := time.Unix(0, 0)
	r, err := interp.New(interp.StdIO(nil, &out, &out), interp.Clock(func() time.Time {
		now = now.Add(time.Minute)
		return now
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Run(context.Background(), file); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out.String(), "real\t1m0.000s"); n != 2 {
		t.Errorf("got %q", out.String())
	}
}

// counting counts the bytes written through it.
type counting struct {
	io.Writer
	n *atomic.Int64
}

func (c counting) Write(p []byte) (int, error) { c.n.Add(int64(len(p))); return c.Writer.Write(p) }

func TestBuiltinOutputSeesEveryWriteOfTheShell(t *testing.T) {
	for src, want := range map[string]int64{
		"echo 1234":               5,
		"printf 1234 >f":          4,
		"printf 1234 | read x":    4,
		"x=$(printf 1234)":        4,
		"(printf 1234) >&2":       4,
		"{ printf 1234 & wait; }": 4,
		"x=1; set -x; : 1234":     9, // "+ : 1234\n"
	} {
		file, err := syntax.NewParser().Parse(strings.NewReader(src), "")
		if err != nil {
			t.Fatal(err)
		}
		var n atomic.Int64
		r, err := interp.New(
			interp.OpenHandler(func(context.Context, string, int, os.FileMode) (io.ReadWriteCloser, error) { return refusing{}, nil }),
			interp.StdIO(nil, io.Discard, io.Discard),
			interp.BuiltinOutput(func(w io.Writer) io.Writer { return counting{w, &n} }))
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Run(context.Background(), file) // refusing fails its redirection
		if src == "printf 1234 >f" {
			want += int64(len("refused\n"))
		}
		if n.Load() != want {
			t.Errorf("%s: counted %d bytes, want %d", src, n.Load(), want)
		}
	}
}

func TestAFailedProcessSubstitutionAbandonsItsCommand(t *testing.T) {
	for _, src := range []string{"echo ran <(echo x)", "x=<(echo x); echo ran", "echo ran > >(cat)", "(echo ran <(echo x))"} {
		file, err := syntax.NewParser().Parse(strings.NewReader(src), "")
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		r, err := interp.New(interp.StdIO(nil, &out, &out), interp.ProcSubstHandler(
			func(context.Context, syntax.ProcOperator) (*interp.ProcSubstFile, error) {
				return nil, errors.New("no")
			}))
		if err != nil {
			t.Fatal(err)
		}
		err = r.Run(context.Background(), file)
		if code, _ := interp.IsExitStatus(err); code != 1 || !strings.HasPrefix(out.String(), "no\n") || strings.Contains(out.String(), "ran") {
			t.Errorf("%s: %v, %q", src, err, out.String())
		}
	}
}
