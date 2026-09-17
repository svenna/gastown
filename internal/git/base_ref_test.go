package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func baseRefGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commitFile(t *testing.T, dir, name, content, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
	baseRefGit(t, dir, "add", name)
	baseRefGit(t, dir, "commit", "-m", message)
}

// squashMergedClone builds an upstream repo whose default branch is "master"
// with a long-lived "feature/oci" branch, plus a clone on a polecat branch
// whose single commit was squash-merged into feature/oci upstream.
func squashMergedClone(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	upstream := filepath.Join(root, "upstream")
	if err := os.MkdirAll(upstream, 0o755); err != nil {
		t.Fatalf("mkdir upstream: %v", err)
	}
	baseRefGit(t, upstream, "init", "--initial-branch=master")
	commitFile(t, upstream, "README.md", "base\n", "chore: base")
	baseRefGit(t, upstream, "checkout", "-b", "feature/oci")
	commitFile(t, upstream, "oci.md", "oci\n", "feat: start oci")
	baseRefGit(t, upstream, "checkout", "master")

	clone := filepath.Join(root, "clone")
	baseRefGit(t, root, "clone", upstream, clone)
	baseRefGit(t, clone, "checkout", "-b", "polecat/obsidian", "origin/feature/oci")
	commitFile(t, clone, "work.md", "work\n", "feat: polecat work")

	baseRefGit(t, upstream, "checkout", "feature/oci")
	commitFile(t, upstream, "work.md", "work\n", "feat: polecat work (squashed)")
	commitFile(t, upstream, "later.md", "later\n", "feat: unrelated later work")
	baseRefGit(t, upstream, "checkout", "master")
	baseRefGit(t, clone, "fetch", "origin")

	return clone
}

func TestResolveRemoteBaseRef(t *testing.T) {
	clone := squashMergedClone(t)
	g := NewGit(clone)

	if got := g.ResolveRemoteBaseRef("origin", "feature/oci"); got != "origin/feature/oci" {
		t.Errorf("ResolveRemoteBaseRef(feature/oci) = %q, want origin/feature/oci", got)
	}
	// This repo has no origin/main, so the fallback chain must reach master.
	if got := g.ResolveRemoteBaseRef("origin", ""); got != "origin/master" {
		t.Errorf("ResolveRemoteBaseRef(\"\") = %q, want origin/master", got)
	}
	if got := g.ResolveRemoteBaseRef("origin", "no/such/branch"); got != "origin/master" {
		t.Errorf("ResolveRemoteBaseRef(missing) = %q, want origin/master", got)
	}
}

func TestCountUnmergedCommits_SquashMergedWorkCountsAsZero(t *testing.T) {
	clone := squashMergedClone(t)
	g := NewGit(clone)

	got, err := g.CountUnmergedCommits("origin/feature/oci", "HEAD")
	if err != nil {
		t.Fatalf("CountUnmergedCommits: %v", err)
	}
	if got != 0 {
		t.Errorf("CountUnmergedCommits = %d, want 0 — the commit was squash-merged into the base", got)
	}
}

func TestCountUnmergedCommits_UnmergedWorkIsCounted(t *testing.T) {
	clone := squashMergedClone(t)
	commitFile(t, clone, "unmerged.md", "unmerged\n", "feat: work nobody merged")
	g := NewGit(clone)

	got, err := g.CountUnmergedCommits("origin/feature/oci", "HEAD")
	if err != nil {
		t.Fatalf("CountUnmergedCommits: %v", err)
	}
	if got != 1 {
		t.Errorf("CountUnmergedCommits = %d, want 1", got)
	}
}

func TestCountUnmergedCommits_AncestorOfBase(t *testing.T) {
	clone := squashMergedClone(t)
	baseRefGit(t, clone, "checkout", "-B", "polecat/opal", "origin/feature/oci~1")
	g := NewGit(clone)

	got, err := g.CountUnmergedCommits("origin/feature/oci", "HEAD")
	if err != nil {
		t.Fatalf("CountUnmergedCommits: %v", err)
	}
	if got != 0 {
		t.Errorf("CountUnmergedCommits = %d, want 0 — HEAD is an ancestor of the base", got)
	}
}

func TestBranchPushedToRemoteBase_DeletedSourceBranchAfterMerge(t *testing.T) {
	clone := squashMergedClone(t)
	g := NewGit(clone)

	// The polecat branch never existed on the remote — the same state a forge
	// leaves behind when it deletes the source branch on squash-merge.
	pushed, unpushed, err := g.BranchPushedToRemoteBase("polecat/obsidian", "origin", "feature/oci")
	if err != nil {
		t.Fatalf("BranchPushedToRemoteBase: %v", err)
	}
	if !pushed || unpushed != 0 {
		t.Errorf("pushed=%v unpushed=%d, want true/0 — the work is in origin/feature/oci", pushed, unpushed)
	}

	// Against the rig default, where the work never landed, it is still unpushed.
	pushed, unpushed, err = g.BranchPushedToRemoteBase("polecat/obsidian", "origin", "master")
	if err != nil {
		t.Fatalf("BranchPushedToRemoteBase(master): %v", err)
	}
	if pushed || unpushed == 0 {
		t.Errorf("pushed=%v unpushed=%d, want false/>0 against master", pushed, unpushed)
	}
}
