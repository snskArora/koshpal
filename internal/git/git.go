package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// Repos holds the bare repositories, one directory per kosh ID.
type Repos struct{ root string }

func Open(dataDir string) (*Repos, error) {
	root, err := filepath.Abs(filepath.Join(dataDir, "koshes"))
	if err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("git"); err != nil {
		return nil, err
	}
	return &Repos{root: root}, os.MkdirAll(root, 0o700)
}

func (r *Repos) Path(id uuid.UUID) string { return filepath.Join(r.root, id.String()+".git") }

func (r *Repos) Init(ctx context.Context, id uuid.UUID, branch string) error {
	return run(ctx, "init", "--quiet", "--bare", "--template=", "--initial-branch="+branch, r.Path(id))
}

func (r *Repos) Remove(id uuid.UUID) error { return os.RemoveAll(r.Path(id)) }

func run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}

// environ keeps the server's own secrets and any machine git configuration away from git.
func environ() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0"}
}
