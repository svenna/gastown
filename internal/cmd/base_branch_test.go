package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/steveyegge/gastown/internal/beads"
	"github.com/steveyegge/gastown/internal/rig"
)

type stubIssueShower struct {
	issues map[string]*beads.Issue
}

func (s *stubIssueShower) Show(id string) (*beads.Issue, error) {
	issue, ok := s.issues[id]
	if !ok {
		return nil, fmt.Errorf("issue %s not found", id)
	}
	return issue, nil
}

type stubBranchChecker struct {
	localBranches  map[string]bool
	remoteBranches map[string]bool
}

func (s *stubBranchChecker) BranchExists(name string) (bool, error) {
	return s.localBranches[name], nil
}

func (s *stubBranchChecker) RemoteBranchExists(remote, name string) (bool, error) {
	return s.remoteBranches[remote+"/"+name], nil
}

func issueWithFormulaVars(id, vars string) *beads.Issue {
	return &beads.Issue{
		ID:          id,
		Description: "attached_formula: mol-polecat-work\nformula_vars: " + vars + "\n",
	}
}

func TestResolveBaseBranch(t *testing.T) {
	tests := []struct {
		name       string
		req        BaseBranchRequest
		wantBranch string
		wantSource BaseBranchSource
	}{
		{
			name:       "no overrides falls back to rig default",
			req:        BaseBranchRequest{DefaultBranch: "main"},
			wantBranch: "main",
			wantSource: BaseBranchFromDefault,
		},
		{
			name:       "empty default means main",
			req:        BaseBranchRequest{},
			wantBranch: "main",
			wantSource: BaseBranchFromDefault,
		},
		{
			name:       "rig default branch is not main",
			req:        BaseBranchRequest{DefaultBranch: "master", IssueID: "gt-task"},
			wantBranch: "master",
			wantSource: BaseBranchFromDefault,
		},
		{
			name: "explicit target wins over formula vars",
			req: BaseBranchRequest{
				ExplicitTarget: "feature/oci",
				DefaultBranch:  "master",
				IssueID:        "gt-task",
				SourceIssue:    issueWithFormulaVars("gt-task", "base_branch=feature/other"),
			},
			wantBranch: "feature/oci",
			wantSource: BaseBranchFromFlag,
		},
		{
			name: "explicit target equal to default does not count as an override",
			req: BaseBranchRequest{
				ExplicitTarget: "master",
				DefaultBranch:  "master",
				IssueID:        "gt-task",
				SourceIssue:    issueWithFormulaVars("gt-task", "base_branch=feature/oci"),
			},
			wantBranch: "feature/oci",
			wantSource: BaseBranchFromFormulaVars,
		},
		{
			name: "formula vars base_branch on a rig whose default is not main",
			req: BaseBranchRequest{
				DefaultBranch: "master",
				IssueID:       "gt-task",
				SourceIssue:   issueWithFormulaVars("gt-task", "base_branch=feature/oci"),
			},
			wantBranch: "feature/oci",
			wantSource: BaseBranchFromFormulaVars,
		},
		{
			name: "formula vars matching the default is not an override",
			req: BaseBranchRequest{
				DefaultBranch: "master",
				IssueID:       "gt-task",
				SourceIssue:   issueWithFormulaVars("gt-task", "base_branch=master"),
			},
			wantBranch: "master",
			wantSource: BaseBranchFromDefault,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveBaseBranch(tc.req)
			if got.Branch != tc.wantBranch {
				t.Errorf("Branch = %q, want %q", got.Branch, tc.wantBranch)
			}
			if got.Source != tc.wantSource {
				t.Errorf("Source = %q, want %q", got.Source, tc.wantSource)
			}
		})
	}
}

func TestResolveBaseBranch_EpicIntegrationBranch(t *testing.T) {
	shower := &stubIssueShower{issues: map[string]*beads.Issue{
		"gt-task": {ID: "gt-task", Type: "task", Parent: "gt-epic"},
		"gt-epic": {ID: "gt-epic", Type: "epic", Description: "integration_branch: feature/oci"},
	}}
	checker := &stubBranchChecker{remoteBranches: map[string]bool{"origin/feature/oci": true}}

	got := ResolveBaseBranch(BaseBranchRequest{
		DefaultBranch:     "master",
		IssueID:           "gt-task",
		SourceIssue:       &beads.Issue{ID: "gt-task"},
		Shower:            shower,
		Checker:           checker,
		DetectIntegration: true,
	})

	if got.Branch != "feature/oci" {
		t.Errorf("Branch = %q, want %q", got.Branch, "feature/oci")
	}
	if got.Source != BaseBranchFromIntegration {
		t.Errorf("Source = %q, want %q", got.Source, BaseBranchFromIntegration)
	}
}

func TestResolveBaseBranch_IntegrationDetectionDisabled(t *testing.T) {
	shower := &stubIssueShower{issues: map[string]*beads.Issue{
		"gt-task": {ID: "gt-task", Type: "task", Parent: "gt-epic"},
		"gt-epic": {ID: "gt-epic", Type: "epic", Description: "integration_branch: feature/oci"},
	}}
	checker := &stubBranchChecker{remoteBranches: map[string]bool{"origin/feature/oci": true}}

	got := ResolveBaseBranch(BaseBranchRequest{
		DefaultBranch:     "master",
		IssueID:           "gt-task",
		SourceIssue:       &beads.Issue{ID: "gt-task"},
		Shower:            shower,
		Checker:           checker,
		DetectIntegration: false,
	})

	if got.Branch != "master" {
		t.Errorf("Branch = %q, want %q", got.Branch, "master")
	}
}

func TestResolveBaseBranch_SourceIssueUnavailable(t *testing.T) {
	got := ResolveBaseBranch(BaseBranchRequest{DefaultBranch: "master", IssueID: "gt-task"})
	if !got.SourceIssueUnavailable {
		t.Error("SourceIssueUnavailable = false, want true when the issue could not be loaded")
	}

	got = ResolveBaseBranch(BaseBranchRequest{DefaultBranch: "master"})
	if got.SourceIssueUnavailable {
		t.Error("SourceIssueUnavailable = true, want false when there is no issue to load")
	}

	got = ResolveBaseBranch(BaseBranchRequest{
		ExplicitTarget: "feature/oci",
		DefaultBranch:  "master",
		IssueID:        "gt-task",
	})
	if got.SourceIssueUnavailable {
		t.Error("SourceIssueUnavailable = true, want false when the target came from the flag")
	}
}

// gitInRepo runs a git command in dir and fails the test if it errors.
func gitInRepo(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeAndCommit(t *testing.T, dir, name, content, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
	gitInRepo(t, dir, "add", name)
	gitInRepo(t, dir, "commit", "-m", message)
}

// newFeatureBranchEpicRepo builds an upstream/worktree pair that reproduces the
// feature-branch epic shape: the rig default is "master", the epic's work lands
// on "feature/oci", and the polecat's branch was squash-merged into it and then
// deleted upstream.
func newFeatureBranchEpicRepo(t *testing.T) (worktree string) {
	t.Helper()

	root := t.TempDir()
	upstream := filepath.Join(root, "upstream")
	if err := os.MkdirAll(upstream, 0o755); err != nil {
		t.Fatalf("mkdir upstream: %v", err)
	}
	gitInRepo(t, upstream, "init", "--initial-branch=master")
	writeAndCommit(t, upstream, "README.md", "base\n", "chore: base")
	gitInRepo(t, upstream, "checkout", "-b", "feature/oci")
	writeAndCommit(t, upstream, "oci.md", "oci\n", "feat: start oci")
	gitInRepo(t, upstream, "checkout", "master")

	worktree = filepath.Join(root, "polecat")
	gitInRepo(t, root, "clone", upstream, worktree)
	gitInRepo(t, worktree, "checkout", "-b", "polecat/obsidian", "origin/feature/oci")
	writeAndCommit(t, worktree, "work.md", "work\n", "feat: polecat work")

	// Upstream squash-merges the polecat's work into feature/oci, producing a
	// different SHA, and then deletes the source branch — which the polecat
	// never had upstream in the first place.
	gitInRepo(t, upstream, "checkout", "feature/oci")
	writeAndCommit(t, upstream, "work.md", "work\n", "feat: polecat work (squashed)")
	writeAndCommit(t, upstream, "later.md", "later\n", "feat: unrelated later work")
	gitInRepo(t, upstream, "checkout", "master")
	gitInRepo(t, worktree, "fetch", "origin")

	return worktree
}

func TestGetGitStateForBase_FeatureBranchEpicIsNotUnpushed(t *testing.T) {
	worktree := newFeatureBranchEpicRepo(t)

	state, err := getGitStateForBase(worktree, "feature/oci")
	if err != nil {
		t.Fatalf("getGitStateForBase: %v", err)
	}
	if state.UnpushedCommits != 0 {
		t.Errorf("UnpushedCommits = %d, want 0 — work is contained in origin/feature/oci", state.UnpushedCommits)
	}
	if !state.Clean {
		t.Error("Clean = false, want true")
	}
}

func TestGetGitStateForBase_TrulyUnpushedWorkStillReported(t *testing.T) {
	worktree := newFeatureBranchEpicRepo(t)
	writeAndCommit(t, worktree, "unmerged.md", "unmerged\n", "feat: work nobody merged")

	state, err := getGitStateForBase(worktree, "feature/oci")
	if err != nil {
		t.Fatalf("getGitStateForBase: %v", err)
	}
	if state.UnpushedCommits == 0 {
		t.Error("UnpushedCommits = 0, want > 0 — this commit exists nowhere upstream")
	}
	if state.Clean {
		t.Error("Clean = true, want false")
	}
}

func TestGetGitStateForBase_DefaultBranchComparisonIsTheBug(t *testing.T) {
	worktree := newFeatureBranchEpicRepo(t)

	// The rig default is "master" and the polecat's work never landed there.
	// This is the false NEEDS_RECOVERY the base branch resolution prevents.
	state, err := getGitStateForBase(worktree, "master")
	if err != nil {
		t.Fatalf("getGitStateForBase: %v", err)
	}
	if state.UnpushedCommits == 0 {
		t.Skip("work is contained in master — the fixture no longer reproduces the bug")
	}

	state, err = getGitStateForBase(worktree, "feature/oci")
	if err != nil {
		t.Fatalf("getGitStateForBase: %v", err)
	}
	if state.UnpushedCommits != 0 {
		t.Errorf("UnpushedCommits = %d against the real base branch, want 0", state.UnpushedCommits)
	}
}

func TestPolecatWorkContainedInBase(t *testing.T) {
	worktree := newFeatureBranchEpicRepo(t)

	if !polecatWorkContainedInBase(worktree, "feature/oci") {
		t.Error("polecatWorkContainedInBase(feature/oci) = false, want true — the work was squash-merged there")
	}
	if polecatWorkContainedInBase(worktree, "master") {
		t.Error("polecatWorkContainedInBase(master) = true, want false — the work never landed on master")
	}
	if polecatWorkContainedInBase("", "feature/oci") {
		t.Error("polecatWorkContainedInBase with no clone path = true, want false")
	}
}

func TestResolvePolecatBaseBranch_RigDefaultNotMain(t *testing.T) {
	rigPath := t.TempDir()
	cfg := `{"type":"rig","version":1,"name":"testrig","default_branch":"develop"}`
	if err := os.WriteFile(filepath.Join(rigPath, "config.json"), []byte(cfg), 0o600); err != nil {
		t.Fatalf("writing rig config: %v", err)
	}

	r := &rig.Rig{Name: "testrig", Path: rigPath}
	if got := resolvePolecatBaseBranch(r, nil, "", ""); got != "develop" {
		t.Errorf("resolvePolecatBaseBranch = %q, want develop", got)
	}
}

func TestResolvePolecatBaseBranch_UnconfiguredRigFallsBackToMain(t *testing.T) {
	r := &rig.Rig{Name: "testrig", Path: t.TempDir()}
	if got := resolvePolecatBaseBranch(r, nil, "", ""); got != "main" {
		t.Errorf("resolvePolecatBaseBranch = %q, want main", got)
	}
}
