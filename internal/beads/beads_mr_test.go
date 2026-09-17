package beads

import "testing"

func TestMatchesMRSourceIssue(t *testing.T) {
	tests := []struct {
		name        string
		description string
		issueID     string
		want        bool
	}{
		{
			name:        "exact match",
			description: "branch: polecat/furiosa/gt-abc@mm4heq3e\ntarget: main\nsource_issue: gt-abc\nrig: gastown\n",
			issueID:     "gt-abc",
			want:        true,
		},
		{
			name:        "no match different issue",
			description: "branch: polecat/furiosa/gt-xyz@mm4heq3e\ntarget: main\nsource_issue: gt-xyz\nrig: gastown\n",
			issueID:     "gt-abc",
			want:        false,
		},
		{
			name:        "partial ID must not match — prefix",
			description: "branch: polecat/nux/gt-abcdef@mm4heq3e\ntarget: main\nsource_issue: gt-abcdef\nrig: gastown\n",
			issueID:     "gt-abc",
			want:        false,
		},
		{
			name:        "partial ID must not match — suffix",
			description: "branch: polecat/nux/gt-abc@mm4heq3e\ntarget: main\nsource_issue: gt-abc\nrig: gastown\n",
			issueID:     "gt-abcdef",
			want:        false,
		},
		{
			name:        "match with worker field after source_issue",
			description: "branch: polecat/furiosa/la-cagb2@mm4heq3e\ntarget: main\nsource_issue: la-cagb2\nworker: polecats/furiosa\n",
			issueID:     "la-cagb2",
			want:        true,
		},
		{
			name:        "source_issue at end of description (with trailing newline)",
			description: "branch: fix/thing\nsource_issue: gt-99\n",
			issueID:     "gt-99",
			want:        true,
		},
		{
			name:        "source_issue at end without trailing newline — no match",
			description: "branch: fix/thing\nsource_issue: gt-99",
			issueID:     "gt-99",
			want:        false,
		},
		{
			name:        "empty description",
			description: "",
			issueID:     "gt-abc",
			want:        false,
		},
		{
			name:        "empty issue ID",
			description: "source_issue: gt-abc\n",
			issueID:     "",
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MatchesMRSourceIssue(tt.description, tt.issueID)
			if got != tt.want {
				t.Errorf("MatchesMRSourceIssue(%q, %q) = %v, want %v",
					tt.description, tt.issueID, got, tt.want)
			}
		})
	}
}

func TestIsMRMerged(t *testing.T) {
	tests := []struct {
		name  string
		issue *Issue
		want  bool
	}{
		{
			name: "closed with close_reason merged",
			issue: &Issue{
				Status:      "closed",
				Description: "branch: polecat/obsidian\ntarget: feature/oci\nclose_reason: merged\n",
			},
			want: true,
		},
		{
			name: "closed with merge_commit but no close_reason",
			issue: &Issue{
				Status:      "closed",
				Description: "branch: polecat/obsidian\ntarget: feature/oci\nmerge_commit: 9464bbb\n",
			},
			want: true,
		},
		{
			name: "closed as rejected",
			issue: &Issue{
				Status:      "closed",
				Description: "branch: polecat/obsidian\ntarget: feature/oci\nclose_reason: rejected\n",
			},
			want: false,
		},
		{
			name: "closed as superseded",
			issue: &Issue{
				Status:      "closed",
				Description: "branch: polecat/obsidian\ntarget: feature/oci\nclose_reason: superseded\n",
			},
			want: false,
		},
		{
			name: "still open",
			issue: &Issue{
				Status:      "open",
				Description: "branch: polecat/obsidian\ntarget: feature/oci\n",
			},
			want: false,
		},
		{
			name:  "nil issue",
			issue: nil,
			want:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsMRMerged(tc.issue); got != tc.want {
				t.Errorf("IsMRMerged() = %v, want %v", got, tc.want)
			}
		})
	}
}
