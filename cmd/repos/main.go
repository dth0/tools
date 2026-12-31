// repos is a fuzzy project picker and cloner for ~/workspaces.
//
// A child process can't change its parent shell's working directory, so repos
// prints the selected path on stdout and a small shell function does the cd:
//
//	eval "$(repos --init zsh)"   # defines the `repos` shell function
//	repos --init fish | source   # the same, for fish
//
// Usage:
//
//	repos [flags]                     pick a repository
//	repos [flags] clone [-r] <url> [path]  clone <url> into <base>/<host>/<owner>/<repo>
//	                                       (or <base>/<path>) and print its path;
//	                                       -r also clones submodules
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dth0/tools/internal/homedir"
)

const posixInit = `repos() {
  local dir
  dir="$(command repos "$@")" || return
  [ -n "$dir" ] && cd "$dir"
}
`

const fishInit = `function repos
    set -l dir (command repos $argv); or return
    test -n "$dir"; and cd "$dir"
end
`

// shellInit returns the code that defines the `repos` function in shell.
func shellInit(shell string) (string, error) {
	switch shell {
	case "bash", "zsh", "sh":
		return posixInit, nil
	case "fish":
		return fishInit, nil
	}
	return "", fmt.Errorf("unsupported shell %q (supported: bash, zsh, fish)", shell)
}

// exitCancelled is returned when the user dismisses the picker.
const exitCancelled = 130

func main() {
	base := flag.String("base", defaultBase(), "directory containing the repositories (env: REPOS_DIR)")
	depth := flag.Int("depth", 2, "tree depth shown in the preview pane")
	initShell := flag.String("init", "", "print shell integration for `shell` (bash, zsh, fish) and exit")
	icons := flag.Bool("icons", envBool("REPO_ICONS"), "show Nerd Font icons; needs a patched font (env: REPO_ICONS=1)")
	flag.Usage = usage
	flag.Parse()

	if *initShell != "" {
		code, err := shellInit(*initShell)
		if err != nil {
			fatal(err)
		}
		fmt.Print(code)
		return
	}

	root, err := filepath.EvalSymlinks(homedir.Expand(*base))
	if err != nil {
		fatal(err)
	}

	switch flag.Arg(0) {
	case "clone":
		err = clone(root, flag.Args()[1:])
	case "":
		err = pick(root, *depth, *icons)
	default:
		err = fmt.Errorf("unknown command %q", flag.Arg(0))
	}
	if err != nil {
		fatal(err)
	}
}

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintln(out, "Usage:")
	fmt.Fprintln(out, "  repos [flags]                     pick a repository")
	fmt.Fprintln(out, "  repos [flags] clone [-r] <url> [path]  clone <url> into <base>/<host>/<owner>/<repo>")
	fmt.Fprintln(out, "                                         -r, --recurse-submodules: also clone submodules")
	fmt.Fprintln(out, "\nPicker keys:")
	fmt.Fprintln(out, "  enter cd · ctrl-o editor · ctrl-b browser · ctrl-y copy path · ctrl-d delete")
	fmt.Fprintln(out, "  ctrl-t cycle host filter · tab info/tree · esc quit")
	fmt.Fprintln(out, "  type @host (e.g. @gl) in the search to filter by host")
	fmt.Fprintln(out, "\nFlags:")
	flag.PrintDefaults()
}

func envBool(name string) bool {
	switch strings.ToLower(os.Getenv(name)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func defaultBase() string {
	if v := os.Getenv("REPOS_DIR"); v != "" {
		return v
	}
	return "~/workspaces"
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "repos:", err)
	os.Exit(1)
}
