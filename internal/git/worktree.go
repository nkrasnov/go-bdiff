package git

import (
	"fmt"
	"os"
	"os/exec"
)

func CreateWorktree(repoDir, rev string) (string, func(), error) {
	tmpDir, err := os.MkdirTemp("", "go-bdiff-*")
	if err != nil {
		return "", nil, err
	}
	cmd := exec.Command("git", "-C", repoDir, "worktree", "add", "--detach", tmpDir, rev)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(tmpDir)
		return "", nil, fmt.Errorf("%v: %s", err, string(out))
	}
	cleanup := func() {
		exec.Command("git", "-C", repoDir, "worktree", "remove", "--force", tmpDir).Run()
		os.RemoveAll(tmpDir)
	}
	return tmpDir, cleanup, nil
}
