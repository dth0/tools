package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/dth0/tools/internal/git"
)

type commit struct{ Hash, Subject, When string }

type repoInfo struct {
	Remote   string
	Commits  []commit
	Readme   []string
	ReadmeMD bool // render Readme as Markdown
	Tree     string
}

const readmeLines = 80

func loadInfo(dir string, depth int, label func(string, bool) string) repoInfo {
	info := repoInfo{Tree: renderTree(dir, depth, 300, label)}
	if !git.IsRepo(dir) {
		return info
	}
	info.Remote, _ = git.Run(dir, "remote", "get-url", "origin")
	if out, err := git.Run(dir, "log", "-5", "--format=%h%x1f%s%x1f%cr"); err == nil && out != "" {
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Split(l, "\x1f"); len(f) == 3 {
				info.Commits = append(info.Commits, commit{f[0], f[1], f[2]})
			}
		}
	}
	info.Readme, info.ReadmeMD = readReadme(dir)
	return info
}

func readReadme(dir string) ([]string, bool) {
	for _, name := range []string{"README.md", "README", "README.rst", "README.txt", "readme.md"} {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		defer f.Close()
		var lines []string
		sc := bufio.NewScanner(f)
		for sc.Scan() && len(lines) < readmeLines {
			l := strings.TrimRight(sc.Text(), " \t")
			// Skip HTML and badge images, and collapse blank runs.
			if t := strings.TrimSpace(l); strings.HasPrefix(t, "<") || strings.HasPrefix(t, "[![") || strings.HasPrefix(t, "![") {
				continue
			}
			if l == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
				continue
			}
			lines = append(lines, strings.ReplaceAll(l, "\t", "    "))
		}
		return lines, strings.HasSuffix(strings.ToLower(name), ".md")
	}
	return nil, false
}

// shortWhen compacts git's relative dates: "5 months ago" → "5mo",
// "1 year, 2 months ago" → "1y".
func shortWhen(rel string) string {
	f := strings.Fields(strings.TrimSuffix(rel, " ago"))
	if len(f) < 2 {
		return rel
	}
	unit := strings.TrimSuffix(strings.TrimSuffix(f[1], ","), "s")
	abbr := map[string]string{"second": "s", "minute": "m", "hour": "h", "day": "d", "week": "w", "month": "mo", "year": "y"}[unit]
	if abbr == "" {
		return rel
	}
	return f[0] + abbr
}
