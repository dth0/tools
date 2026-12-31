package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"

	"github.com/dth0/tools/internal/git"
	"github.com/dth0/tools/internal/homedir"
	"github.com/dth0/tools/internal/style"
)

const cloneUsage = "usage: repos clone [-r|--recurse-submodules] <url> [path]"

// clone runs `git clone <url> <root>/<host>/<path>` and prints the new path.
// Progress goes to stderr so stdout carries only the path for the shell
// function to cd into.
func clone(root string, args []string) error {
	fs := flag.NewFlagSet("clone", flag.ExitOnError)
	var recurse bool
	fs.BoolVar(&recurse, "recurse-submodules", false, "also clone submodules, recursively")
	fs.BoolVar(&recurse, "r", false, "shorthand for --recurse-submodules")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), cloneUsage)
		fs.PrintDefaults()
	}
	_ = fs.Parse(args) // ExitOnError: never returns an error
	args = fs.Args()
	if len(args) < 1 || len(args) > 2 {
		return errors.New(cloneUsage)
	}
	// Go's flag parsing stops at the URL, so a trailing "-r" would otherwise
	// be taken as the target path.
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return fmt.Errorf("flags must come before the URL (%s)", cloneUsage)
		}
	}
	url := args[0]
	var rel string
	var err error
	if len(args) == 2 {
		rel, err = cleanRel(args[1])
	} else {
		rel, err = repoPath(url)
	}
	if err != nil {
		return err
	}

	dest := filepath.Join(root, rel)
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("%s already exists", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}

	if err := runClone(url, dest, recurse); err != nil {
		removeEmptyParents(filepath.Dir(dest), root)
		return fmt.Errorf("git clone failed: %w", err)
	}
	if !recurse {
		interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
		offerSubmodules(dest, os.Stdin, os.Stderr, interactive)
	}
	recordHistory(dest)
	fmt.Println(dest)
	return nil
}

// runClone runs git clone, with --recurse-submodules if recurse is set.
func runClone(url, dest string, recurse bool) error {
	args := []string{"clone", "--progress"}
	if recurse {
		args = append(args, "--recurse-submodules")
	}
	st := style.NewANSI(lipgloss.NewRenderer(os.Stderr))
	return runWithProgress(exec.Command("git", append(args, "--", url, dest)...),
		"Cloning "+st.Bold.Render(url), "clone failed",
		func(elapsed time.Duration) string {
			return "cloned into " + st.Bold.Render(homedir.Tildify(dest)) + " " + st.Faint.Render(seconds(elapsed))
		})
}

// offerSubmodules handles a clone made without --recurse-submodules: if it
// has submodules that aren't fetched yet, it asks whether to fetch them. With
// no terminal to ask on, it only prints how to fetch them later.
func offerSubmodules(dest string, in io.Reader, out io.Writer, interactive bool) {
	subs := pendingSubmodules(dest)
	if len(subs) == 0 {
		return
	}
	st := style.NewANSI(lipgloss.NewRenderer(out))
	hint := "git -C " + homedir.Tildify(dest) + " submodule update --init --recursive"
	fmt.Fprintln(out, st.Yellow.Render("!")+" "+describeSubmodules(subs))
	if !interactive {
		fmt.Fprintln(out, st.Faint.Render("  fetch them with: "+hint))
		return
	}
	if !askYesNo(in, out, "  Fetch them now?") {
		fmt.Fprintln(out, st.Faint.Render("  skipped; fetch them later with: "+hint))
		return
	}
	if err := fetchSubmodules(dest, len(subs)); err != nil {
		fmt.Fprintln(out, st.Yellow.Render("  fetching submodules failed ("+err.Error()+"); retry with: "+hint))
	}
}

// pendingSubmodules returns the paths of dir's submodules that aren't
// initialised yet, i.e. what `git submodule update --init` would fetch.
func pendingSubmodules(dir string) []string {
	if _, err := os.Stat(filepath.Join(dir, ".gitmodules")); err != nil {
		return nil
	}
	out, err := git.Run(dir, "submodule", "status")
	if err != nil {
		return nil
	}
	var paths []string
	for _, l := range strings.Split(out, "\n") {
		// "-<sha> <path>" marks a submodule that isn't initialised.
		if strings.HasPrefix(l, "-") {
			if _, path, ok := strings.Cut(l, " "); ok && path != "" {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

func describeSubmodules(paths []string) string {
	const show = 5
	noun := "submodules"
	if len(paths) == 1 {
		noun = "submodule"
	}
	list := strings.Join(paths[:min(show, len(paths))], ", ")
	if len(paths) > show {
		list += fmt.Sprintf(" and %d more", len(paths)-show)
	}
	return fmt.Sprintf("This repository has %d %s that weren't fetched: %s", len(paths), noun, list)
}

// askYesNo prints question and reads an answer; anything but y/yes is no.
func askYesNo(in io.Reader, out io.Writer, question string) bool {
	fmt.Fprint(out, question+" [y/N] ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func fetchSubmodules(dir string, n int) error {
	cmd := exec.Command("git", "submodule", "update", "--init", "--recursive", "--progress")
	cmd.Dir = dir
	noun := "submodules"
	if n == 1 {
		noun = "submodule"
	}
	return runWithProgress(cmd, fmt.Sprintf("Fetching %d %s", n, noun), "fetching submodules failed",
		func(elapsed time.Duration) string {
			st := style.NewANSI(lipgloss.NewRenderer(os.Stderr))
			return fmt.Sprintf("fetched %d %s %s", n, noun, st.Faint.Render(seconds(elapsed)))
		})
}

func seconds(d time.Duration) string { return fmt.Sprintf("(%.1fs)", d.Seconds()) }
