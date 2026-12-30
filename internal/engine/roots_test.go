package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// RepoPath is called once per mutant with the same file, so a run must
// resolve a file's repo-relative path only once: repointing a symlink
// after the first resolution must not change the result within the run.
func TestRepoPathCachesSymlinkResolution(t *testing.T) {
	repo := t.TempDir()
	realDir := filepath.Join(repo, "real")
	otherDir := filepath.Join(repo, "other")
	for _, dir := range []string{realDir, otherDir} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(realDir, "file.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "file.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(repo, "link")
	if err := os.Symlink(realDir, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	// The repo root may itself be under a symlinked temp dir (macOS /tmp).
	resolvedRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	roots := sourceRoots{module: resolvedRepo, repo: resolvedRepo, pathCache: newRepoPathCache()}

	if got := roots.RepoPath(filepath.Join(link, "file.go")); got != "real/file.go" {
		t.Fatalf("RepoPath via symlink = %q, want real/file.go", got)
	}

	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(otherDir, link); err != nil {
		t.Fatal(err)
	}
	if got := roots.RepoPath(filepath.Join(link, "file.go")); got != "real/file.go" {
		t.Fatalf("RepoPath after symlink repoint = %q, want cached real/file.go", got)
	}

	// Copies of sourceRoots share the cache.
	shared := roots
	if got := shared.RepoPath(filepath.Join(link, "file.go")); got != "real/file.go" {
		t.Fatalf("copied sourceRoots RepoPath = %q, want cached real/file.go", got)
	}
}
