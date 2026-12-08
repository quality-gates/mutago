//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The descendant stops without help after this many seconds, so a failed test
// cannot leave a process behind.
const descendantSeconds = 10

// spawnDescendant starts a child that keeps the output of the runner open. The
// child writes the file "late" only if it runs to its end.
var spawnDescendant = fmt.Sprintf("sh -c 'sleep %d; : > late' &\necho $! > pid\n", descendantSeconds)

func writeRunnerFixture(t *testing.T, script string) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/runner\n\ngo 1.26.6\n")
	writeFixtureFile(t, filepath.Join(root, "add.go"), "package runner\n\nfunc Add(a, b int) int { return a + b }\n")
	writeFixtureFile(t, filepath.Join(root, "add_test.go"), "package runner\n")
	writeFixtureFile(t, filepath.Join(root, "mutago.yml"), "enable_mutators:\n  - arithmetic/base\n")
	writeFixtureFile(t, filepath.Join(root, "run.sh"), script)
	t.Cleanup(func() {
		if pid, ok := descendantPID(root); ok {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return root
}

func runCustomRunner(t *testing.T, script string, timeoutSeconds, expectedExitCode int, contains string) (string, string) {
	t.Helper()
	root := writeRunnerFixture(t, script)

	// "/bin/sh run.sh" starts at once. macOS can delay the first start of a new
	// executable file for longer than the timeout.
	out := testMain(t, root, []string{
		"--workers=1", fmt.Sprintf("--exec-timeout=%d", timeoutSeconds),
		"--config=mutago.yml", "--exec=/bin/sh run.sh", "add.go",
	}, expectedExitCode, contains)
	return root, out
}

func descendantPID(root string) (int, bool) {
	data, err := os.ReadFile(filepath.Join(root, "pid"))
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid, err == nil && pid > 1
}

func assertDescendantKilled(t *testing.T, root string) {
	t.Helper()
	pid, ok := descendantPID(root)
	require.True(t, ok, "the runner did not start its descendant before the timeout")
	assert.Eventually(t, func() bool {
		return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	}, 2*time.Second, 20*time.Millisecond, "descendant is still running")
	assert.NoFileExists(t, filepath.Join(root, "late"), "mutago waited for the descendant to finish")
}

func TestMainCustomExecTimeoutKillsDescendants(t *testing.T) {
	for name, end := range map[string]string{
		"runner still running": "wait\n",
		"runner exited 0":      "exit 0\n",
		"runner exited 1":      "exit 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			root, out := runCustomRunner(t, spawnDescendant+end, 3, returnError, "could not be tested")
			assert.Contains(t, out, "custom exec timed out or was cancelled: context deadline exceeded")
			assertDescendantKilled(t, root)
		})
	}
}

func TestEscapedDescendantHelper(t *testing.T) {
	if os.Getenv("MUTAGO_ESCAPED_DESCENDANT") != "1" {
		return
	}
	require.NoError(t, syscall.Setpgid(0, 0))
	writeFixtureFile(t, "pid.tmp", strconv.Itoa(os.Getpid()))
	require.NoError(t, os.Rename("pid.tmp", "pid"))
	time.Sleep(descendantSeconds * time.Second)
	writeFixtureFile(t, "late", "")
}

func TestMainCustomExecTimeoutStopsWaitingForEscapedDescendant(t *testing.T) {
	spawn := fmt.Sprintf("MUTAGO_ESCAPED_DESCENDANT=1 '%s' -test.run='^TestEscapedDescendantHelper$' &\n"+
		"while [ ! -f pid ]; do sleep 0.05; done\n", os.Args[0])
	for name, end := range map[string]string{
		"runner still running": "wait\n",
		"runner exited 0":      "exit 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			root, out := runCustomRunner(t, spawn+end, 3, returnError, "could not be tested")
			assert.Contains(t, out, "custom exec timed out or was cancelled: context deadline exceeded")
			_, started := descendantPID(root)
			require.True(t, started, "the descendant did not leave the process group before the timeout")
			assert.NoFileExists(t, filepath.Join(root, "late"), "mutago waited for the descendant to finish")
		})
	}
}

func TestMainCustomExecKeepsProtocolWhenRunnerExitsInTime(t *testing.T) {
	for name, tc := range map[string]struct {
		runnerExit, mutagoExit int
		outcome                string
	}{
		"killed":  {runnerExit: 0, mutagoExit: returnOk, outcome: "KILLED add.go:"},
		"escaped": {runnerExit: 1, mutagoExit: returnOk, outcome: "ESCAPED add.go:"},
		"skipped": {runnerExit: 2, mutagoExit: returnOk, outcome: "SKIP"},
		"errored": {runnerExit: 3, mutagoExit: returnError, outcome: "UNKNOWN"},
	} {
		t.Run(name, func(t *testing.T) {
			script := fmt.Sprintf("sh -c 'sleep 2; echo late-output' &\nexit %d\n", tc.runnerExit)
			_, out := runCustomRunner(t, script, 20, tc.mutagoExit, "mutation score")
			assert.Contains(t, out, tc.outcome)
			assert.Contains(t, out, "late-output", "output of the descendant was cut off")
			assert.NotContains(t, out, "timed out")
		})
	}
}

func TestMainCustomExecLeavesDetachedHelperRunning(t *testing.T) {
	script := fmt.Sprintf("sleep %d >/dev/null 2>&1 &\necho $! > pid\nexit 0\n", descendantSeconds)
	root, _ := runCustomRunner(t, script, 20, returnOk, "mutation score")
	pid, ok := descendantPID(root)
	require.True(t, ok)
	assert.NoError(t, syscall.Kill(pid, 0), "a helper that does not hold the output must survive a normal exit")
}

// The runner is not in the process group of mutago, so a terminal interrupt
// reaches only mutago.
func TestSignalInterruptKillsCustomExecDescendants(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			root := writeRunnerFixture(t, "#!/bin/sh\n"+spawnDescendant+"wait\n")
			require.NoError(t, os.Chmod(filepath.Join(root, "run.sh"), 0755))
			cmd := exec.Command(os.Args[0], "-test.run=^TestMainHelperProcess$")
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"MUTAGO_TEST_HELPER_PROCESS=1",
				"MUTAGO_TEST_ARGS=--workers=1 --exec-timeout=30 --config=mutago.yml --exec=./run.sh add.go",
			)
			require.NoError(t, cmd.Start())
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			require.Eventually(t, func() bool {
				_, ok := descendantPID(root)
				return ok
			}, 20*time.Second, 20*time.Millisecond, "the runner did not start")

			require.NoError(t, cmd.Process.Signal(sig))
			assert.Error(t, cmd.Wait())
			assertDescendantKilled(t, root)
		})
	}
}
