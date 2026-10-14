package shells

// This is the only file of the module that imports os/exec, and Probe below
// is the only place of the program that starts a process (R2, R20). A test in
// internal/policy fails if another file imports os/exec. The tests start one
// more: the stand-in for PowerShell in main_test.go starts a copy of itself,
// with os.StartProcess, to hold its output open.

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// probeWaitDelay is how long the probe waits for PowerShell's output to end
// once PowerShell has ended, or has been stopped at its deadline. The output
// ends with the process unless a process it started holds it open, so all of
// this time is spent only then; a busy machine may take part of it before the
// reader sees the end. It was one second, and a full run of the tests on
// 2026-10-14 under Windows went past that: the stand-in process had answered
// and ended, and the reader had not seen the end of its output a second later.
const probeWaitDelay = 5 * time.Second

// processProber is the Prober that really runs PowerShell.
type processProber struct {
	timeout   time.Duration // ProbeTimeout
	waitDelay time.Duration // probeWaitDelay
}

// NewProber returns the Prober that starts the PowerShell it is given, once,
// with ProbeArgs(). The process reads the profile path and the execution
// policy and loads no profile. sereno writes nothing through it; PowerShell
// may refresh its own start-up cache. It gets ProbeTimeout to answer and is
// stopped when it takes longer.
func NewProber() Prober { return processProber{timeout: ProbeTimeout, waitDelay: probeWaitDelay} }

// Probe implements Prober.
func (p processProber) Probe(program string) (ProbeResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	command := exec.CommandContext(ctx, program, ProbeArgs()...)
	// The policy asked for is the one a session of the user gets. A PowerShell
	// started with -ExecutionPolicy hands that policy down to its child processes
	// in a variable, and the Serena profile is started that way: with it, the
	// probe would report the policy of the session sereno was typed in.
	command.Env = withoutVariable(command.Environ(), policyPreferenceEnv)
	// Once the process has ended or was stopped, do not wait for ever on its
	// output either.
	command.WaitDelay = p.waitDelay
	output, err := command.Output()
	// The deadline is judged first, as it always was: when ProbeTimeout has
	// passed by the time the output is in, the answer is ErrProbeTimeout,
	// whatever was read.
	if ctx.Err() != nil {
		return ProbeResult{}, fmt.Errorf("run %s: %w", program, ErrProbeTimeout)
	}
	// ErrWaitDelay with exit status 0 says that PowerShell ended by itself and
	// that its output was not seen to end within waitDelay after that: a
	// process it left behind holds the output open, or the machine was too
	// busy to let the reader run. PowerShell has written all it will write,
	// so what was read is its answer, and it is parsed like any other. An
	// answer cut short before the end of the policy, its last line, is not
	// the two lines ParseProbe asks for (no policy name begins another), and
	// stays an error.
	if errors.Is(err, exec.ErrWaitDelay) && command.ProcessState.ExitCode() == 0 {
		err = nil
	}
	if err != nil {
		return ProbeResult{}, fmt.Errorf("run %s: %w", program, err)
	}
	return ParseProbe(decodeConsole(output))
}
