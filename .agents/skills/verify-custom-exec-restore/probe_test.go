package engine

import (
	"context"
	"encoding/json"
	"errors"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/quality-gates/mutago/v2/internal/models"
)

func TestCustomExecRestoresSource(t *testing.T) {
	root := os.Getenv("MUTAGO_VERIFY_ROOT")
	if root == "" {
		t.Fatal("MUTAGO_VERIFY_ROOT is not set")
	}
	for _, script := range []string{"test-mutated-package.sh", "test-current-directory.sh"} {
		for _, scenario := range []string{"normal", "cancel", "timeout"} {
			t.Run(script+"/"+scenario, func(t *testing.T) {
				probeCustomExec(t, root, script, scenario)
			})
		}
	}
}

func probeCustomExec(t *testing.T, root, script, scenario string) {
	t.Helper()
	dir := t.TempDir()
	original := filepath.Join(dir, "source.go")
	mutant := filepath.Join(dir, "mutant.go")
	want := []byte("package sample\nvar n = 1\n")
	changed := []byte("package sample\nvar n = 2\n")
	for path, data := range map[string][]byte{original: want, mutant: changed} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	started := filepath.Join(dir, "started")
	release := filepath.Join(dir, "release")
	finished := filepath.Join(dir, "finished")
	overlayFile := filepath.Join(dir, "overlay.json")
	if err := syscall.Mkfifo(release, 0600); err != nil {
		t.Fatal(err)
	}
	fakeGo := "#!/bin/bash\n" +
		"found=\nwhile [ $# -gt 0 ]; do\n" +
		"  if [ \"$1\" = -overlay ]; then\n" +
		"    shift; cat \"$1\" > \"$MUTAGO_PROBE_OVERLAY\" || exit 3; found=yes; break\n" +
		"  fi\n  shift\ndone\n" +
		"[ \"$found\" = yes ] || exit 3\n" +
		"exec 3<>\"$MUTAGO_PROBE_RELEASE\" || exit 3\n" +
		": > \"$MUTAGO_PROBE_STARTED\"\n" +
		"read -r -t 15 <&3 || exit 3\n" +
		": > \"$MUTAGO_PROBE_FINISHED\"\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(fakeGo), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MUTAGO_PROBE_STARTED", started)
	t.Setenv("MUTAGO_PROBE_RELEASE", release)
	t.Setenv("MUTAGO_PROBE_FINISHED", finished)
	t.Setenv("MUTAGO_PROBE_OVERLAY", overlayFile)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := &models.Options{}
	opts.Exec.Timeout = 30
	if scenario == "timeout" {
		opts.Exec.Timeout = 1
	}
	stdout, stderr := synchronizedWriters(io.Discard, io.Discard)
	job := execJob{
		ctx: ctx, opts: opts, pkg: types.NewPackage("sample", "sample"),
		runner: runnerPolicy{command: []string{"bash", filepath.Join(root, "scripts", "exec", script)}},
		out:    jobOutput{stdout: stdout, stderr: stderr},
		source: mutationSource{originalFile: original, mutationFile: mutant},
	}
	done := make(chan int, 1)
	go func() { done <- runCustomExec(job, &models.Mutant{}) }()
	waitForProbeFile(t, started)
	assertProbeFile(t, original, want, "source changed while the test was running")
	var overlay struct {
		Replace map[string]string
	}
	data, err := os.ReadFile(overlayFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &overlay); err != nil {
		t.Fatalf("the test did not receive a valid overlay: %v", err)
	}
	physicalDir, err := filepath.EvalSymlinks(filepath.Dir(original))
	if err != nil {
		t.Fatal(err)
	}
	physicalSource := filepath.Join(physicalDir, filepath.Base(original))
	if overlay.Replace[physicalSource] != mutant {
		t.Fatalf("the test did not receive the mutant overlay: %v", overlay.Replace)
	}
	for path, replacement := range overlay.Replace {
		if replacement != mutant {
			t.Errorf("overlay replacement for %q is %q; want %q", path, replacement, mutant)
		}
	}

	switch scenario {
	case "cancel":
		cancel()
	case "normal":
		writer, err := os.OpenFile(release, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close()
		if _, err := writer.WriteString("finish\n"); err != nil {
			t.Fatal(err)
		}
	}
	var code int
	select {
	case code = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runCustomExec did not return")
	}
	if scenario != "normal" && code != 3 {
		t.Errorf("%s exec returned %d; want tool error 3", scenario, code)
	}
	if scenario == "normal" && code != 1 {
		t.Errorf("passing fake go test returned %d; want escaped 1", code)
	}
	if scenario == "normal" {
		waitForProbeFile(t, finished)
	} else {
		waitForChildExit(t, release)
		if _, err := os.Stat(finished); !os.IsNotExist(err) {
			t.Errorf("test completed after %s, stat error: %v", scenario, err)
		}
	}
	assertProbeFile(t, original, want, "source changed after "+scenario)
}

func waitForProbeFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", filepath.Base(path))
}

func waitForChildExit(t *testing.T, release string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		writer, err := os.OpenFile(release, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if errors.Is(err, syscall.ENXIO) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		writer.Close()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("test child still holds the release pipe after cancellation")
}

func assertProbeFile(t *testing.T, path string, want []byte, context string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		backup, backupErr := os.ReadFile(path + ".tmp")
		t.Errorf("%s: file=%q err=%v; backup=%q backupErr=%v", context, got, err, backup, backupErr)
	}
}
