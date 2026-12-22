// agent9: this file is not in upstream; see PATCHES.md.

package interp

import (
	"io"
	"time"
)

// Clock sets the clock the time keyword reads; nil restores [time.Now].
func Clock(now func() time.Time) RunnerOption {
	return func(r *Runner) error {
		r.now = now
		return nil
	}
}

func (r *Runner) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// BuiltinOutput sets wrap to be given the writer of each write the shell
// makes itself, such as a builtin's output or an error message, wherever it
// goes: a file, a pipe or a command substitution. The write goes to what it
// returns, so a host can count it. An [ExecHandlerFunc]'s programs write to
// their [HandlerContext] instead. A nil wrap restores the default.
func BuiltinOutput(wrap func(io.Writer) io.Writer) RunnerOption {
	return func(r *Runner) error {
		r.builtinOutput = wrap
		return nil
	}
}

func (r *Runner) output(w io.Writer) io.Writer {
	if r.builtinOutput != nil && w != nil {
		return r.builtinOutput(w)
	}
	return w
}
