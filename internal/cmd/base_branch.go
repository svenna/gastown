package cmd

import (
	"path/filepath"

	"github.com/steveyegge/gastown/internal/beads"
	"github.com/steveyegge/gastown/internal/config"
	"github.com/steveyegge/gastown/internal/git"
	"github.com/steveyegge/gastown/internal/rig"
)

// BaseBranchSource identifies which input produced a resolved base branch.
type BaseBranchSource string

const (
	// BaseBranchFromDefault means nothing overrode the rig's default branch.
	BaseBranchFromDefault BaseBranchSource = "default"
	// BaseBranchFromFlag means an explicit --target flag set it.
	BaseBranchFromFlag BaseBranchSource = "flag"
	// BaseBranchFromFormulaVars means the issue's formula_vars carried base_branch.
	BaseBranchFromFormulaVars BaseBranchSource = "formula_vars"
	// BaseBranchFromIntegration means it came from an epic's integration branch.
	BaseBranchFromIntegration BaseBranchSource = "integration"
)

// BaseBranchRequest carries the inputs for base branch resolution.
type BaseBranchRequest struct {
	// ExplicitTarget is the --target flag value, if any.
	ExplicitTarget string

	// DefaultBranch is the rig's configured default branch. Empty means "main".
	DefaultBranch string

	// IssueID is the work item whose base branch is being resolved.
	IssueID string

	// SourceIssue is the already-loaded issue for IssueID, or nil when the
	// lookup failed (Dolt down) or was never attempted.
	SourceIssue *beads.Issue

	// Shower and Checker drive epic integration-branch auto-detection. Both
	// must be non-nil, along with DetectIntegration, for that step to run.
	Shower  beads.IssueShower
	Checker beads.BranchChecker

	// DetectIntegration enables epic integration-branch auto-detection.
	DetectIntegration bool
}

// BaseBranchResult is the outcome of base branch resolution.
type BaseBranchResult struct {
	// Branch is the resolved base branch name (never empty).
	Branch string

	// Source records which input won.
	Source BaseBranchSource

	// SourceIssueUnavailable is true when IssueID was set but SourceIssue was
	// nil, so formula_vars could not be consulted. Callers that care about the
	// difference between "no override" and "could not look for one" warn on it.
	SourceIssueUnavailable bool
}

// ResolveBaseBranch determines the branch a polecat's work is based on.
// Priority: explicit --target > formula_vars base_branch > epic integration
// branch > rig default branch.
//
// `gt done` (choosing the MR target) and `gt polecat check-recovery` (choosing
// the ref that unpushed commits are measured against) must agree on this. When
// they disagree, every polecat on a feature-branch epic is reported as ahead of
// the rig default and flagged NEEDS_RECOVERY although its work is merged.
func ResolveBaseBranch(req BaseBranchRequest) BaseBranchResult {
	defaultBranch := req.DefaultBranch
	if defaultBranch == "" {
		defaultBranch = "main"
	}

	result := BaseBranchResult{Branch: defaultBranch, Source: BaseBranchFromDefault}

	// 1. Explicit --target flag (highest priority — the caller knows its base).
	if req.ExplicitTarget != "" && req.ExplicitTarget != defaultBranch {
		result.Branch = req.ExplicitTarget
		result.Source = BaseBranchFromFlag
		return result
	}

	// 2. base_branch in the formula vars stored on the bead at sling time.
	if req.SourceIssue != nil {
		if af := beads.ParseAttachmentFields(req.SourceIssue); af != nil {
			if bb := extractFormulaVar(af.FormulaVars, "base_branch"); bb != "" && bb != defaultBranch {
				result.Branch = bb
				result.Source = BaseBranchFromFormulaVars
				return result
			}
		}
	} else if req.IssueID != "" {
		result.SourceIssueUnavailable = true
	}

	// 3. Auto-detect the integration branch from the epic hierarchy.
	if req.DetectIntegration && req.Shower != nil && req.Checker != nil && req.IssueID != "" {
		if autoTarget, err := beads.DetectIntegrationBranch(req.Shower, req.Checker, req.IssueID); err == nil && autoTarget != "" {
			result.Branch = autoTarget
			result.Source = BaseBranchFromIntegration
		}
	}

	return result
}

// refineryIntegrationEnabled reports whether epic integration-branch
// auto-detection is enabled for a rig. Defaults to true when unconfigured.
func refineryIntegrationEnabled(rigPath string) bool {
	settingsPath := filepath.Join(rigPath, "settings", "config.json")
	if settings, err := config.LoadRigSettings(settingsPath); err == nil && settings.MergeQueue != nil {
		return settings.MergeQueue.IsRefineryIntegrationEnabled()
	}
	return true
}

// resolvePolecatBaseBranch resolves the base branch for a polecat's work from
// its rig config and the issue it was dispatched with. Polecats do not pass a
// --target flag to the checks that call this, so resolution starts at
// formula_vars. Returns the rig default when nothing overrides it.
func resolvePolecatBaseBranch(r *rig.Rig, bd *beads.Beads, clonePath, issueID string) string {
	req := BaseBranchRequest{
		DefaultBranch:     r.DefaultBranch(),
		IssueID:           issueID,
		DetectIntegration: refineryIntegrationEnabled(r.Path),
	}

	if bd != nil && issueID != "" {
		if issue, err := bd.Show(issueID); err == nil {
			req.SourceIssue = issue
		}
		req.Shower = bd
		req.Checker = git.NewGit(clonePath)
	}

	return ResolveBaseBranch(req).Branch
}

// findMergedMRForBranch returns the ID of a merged merge-request bead for the
// branch, or empty if there is none. A merged MR means the refinery landed the
// work, which outranks any git predicate run in the polecat's worktree.
func findMergedMRForBranch(bd *beads.Beads, branch string) string {
	if bd == nil || branch == "" {
		return ""
	}
	mr, err := bd.FindMRForBranchAny(branch)
	if err != nil || mr == nil {
		return ""
	}
	if !beads.IsMRMerged(mr) {
		return ""
	}
	return mr.ID
}

// polecatWorkContainedInBase reports whether a worktree's HEAD is already
// contained in its base branch.
func polecatWorkContainedInBase(clonePath, baseBranch string) bool {
	if clonePath == "" {
		return false
	}
	g := git.NewGit(clonePath)
	unmerged, err := g.CountUnmergedCommits(g.ResolveRemoteBaseRef("origin", baseBranch), "HEAD")
	return err == nil && unmerged == 0
}
