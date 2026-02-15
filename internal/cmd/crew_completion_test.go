package cmd

import (
	"os"
	"sort"
	"testing"

	"github.com/spf13/cobra"
)

func TestResolveCrewRig_UniqueCrewName(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"alice"},
		"rig-b": {"bob"},
	})

	got := resolveCrewRig(townRoot, "alice")
	if got != "rig-a" {
		t.Errorf("resolveCrewRig(alice) = %q, want rig-a", got)
	}

	got = resolveCrewRig(townRoot, "bob")
	if got != "rig-b" {
		t.Errorf("resolveCrewRig(bob) = %q, want rig-b", got)
	}
}

func TestResolveCrewRig_AmbiguousCrewName(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"shared"},
		"rig-b": {"shared"},
	})

	got := resolveCrewRig(townRoot, "shared")
	if got != "" {
		t.Errorf("resolveCrewRig(shared) = %q, want empty (ambiguous)", got)
	}
}

func TestResolveCrewRig_NotFound(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"alice"},
	})

	got := resolveCrewRig(townRoot, "nobody")
	if got != "" {
		t.Errorf("resolveCrewRig(nobody) = %q, want empty", got)
	}
}

func TestResolveCrewRig_NoRigs(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{})

	got := resolveCrewRig(townRoot, "alice")
	if got != "" {
		t.Errorf("resolveCrewRig(alice) = %q, want empty (no rigs)", got)
	}
}

func TestCompleteCrewNames_UniqueNames(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"alice"},
		"rig-b": {"bob"},
	})

	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	if err := os.Chdir(townRoot); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	completions, directive := completeCrewNames(&cobra.Command{}, nil, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want ShellCompDirectiveNoFileComp", directive)
	}

	sort.Strings(completions)
	// Unique names show as "name\trig"
	if len(completions) != 2 {
		t.Fatalf("expected 2 completions, got %d: %v", len(completions), completions)
	}
	// Completions include tab-separated description
	expected := []string{"alice\trig-a", "bob\trig-b"}
	sort.Strings(expected)
	for i, want := range expected {
		if completions[i] != want {
			t.Errorf("completion[%d] = %q, want %q", i, completions[i], want)
		}
	}
}

func TestCompleteCrewNames_AmbiguousNames(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"shared", "alice"},
		"rig-b": {"shared"},
	})

	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	if err := os.Chdir(townRoot); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	completions, _ := completeCrewNames(&cobra.Command{}, nil, "sh")
	// "shared" exists in 2 rigs, should offer rig/name format
	sort.Strings(completions)
	expected := []string{"rig-a/shared", "rig-b/shared"}
	sort.Strings(expected)
	if len(completions) != 2 {
		t.Fatalf("expected 2 completions for ambiguous name, got %d: %v", len(completions), completions)
	}
	for i, want := range expected {
		if completions[i] != want {
			t.Errorf("completion[%d] = %q, want %q", i, completions[i], want)
		}
	}
}

func TestCompleteCrewNames_PrefixFilter(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"alice", "alex"},
		"rig-b": {"bob"},
	})

	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	if err := os.Chdir(townRoot); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	completions, _ := completeCrewNames(&cobra.Command{}, nil, "al")
	sort.Strings(completions)
	if len(completions) != 2 {
		t.Fatalf("expected 2 completions for 'al' prefix, got %d: %v", len(completions), completions)
	}
	// Both are unique, so bare names with rig description
	for _, c := range completions {
		if c != "alice\trig-a" && c != "alex\trig-a" {
			t.Errorf("unexpected completion %q", c)
		}
	}
}

func TestCompleteCrewNames_SecondArgReturnsNothing(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"rig-a": {"alice"},
	})

	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	if err := os.Chdir(townRoot); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	// When one arg is already provided, no more completions
	completions, _ := completeCrewNames(&cobra.Command{}, []string{"alice"}, "")
	if len(completions) != 0 {
		t.Errorf("expected no completions for second arg, got %v", completions)
	}
}

func TestCompleteRigNames(t *testing.T) {
	townRoot := setupTestTownForCrewList(t, map[string][]string{
		"alpha":   {"alice"},
		"bravo":   {"bob"},
		"charlie": {},
	})

	originalWd, _ := os.Getwd()
	defer os.Chdir(originalWd)
	if err := os.Chdir(townRoot); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	// All rigs
	completions, directive := completeRigNames(&cobra.Command{}, nil, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want ShellCompDirectiveNoFileComp", directive)
	}
	sort.Strings(completions)
	expected := []string{"alpha", "bravo", "charlie"}
	if len(completions) != 3 {
		t.Fatalf("expected 3 completions, got %d: %v", len(completions), completions)
	}
	for i, want := range expected {
		if completions[i] != want {
			t.Errorf("completion[%d] = %q, want %q", i, completions[i], want)
		}
	}

	// Prefix filter
	completions, _ = completeRigNames(&cobra.Command{}, nil, "b")
	if len(completions) != 1 || completions[0] != "bravo" {
		t.Errorf("prefix 'b' completions = %v, want [bravo]", completions)
	}
}
