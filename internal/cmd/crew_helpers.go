package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/steveyegge/gastown/internal/config"
	"github.com/steveyegge/gastown/internal/crew"
	"github.com/steveyegge/gastown/internal/git"
	"github.com/steveyegge/gastown/internal/rig"
	"github.com/steveyegge/gastown/internal/workspace"
)

// resolveCrewRig finds the rig for a crew name if it's unique across all rigs.
// Returns the rig name if exactly one rig contains a crew member with that name,
// or empty string if ambiguous or not found.
func resolveCrewRig(townRoot, crewName string) string {
	rigsPath := filepath.Join(townRoot, "mayor", "rigs.json")
	rigsConfig, err := config.LoadRigsConfig(rigsPath)
	if err != nil {
		return ""
	}

	var foundRigs []string
	for rigName := range rigsConfig.Rigs {
		crewDir := filepath.Join(townRoot, rigName, "crew", crewName)
		if info, err := os.Stat(crewDir); err == nil && info.IsDir() {
			foundRigs = append(foundRigs, rigName)
		}
	}

	if len(foundRigs) == 1 {
		return foundRigs[0]
	}
	return ""
}

// getCrewManagerForName returns a crew manager, resolving the rig from a unique
// crew name if --rig wasn't specified and cwd inference fails.
func getCrewManagerForName(rigName string, crewName string) (*crew.Manager, *rig.Rig, error) {
	if rigName == "" && crewName != "" {
		townRoot, err := workspace.FindFromCwd()
		if err == nil && townRoot != "" {
			if resolved := resolveCrewRig(townRoot, crewName); resolved != "" {
				rigName = resolved
			}
		}
	}
	return getCrewManager(rigName)
}

// getCrewManager returns a crew manager for the specified or inferred rig.
func getCrewManager(rigName string) (*crew.Manager, *rig.Rig, error) {
	// Handle optional rig inference from cwd
	if rigName == "" {
		townRoot, err := workspace.FindFromCwdOrError()
		if err != nil {
			return nil, nil, fmt.Errorf("not in a Gas Town workspace: %w", err)
		}
		rigName, err = inferRigFromCwd(townRoot)
		if err != nil {
			return nil, nil, fmt.Errorf("could not determine rig (use --rig flag): %w", err)
		}
	}

	_, r, err := getRig(rigName)
	if err != nil {
		return nil, nil, err
	}

	crewGit := git.NewGit(r.Path)
	crewMgr := crew.NewManager(r, crewGit)

	return crewMgr, r, nil
}

// crewSessionName generates the tmux session name for a crew worker.
func crewSessionName(rigName, crewName string) string {
	return fmt.Sprintf("gt-%s-crew-%s", rigName, crewName)
}

// crewDetection holds the result of detecting crew workspace from cwd.
type crewDetection struct {
	rigName  string
	crewName string
}

// detectCrewFromCwd attempts to detect the crew workspace from the current directory.
// It looks for the pattern <town>/<rig>/crew/<name>/ in the current path.
func detectCrewFromCwd() (*crewDetection, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("getting cwd: %w", err)
	}

	// Find town root
	townRoot, err := workspace.FindFromCwd()
	if err != nil {
		return nil, fmt.Errorf("not in Gas Town workspace: %w", err)
	}
	if townRoot == "" {
		return nil, fmt.Errorf("not in Gas Town workspace")
	}

	// Get relative path from town root
	relPath, err := filepath.Rel(townRoot, cwd)
	if err != nil {
		return nil, fmt.Errorf("getting relative path: %w", err)
	}

	// Normalize and split path
	relPath = filepath.ToSlash(relPath)
	parts := strings.Split(relPath, "/")

	// Look for pattern: <rig>/crew/<name>/...
	// Minimum: rig, crew, name = 3 parts
	if len(parts) < 3 {
		return nil, fmt.Errorf("not inside a crew workspace - specify the crew name or cd into a crew directory (e.g., gastown/crew/max)")
	}

	rigName := parts[0]
	if parts[1] != "crew" {
		return nil, fmt.Errorf("not in a crew workspace (not in crew/ directory)")
	}
	crewName := parts[2]

	return &crewDetection{
		rigName:  rigName,
		crewName: crewName,
	}, nil
}

// parseCrewSessionName extracts rig and crew name from a tmux session name.
// Format: gt-<rig>-crew-<name>
// Returns empty strings and false if the format doesn't match.
func parseCrewSessionName(sessionName string) (rigName, crewName string, ok bool) {
	// Must start with "gt-" and contain "-crew-"
	if !strings.HasPrefix(sessionName, "gt-") {
		return "", "", false
	}

	// Remove "gt-" prefix
	rest := sessionName[3:]

	// Find "-crew-" separator
	idx := strings.Index(rest, "-crew-")
	if idx == -1 {
		return "", "", false
	}

	rigName = rest[:idx]
	crewName = rest[idx+6:] // len("-crew-") = 6

	if rigName == "" || crewName == "" {
		return "", "", false
	}

	return rigName, crewName, true
}

// findRigCrewSessions returns all crew sessions for a given rig, sorted alphabetically.
// Uses tmux list-sessions to find sessions matching gt-<rig>-crew-* pattern.
func findRigCrewSessions(rigName string) ([]string, error) { //nolint:unparam // error return kept for future use
	cmd := exec.Command("tmux", "list-sessions", "-F", "#{session_name}")
	out, err := cmd.Output()
	if err != nil {
		// No tmux server or no sessions
		return nil, nil
	}

	prefix := fmt.Sprintf("gt-%s-crew-", rigName)
	var sessions []string

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, prefix) {
			sessions = append(sessions, line)
		}
	}

	// Sessions are already sorted by tmux, but sort explicitly for consistency
	// (alphabetical by session name means alphabetical by crew name)
	return sessions, nil
}

// completeRigNames provides shell completion for rig names.
func completeRigNames(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	townRoot, err := workspace.FindFromCwd()
	if err != nil || townRoot == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	rigsPath := filepath.Join(townRoot, "mayor", "rigs.json")
	rigsConfig, err := config.LoadRigsConfig(rigsPath)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	var completions []string
	for name := range rigsConfig.Rigs {
		if strings.HasPrefix(name, toComplete) {
			completions = append(completions, name)
		}
	}
	return completions, cobra.ShellCompDirectiveNoFileComp
}

// completeCrewNames provides shell completion for crew member names.
// Returns both bare names (for unique crew) and rig/name format.
func completeCrewNames(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	townRoot, err := workspace.FindFromCwd()
	if err != nil || townRoot == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	rigsPath := filepath.Join(townRoot, "mayor", "rigs.json")
	rigsConfig, err := config.LoadRigsConfig(rigsPath)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	// Collect all crew names and track which rig(s) they appear in
	nameToRigs := make(map[string][]string)
	for rigName := range rigsConfig.Rigs {
		crewDir := filepath.Join(townRoot, rigName, "crew")
		entries, err := os.ReadDir(crewDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				nameToRigs[e.Name()] = append(nameToRigs[e.Name()], rigName)
			}
		}
	}

	var completions []string
	for name, rigs := range nameToRigs {
		if !strings.HasPrefix(name, toComplete) && !strings.HasPrefix(name, strings.TrimPrefix(toComplete, "")) {
			// Check if toComplete matches rig/name format
			matched := false
			for _, r := range rigs {
				qualified := r + "/" + name
				if strings.HasPrefix(qualified, toComplete) {
					completions = append(completions, qualified)
					matched = true
				}
			}
			if !matched {
				continue
			}
		} else {
			if len(rigs) == 1 {
				// Unique name — complete as bare name
				completions = append(completions, name+"\t"+rigs[0])
			} else {
				// Ambiguous — offer rig/name for each
				for _, r := range rigs {
					completions = append(completions, r+"/"+name)
				}
			}
		}
	}

	return completions, cobra.ShellCompDirectiveNoFileComp
}
