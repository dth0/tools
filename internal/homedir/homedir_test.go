package homedir

import "testing"

func TestExpandTildify(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	for short, long := range map[string]string{
		"~":          "/home/me",
		"~/x/y":      "/home/me/x/y",
		"/other":     "/other",
		"/home/meow": "/home/meow",
	} {
		if got := Expand(short); got != long {
			t.Errorf("Expand(%q) = %q, want %q", short, got, long)
		}
		if got := Tildify(long); got != short {
			t.Errorf("Tildify(%q) = %q, want %q", long, got, short)
		}
	}
	if got := Expand("~bob/x"); got != "~bob/x" {
		t.Errorf("Expand(~bob/x) = %q, want it unchanged", got)
	}
}
