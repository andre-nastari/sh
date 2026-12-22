// agent9: this file is not in upstream; see PATCHES.md.

package interp

import "context"

// StmtHandlerFunc is called before a statement runs. An error stops the
// runner, and [Runner.Run] returns it.
type StmtHandlerFunc func(ctx context.Context) error

// StmtHandler sets f to be called before each statement, compound or simple,
// in subshells too. Unlike a [CallHandler], it sees the statements that call
// no command, such as assignments and ((...)), so a host can bound any loop.
func StmtHandler(f StmtHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.stmtHandler = f
		return nil
	}
}
