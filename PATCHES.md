# Patches on mvdan.cc/sh/v3 v3.15.0

mvdan.cc/sh/v3 v3.15.0 with the changes agent9 (usejota) needs, used through a
`replace` in its go.mod. The module path stays mvdan.cc/sh/v3. Every change
from upstream is listed here and marked `agent9:` in the code.

## interp

- **Spawner** (`interp/spawner.go`, new). `WithSpawner` hands the runner's
  concurrent work to a `Spawner`: pipeline elements, background jobs and
  process substitutions (`Runner.bgJobs` is a `WaitGroup` interface, a job's
  `done` an `Event`), here-document writers, and the pipes between them.
  Without one the runner behaves as upstream. agent9's `temporalsh` runs it
  on `workflow.Go`, `workflow.WaitGroup` and `workflow.Channel`, so a shell
  inside a Temporal workflow never blocks outside its scheduler.
- **Stdin is an interface** (`interp/stdin_os.go`). Upstream requires an
  `*os.File` and copies any other reader into an `os.Pipe` from a goroutine,
  which races with the caller (`go test -race`) and which no workflow can
  schedule. A non-file reader is now used as is. The cost: a host
  subprocess given a non-file stdin gets it through `os/exec`'s own copy,
  which reads ahead, so the shell cannot read the rest after it
  (`TestRunnerNonFileStdin` is skipped). agent9 runs no host processes.
- **$SRANDOM** (`interp/vars.go`) draws from `$RANDOM`'s generator once it is
  seeded, instead of crypto/rand, so a seeded shell repeats. A seeded shell's
  subshells (`interp/api.go`) get a generator seeded from it, so they repeat too.
- **Close errors** (`interp/runner.go`). A redirection's file that fails to
  close prints the error and fails its statement. Upstream drops it: agent9's
  files are written as they close, so a refused write looked like a success.
- **StmtHandler** (`interp/stmthandler.go`, new) is called before each
  statement. A `CallHandler` never sees assignments or `((...))`, so a loop of
  them could not be bounded without a clock, which a workflow cannot use.
- **Clock** and **BuiltinOutput** (`interp/hostoptions.go`, new). `time` reads
  the host's clock, so a replayed workflow prints the same duration. Every
  write the shell makes itself goes through a host's wrapper, so a budget on
  output covers builtins, whose output no `ExecHandler` sees.
- **A failed process substitution** (`interp/runner.go`) abandons its command,
  as other failed expansions do. Upstream runs the command without the
  argument: agent9 refuses `<(cmd)`, and a program must not run half-called.

Not covered by the Spawner: the default exec and process substitution
handlers (host processes and FIFOs), `read`'s cancellation, which uses
`context.AfterFunc`, `BackgroundContext`'s jobs, and the mutex around
command substitution output, which a writer that yields while holding it
could block.
