//go:build !unix

package engine

import (
	"os"
	"os/exec"
)

func useOwnProcessGroup(*exec.Cmd) {}

func killProcessGroup(leader *os.Process) {
	_ = leader.Kill()
}
