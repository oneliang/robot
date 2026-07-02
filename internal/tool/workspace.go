package tool

import (
	"fmt"
	"os"
	"path/filepath"
)

// Workspace manages tool storage directories.
type Workspace struct {
	permanentDir string // ~/.robot/tools/
	temporaryDir string // <workspace>/.robot/tools/
}

// NewWorkspace creates a workspace manager.
func NewWorkspace(workDir string) (*Workspace, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("get home dir: %w", err)
	}

	w := &Workspace{
		permanentDir: filepath.Join(home, ".robot", "tools"),
		temporaryDir: filepath.Join(workDir, ".robot", "tools"),
	}

	// Ensure directories exist
	for _, dir := range []string{w.permanentDir, w.temporaryDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	return w, nil
}

// PermanentDir returns the permanent tools directory.
func (w *Workspace) PermanentDir() string { return w.permanentDir }

// TemporaryDir returns the temporary tools directory.
func (w *Workspace) TemporaryDir() string { return w.temporaryDir }

// Promote copies a tool definition from temporary to permanent.
func (w *Workspace) Promote(toolName string) error {
	src := ""
	// Find the tool file in temporary dir
	entries, err := os.ReadDir(w.temporaryDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		def, err := LoadDefinition(filepath.Join(w.temporaryDir, e.Name()))
		if err != nil {
			continue
		}
		if def.Name == toolName {
			src = filepath.Join(w.temporaryDir, e.Name())
			break
		}
	}
	if src == "" {
		return fmt.Errorf("tool %q not found in temporary directory", toolName)
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}

	dst := filepath.Join(w.permanentDir, filepath.Base(src))
	return os.WriteFile(dst, data, 0o644)
}
