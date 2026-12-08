package engine

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"sync"
	"time"
)

// pipeGrace is the time to read the remaining output after a runner is killed.
const pipeGrace = time.Second

// startRunner starts cmd in its own process group and returns the function that
// waits for its output and its exit.
//
// When ctx ends, the group is killed. A descendant can leave the group and hold
// the output open, so the pipes close after pipeGrace. Cmd.Cancel and
// Cmd.WaitDelay are not sufficient: Cancel does not run after the runner exits,
// and WaitDelay also cuts off the output of a runner that exits normally.
func startRunner(ctx context.Context, cmd *exec.Cmd, stdout, stderr io.Writer) (func() error, error) {
	useOwnProcessGroup(cmd)
	outPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errPipe, err := cmd.StderrPipe()
	if err != nil {
		_ = outPipe.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	stopKill := context.AfterFunc(ctx, func() {
		killProcessGroup(cmd.Process)
		time.AfterFunc(pipeGrace, func() {
			_ = outPipe.Close()
			_ = errPipe.Close()
		})
	})
	var copies sync.WaitGroup
	var stdoutErr, stderrErr error
	copies.Go(func() { stdoutErr = drain(stdout, outPipe) })
	copies.Go(func() { stderrErr = drain(stderr, errPipe) })

	return func() error {
		defer stopKill()
		copies.Wait()
		if err := cmd.Wait(); err != nil {
			return err
		}
		return errors.Join(stdoutErr, stderrErr)
	}, nil
}

func drain(w io.Writer, pipe io.ReadCloser) error {
	// Close the read end even if the writer fails, so the runner cannot block on a full pipe.
	defer pipe.Close()
	_, err := io.Copy(w, pipe)
	return err
}
