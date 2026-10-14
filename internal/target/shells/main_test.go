package shells

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/joaooliveira10/serena-terminal/internal/testenv"
)

// standInEnv makes this test program play the part of a PowerShell when the
// probe tests start it as a child: with the value "hang" it never answers,
// with any other value it prints that value and ends. No real PowerShell is
// started by any test, and the child touches no file. The variable counts
// only together with the arguments of the probe, so that it cannot switch the
// tests off when it is left in somebody's environment.
const standInEnv = "SERENO_TEST_STAND_IN"

// standInPolicy in front of a profile path makes the stand-in answer with
// that path and with the execution policy it finds in its own environment.
const standInPolicy = "policy of the environment:"

// standInLeaves in front of an answer makes the stand-in print the answer and
// end with exit status 0 while a process it started holds its output open: a
// copy of this program in the part of standInHolder, to which the stand-in
// handed its output. The stand-in ends only once the copy has said that it
// runs, and fails when the copy ends first.
const standInLeaves = "leave the output open:"

// standInHolder is the part of that copy. It writes a blank line to the
// output it holds every 50 milliseconds (ParseProbe skips blank lines) until
// one cannot be written, because the reader at the other end has given up
// and closed it, and for a minute at most. So the output stays open for as
// long as the reader waits for its end, however busy the machine is.
const standInHolder = "hold the output"

// TestMain gives every test of this package the hermetic home of rule T1.
func TestMain(m *testing.M) {
	answer := os.Getenv(standInEnv)
	if answer == "" || !reflect.DeepEqual(os.Args[1:], ProbeArgs()) {
		testenv.Main(m)
		return
	}
	if answer == "hang" {
		time.Sleep(time.Minute)
	} else if answer == standInHolder {
		os.Stderr.WriteString("+")
		for start := time.Now(); time.Since(start) < time.Minute; time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stdout.WriteString("\r\n"); err != nil {
				break
			}
		}
	} else if profile, asked := strings.CutPrefix(answer, standInPolicy); asked {
		// As a PowerShell answers: the profile path, then the policy that
		// was handed down to it, or none.
		policy := os.Getenv(policyPreferenceEnv)
		if policy == "" {
			policy = "Undefined"
		}
		os.Stdout.WriteString(profile + "\r\n" + policy + "\r\n")
	} else if rest, leaves := strings.CutPrefix(answer, standInLeaves); leaves {
		os.Stdout.WriteString(rest)
		if err := leaveTheOutputOpen(); err != nil {
			os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
	} else {
		os.Stdout.WriteString(answer)
	}
	os.Exit(0)
}

// leaveTheOutputOpen starts the holder of standInLeaves with the output of
// this process as its own and returns once the holder runs.
func leaveTheOutputOpen() error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	ready, said, err := os.Pipe()
	if err != nil {
		return err
	}
	defer ready.Close()
	holder, err := os.StartProcess(program, append([]string{program}, ProbeArgs()...), &os.ProcAttr{
		Env:   append(withoutVariable(os.Environ(), standInEnv), standInEnv+"="+standInHolder),
		Files: []*os.File{os.Stdin, os.Stdout, said},
	})
	said.Close()
	if err != nil {
		return err
	}
	holder.Release()
	// The holder writes one byte once it runs; without it, the pipe ends
	// when the holder does.
	if _, err := ready.Read(make([]byte, 1)); err != nil {
		return fmt.Errorf("the holder of the output ended before it ran: %w", err)
	}
	return nil
}
