package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// newSubmoduleRemote creates a local "app" repository with the submodule
// "libs/core", which itself has the submodule "vendor/deep", and returns
// app's path to clone from.
func newSubmoduleRemote(t *testing.T) string {
	t.Helper()
	// Local paths as submodule URLs need protocol.file.allow (git ≥ 2.38.1).
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	src := t.TempDir()
	deep, core, app := filepath.Join(src, "deep"), filepath.Join(src, "core"), filepath.Join(src, "app")
	makeRepo(t, deep, "# deep\n")
	makeRepo(t, core, "# core\n")
	run(t, core, "git", "submodule", "add", "-q", deep, "vendor/deep")
	run(t, core, "git", "commit", "-q", "-m", "add deep")
	makeRepo(t, app, "# app\n")
	run(t, app, "git", "submodule", "add", "-q", core, "libs/core")
	run(t, app, "git", "commit", "-q", "-m", "add core")
	return app
}

func fetched(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "README.md"))
	return err == nil
}

func TestCloneRecurseSubmodules(t *testing.T) {
	app := newSubmoduleRemote(t)
	root := t.TempDir()
	for _, flag := range []string{"-r", "--recurse-submodules"} {
		dest := filepath.Join(root, strings.TrimLeft(flag, "-"))
		if err := clone(root, []string{flag, app, filepath.Base(dest)}); err != nil {
			t.Fatalf("clone %s: %v", flag, err)
		}
		if !fetched(filepath.Join(dest, "libs/core")) || !fetched(filepath.Join(dest, "libs/core/vendor/deep")) {
			t.Errorf("clone %s: submodules (and nested ones) should be fetched", flag)
		}
		if got := pendingSubmodules(dest); got != nil {
			t.Errorf("clone %s: pending submodules = %v, want none", flag, got)
		}
	}
}

func TestCloneWithoutFlagLeavesSubmodules(t *testing.T) {
	app := newSubmoduleRemote(t)
	root := t.TempDir()
	// Tests have no terminal, so clone only prints a hint and doesn't ask.
	if err := clone(root, []string{app, "plain"}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "plain")
	if fetched(filepath.Join(dest, "libs/core")) {
		t.Error("submodule fetched without -r")
	}
	if got := pendingSubmodules(dest); !reflect.DeepEqual(got, []string{"libs/core"}) {
		t.Errorf("pending submodules = %v", got)
	}
}

func TestOfferSubmodules(t *testing.T) {
	app := newSubmoduleRemote(t)
	root := t.TempDir()
	newClone := func(name string) string {
		t.Helper()
		if err := runClone(app, filepath.Join(root, name), false); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(root, name)
	}

	t.Run("yes", func(t *testing.T) {
		dest := newClone("yes")
		var out strings.Builder
		offerSubmodules(dest, strings.NewReader("y\n"), &out, true)
		if !strings.Contains(out.String(), "1 submodule that weren't fetched: libs/core") || !strings.Contains(out.String(), "[y/N]") {
			t.Errorf("prompt = %q", out.String())
		}
		if !fetched(filepath.Join(dest, "libs/core")) || !fetched(filepath.Join(dest, "libs/core/vendor/deep")) {
			t.Error("answering y should fetch submodules recursively")
		}
	})

	for i, answer := range []string{"n\n", "\n", ""} {
		t.Run(fmt.Sprintf("answer %q", answer), func(t *testing.T) {
			dest := newClone(fmt.Sprintf("no%d", i))
			var out strings.Builder
			offerSubmodules(dest, strings.NewReader(answer), &out, true)
			if fetched(filepath.Join(dest, "libs/core")) {
				t.Errorf("answer %q fetched submodules", answer)
			}
			if !strings.Contains(out.String(), "skipped; fetch them later with: git -C") {
				t.Errorf("output = %q", out.String())
			}
		})
	}

	t.Run("not interactive", func(t *testing.T) {
		dest := newClone("batch")
		var out strings.Builder
		offerSubmodules(dest, strings.NewReader("y\n"), &out, false)
		if fetched(filepath.Join(dest, "libs/core")) || strings.Contains(out.String(), "[y/N]") {
			t.Errorf("must not ask or fetch without a terminal: %q", out.String())
		}
		if !strings.Contains(out.String(), "submodule update --init --recursive") {
			t.Errorf("expected a hint, got %q", out.String())
		}
	})

	t.Run("no submodules", func(t *testing.T) {
		plain := filepath.Join(t.TempDir(), "o", "plain")
		makeRepo(t, plain, "# plain\n")
		var out strings.Builder
		offerSubmodules(plain, strings.NewReader("y\n"), &out, true)
		if out.Len() != 0 {
			t.Errorf("no output expected, got %q", out.String())
		}
	})
}

func TestCloneFlagAfterURL(t *testing.T) {
	root := t.TempDir()
	err := clone(root, []string{"https://github.com/user/proj", "-r"})
	if err == nil || !strings.Contains(err.Error(), "flags must come before the URL") {
		t.Errorf("err = %v", err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("nothing should be created, got %v", entries)
	}
}

func TestDescribeSubmodules(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want string
	}{
		{[]string{"a"}, "has 1 submodule that weren't fetched: a"},
		{[]string{"a", "b"}, "has 2 submodules that weren't fetched: a, b"},
		{[]string{"a", "b", "c", "d", "e", "f", "g"}, "has 7 submodules that weren't fetched: a, b, c, d, e and 2 more"},
	} {
		if got := describeSubmodules(tc.in); !strings.HasSuffix(got, tc.want) {
			t.Errorf("describeSubmodules(%v) = %q", tc.in, got)
		}
	}
}

func TestAskYesNo(t *testing.T) {
	for in, want := range map[string]bool{"y\n": true, "YES\n": true, " y \n": true, "n\n": false, "\n": false, "": false, "yeah\n": false} {
		var out strings.Builder
		if got := askYesNo(strings.NewReader(in), &out, "Fetch?"); got != want {
			t.Errorf("askYesNo(%q) = %v, want %v", in, got, want)
		}
	}
}
