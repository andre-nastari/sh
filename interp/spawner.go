// agent9: this file is not in upstream; see PATCHES.md.

package interp

import (
	"context"
	"io"
	"sync"
)

// Spawner runs the concurrent work of a [Runner]: the elements of a
// pipeline, background jobs, and the writers of here-documents. The default
// uses goroutines, [sync.WaitGroup], OS pipes and channels. A host whose
// scheduler must see every wait, such as a Temporal workflow, supplies its
// own so that nothing blocks outside it.
type Spawner interface {
	// Go runs fn concurrently.
	Go(fn func())
	// WaitGroup returns a new group of concurrent functions.
	WaitGroup() WaitGroup
	// Pipe returns a new pipe. Writes block while the reader is behind, and
	// fail once it is closed.
	Pipe() (io.ReadCloser, io.WriteCloser)
	// Event returns a new event, unset.
	Event() Event
}

// WaitGroup runs functions concurrently and waits for them, as
// [sync.WaitGroup].
type WaitGroup interface {
	Go(fn func())
	Wait()
}

// Event is set once, as a closed channel.
type Event interface {
	Set()
	IsSet() bool
	// Wait waits for the event and reports true, or for ctx to be done
	// and reports false.
	Wait(ctx context.Context) bool
}

// WithSpawner makes the runner do its concurrent work with s; nil restores
// the default.
func WithSpawner(s Spawner) RunnerOption {
	return func(r *Runner) error {
		if r.spawner != s {
			// Jobs started from now on are the new spawner's to wait for.
			r.spawner, r.bgJobs = s, nil
			r.bgJobs = r.newWaitGroup()
		}
		return nil
	}
}

func (r *Runner) spawn(fn func()) {
	if r.spawner != nil {
		r.spawner.Go(fn)
		return
	}
	go fn()
}

func (r *Runner) newWaitGroup() WaitGroup {
	if r.spawner != nil {
		return r.spawner.WaitGroup()
	}
	return new(sync.WaitGroup)
}

func (r *Runner) newEvent() Event {
	if r.spawner != nil {
		return r.spawner.Event()
	}
	return chanEvent(make(chan struct{}))
}

func (r *Runner) newPipe() (stdinFile, io.WriteCloser, error) {
	if r.spawner != nil {
		pr, pw := r.spawner.Pipe()
		return asStdinFile(pr), pw, nil
	}
	pr, pw, err := newPipe()
	return pr, pw, err
}

type chanEvent chan struct{}

func (e chanEvent) Set() { close(e) }

func (e chanEvent) IsSet() bool {
	select {
	case <-e:
		return true
	default:
		return false
	}
}

func (e chanEvent) Wait(ctx context.Context) bool {
	select {
	case <-e:
		return true
	case <-ctx.Done():
		return false
	}
}
