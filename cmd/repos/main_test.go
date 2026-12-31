package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestShellInit runs the shell function in each installed shell against a
// stub `repos` binary.
func TestShellInit(t *testing.T) {
	target := filepath.Join(t.TempDir(), "my repo")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	target, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	stub := "#!/bin/sh\n[ \"$1\" = cancel ] && exit 130\nprintf '%s\\n' \"$TARGET\"\n"
	if err := os.WriteFile(filepath.Join(bin, "repos"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}

	for shell, args := range map[string][]string{
		"bash": {"--norc", "--noprofile", "-c"},
		"zsh":  {"-f", "-c"},
		"fish": {"--no-config", "-c"},
	} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(shell + " is not installed")
			}
			code, err := shellInit(shell)
			if err != nil {
				t.Fatal(err)
			}
			sh := func(script string) (string, error) {
				cmd := exec.Command(path, append(args, code+script)...)
				cmd.Dir = bin
				cmd.Env = append(os.Environ(), "TARGET="+target, "HOME="+t.TempDir(),
					"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				out, err := cmd.Output()
				return strings.TrimSpace(string(out)), err
			}
			if got, err := sh("repos\npwd -P"); err != nil || got != target {
				t.Errorf("after picking: pwd = %q, %v; want %q", got, err, target)
			}
			_, err = sh("repos cancel")
			if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != exitCancelled {
				t.Errorf("after cancelling: err = %v, want exit status %d", err, exitCancelled)
			}
		})
	}
	if _, err := shellInit("tcsh"); err == nil {
		t.Error("shellInit(tcsh) should fail")
	}
}
