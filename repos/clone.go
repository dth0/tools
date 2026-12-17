package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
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
	st := newANSIStyles(lipgloss.NewRenderer(os.Stderr))
	return runWithProgress(exec.Command("git", append(args, "--", url, dest)...),
		"Cloning "+st.bold.Render(url), "clone failed",
		func(elapsed time.Duration) string {
			return "cloned into " + st.bold.Render(tildify(dest)) + " " + st.faint.Render(seconds(elapsed))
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
	st := newANSIStyles(lipgloss.NewRenderer(out))
	hint := "git -C " + tildify(dest) + " submodule update --init --recursive"
	fmt.Fprintln(out, st.yellow.Render("!")+" "+describeSubmodules(subs))
	if !interactive {
		fmt.Fprintln(out, st.faint.Render("  fetch them with: "+hint))
		return
	}
	if !askYesNo(in, out, "  Fetch them now?") {
		fmt.Fprintln(out, st.faint.Render("  skipped; fetch them later with: "+hint))
		return
	}
	if err := fetchSubmodules(dest, len(subs)); err != nil {
		fmt.Fprintln(out, st.yellow.Render("  fetching submodules failed ("+err.Error()+"); retry with: "+hint))
	}
}

// pendingSubmodules returns the paths of dir's submodules that aren't
// initialised yet, i.e. what `git submodule update --init` would fetch.
func pendingSubmodules(dir string) []string {
	if _, err := os.Stat(filepath.Join(dir, ".gitmodules")); err != nil {
		return nil
	}
	out, err := git(dir, "submodule", "status")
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
			st := newANSIStyles(lipgloss.NewRenderer(os.Stderr))
			return fmt.Sprintf("fetched %d %s %s", n, noun, st.faint.Render(seconds(elapsed)))
		})
}

func seconds(d time.Duration) string { return fmt.Sprintf("(%.1fs)", d.Seconds()) }

// runWithProgress runs a git command that reports --progress. On a terminal
// it shows a single animated progress line and finishes with ✓ done(elapsed)
// or ✗ failed; git's full output is only printed if the command fails.
func runWithProgress(cmd *exec.Cmd, header, failed string, done func(time.Duration) string) error {
	cmd.Stdin = os.Stdin
	if !term.IsTerminal(int(os.Stderr.Fd())) {
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		return cmd.Run()
	}

	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = w, w
	p := newProgress(os.Stderr)
	p.header(header)
	start := time.Now()
	if err := cmd.Start(); err != nil {
		w.Close()
		r.Close()
		return err
	}
	w.Close()

	var log bytes.Buffer
	sc := bufio.NewScanner(r)
	sc.Split(splitLines)
	for sc.Scan() {
		line := sc.Text()
		log.WriteString(line + "\n")
		p.update(line)
	}
	r.Close()
	err = cmd.Wait()
	p.stop()

	if err != nil {
		p.finish(p.st.red.Render("✗") + " " + failed)
		os.Stderr.Write(log.Bytes())
		return err
	}
	p.finish(p.st.green.Render("✓") + " " + done(time.Since(start)))
	return nil
}

// splitLines splits on \n or \r, since git redraws progress with \r.
func splitLines(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

var (
	// git's progress phases are capitalised ("Receiving objects: 45% ..."),
	// unlike its "fatal:", "warning:" and "error:" messages.
	progressRe = regexp.MustCompile(`^(?:remote:\s*)?([A-Z][a-z]+(?: [a-z]+)*):\s+(\d+)%`)
	phaseRe    = regexp.MustCompile(`^(?:remote:\s*)?([A-Z][a-z]+(?: [a-z]+)*):`)
	speedRe    = regexp.MustCompile(`\|\s*([\d.]+ \S+/s)`)
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const barWidth = 24

type progress struct {
	out     *os.File
	st      styles
	mu      sync.Mutex
	phase   string
	percent int // -1 when unknown
	speed   string
	frame   int
	started bool
	done    chan struct{}
	wg      sync.WaitGroup
}

func newProgress(out *os.File) *progress {
	// ANSI palette colours follow the terminal theme, so unlike the picker we
	// never have to query the terminal's background colour. That query can't
	// be answered reliably here while git is also using the terminal.
	r := lipgloss.NewRenderer(out)
	return &progress{out: out, st: newANSIStyles(r), percent: -1, done: make(chan struct{})}
}

func (p *progress) header(text string) {
	fmt.Fprintf(p.out, "%s %s\n", p.st.accent.Render("↓"), text)
}

// update consumes one line of git output. The spinner only starts ticking
// once git reports progress, so it never redraws over a credential or SSH
// host-key prompt that git writes to the terminal before the transfer.
func (p *progress) update(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m := progressRe.FindStringSubmatch(line); m != nil {
		p.phase = m[1]
		fmt.Sscan(m[2], &p.percent)
		if s := speedRe.FindStringSubmatch(line); s != nil {
			p.speed = s[1]
		}
	} else if m := phaseRe.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "Cloning into") {
		p.phase, p.percent, p.speed = m[1], -1, ""
	} else {
		return
	}
	if !p.started {
		p.started = true
		p.wg.Add(1)
		go p.tick()
	}
	p.draw()
}

func (p *progress) tick() {
	defer p.wg.Done()
	t := time.NewTicker(80 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-t.C:
			p.mu.Lock()
			p.frame++
			p.draw()
			p.mu.Unlock()
		}
	}
}

// draw must be called with p.mu held.
func (p *progress) draw() {
	line := p.st.accent.Render(spinnerFrames[p.frame%len(spinnerFrames)]) + " " + p.phase
	if p.percent >= 0 {
		filled := p.percent * barWidth / 100
		line += "  " + p.st.accent.Render(strings.Repeat("━", filled)) +
			p.st.faint.Render(strings.Repeat("━", barWidth-filled)) +
			fmt.Sprintf(" %3d%%", p.percent)
	}
	if p.speed != "" && strings.HasPrefix(p.phase, "Receiving") {
		line += "  " + p.st.faint.Render(p.speed)
	}
	fmt.Fprint(p.out, "\r\x1b[2K"+line)
}

func (p *progress) stop() {
	close(p.done)
	p.wg.Wait()
}

func (p *progress) finish(msg string) {
	fmt.Fprint(p.out, "\r\x1b[2K"+msg+"\n")
}
