// Package git runs read-only git commands and parses their output.
package git

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const gitTimeout = 5 * time.Second

// Run runs a read-only git command in dir and returns its trimmed stdout.
func Run(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// Don't take index.lock for status refreshes, so we never block (or are
	// blocked by) a git command the user is running in that repo.
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	return strings.TrimRight(string(out), "\n"), err
}

// Status is the state of a working tree.
type Status struct {
	Branch        string
	Upstream      bool
	Ahead, Behind int
	Changes       []string // "XY path", like `git status --short`
	Err           error
}

// Dirty reports whether there are uncommitted changes.
func (s Status) Dirty() bool { return len(s.Changes) > 0 }

// LoadStatus reads the status of the repository in dir.
func LoadStatus(dir string) Status {
	out, err := Run(dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return Status{Err: err}
	}
	return parseStatus(out)
}

// parseStatus parses `git status --porcelain=v2 --branch` output.
func parseStatus(out string) Status {
	var st Status
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			st.Branch = strings.TrimPrefix(line, "# branch.head ")
		case strings.HasPrefix(line, "# branch.upstream "):
			st.Upstream = true
		case strings.HasPrefix(line, "# branch.ab "):
			for _, f := range strings.Fields(strings.TrimPrefix(line, "# branch.ab ")) {
				n, _ := strconv.Atoi(f[1:])
				if f[0] == '+' {
					st.Ahead = n
				} else {
					st.Behind = n
				}
			}
		case strings.HasPrefix(line, "1 "):
			if f := strings.SplitN(line, " ", 9); len(f) == 9 {
				st.Changes = append(st.Changes, xy(f[1])+" "+f[8])
			}
		case strings.HasPrefix(line, "2 "):
			if f := strings.SplitN(line, " ", 10); len(f) == 10 {
				path, orig, _ := strings.Cut(f[9], "\t")
				st.Changes = append(st.Changes, xy(f[1])+" "+orig+" → "+path)
			}
		case strings.HasPrefix(line, "u "):
			if f := strings.SplitN(line, " ", 11); len(f) == 11 {
				st.Changes = append(st.Changes, xy(f[1])+" "+f[10])
			}
		case strings.HasPrefix(line, "? "):
			st.Changes = append(st.Changes, "?? "+line[2:])
		}
	}
	return st
}

func xy(s string) string { return strings.ReplaceAll(s, ".", " ") }

// IsRepo reports whether dir is the root of a git working tree.
func IsRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}
