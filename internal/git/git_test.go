package git

import (
	"reflect"
	"testing"
)

func TestParseStatus(t *testing.T) {
	st := parseStatus(`# branch.oid abc
# branch.head feature/x
# branch.upstream origin/feature/x
# branch.ab +2 -1
1 .M N... 100644 100644 100644 aaa bbb src/main go.go
2 R. N... 100644 100644 100644 aaa bbb R100 new.go	old.go
? untracked file.txt`)
	if st.Branch != "feature/x" || !st.Upstream || st.Ahead != 2 || st.Behind != 1 {
		t.Errorf("branch info = %+v", st)
	}
	want := []string{" M src/main go.go", "R  old.go → new.go", "?? untracked file.txt"}
	if !reflect.DeepEqual(st.Changes, want) {
		t.Errorf("changes = %q, want %q", st.Changes, want)
	}
}
