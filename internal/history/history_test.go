package history

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func entry(i int, ok bool) Entry {
	e := Entry{Time: time.Date(2026, 11, 30, 10, 0, i, 0, time.UTC), ConnID: "c1", SQL: "SELECT " + string(rune('0'+i)), DurationMS: int64(i), Rows: int64(i * 2), OK: ok}
	if !ok {
		e.Error = "boom ***"
	}
	return e
}

func TestAppendLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "history.jsonl")
	var all []Entry
	for i := 1; i <= 5; i++ {
		e := entry(i, i != 3)
		all = append(all, e)
		if err := Append(path, e); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		limit int
		want  []int // 依序的 entry 編號
	}{
		{"all newest first", 0, []int{5, 4, 3, 2, 1}},
		{"negative is all", -1, []int{5, 4, 3, 2, 1}},
		{"limit 2", 2, []int{5, 4}},
		{"limit larger than count", 99, []int{5, 4, 3, 2, 1}},
		{"limit 1", 1, []int{5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(path, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			var want []Entry
			for _, n := range tt.want {
				want = append(want, all[n-1])
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v\nwant %+v", got, want)
			}
		})
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %o", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Dir(path)); fi.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %o", fi.Mode().Perm())
	}
}

func TestAppendTightensExistingMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	if err := os.WriteFile(path, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, entry(1, true)); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o", fi.Mode().Perm())
	}
}

func TestLoadEdgeCases(t *testing.T) {
	dir := t.TempDir()
	if got, err := Load(filepath.Join(dir, "none"), 10); got != nil || err != nil {
		t.Errorf("missing file: %v %v", got, err)
	}
	p := filepath.Join(dir, "h.jsonl")
	long := strings.Repeat("x", 200_000)
	os.WriteFile(p, []byte(`{"sql":"a","ok":true}`+"\nnot json\n\n"+`{"sql":"`+long+`","ok":true}`+"\n"), 0o600)
	got, err := Load(p, 0)
	if err != nil || len(got) != 2 || got[0].SQL != long || got[1].SQL != "a" {
		t.Errorf("got %d entries err=%v", len(got), err)
	}
}

func TestMultilineSQLStaysOneLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h.jsonl")
	e := Entry{SQL: "SELECT 1\nFROM t\n", OK: true}
	if err := Append(p, e); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if strings.Count(string(data), "\n") != 1 {
		t.Errorf("file = %q", data)
	}
	got, _ := Load(p, 1)
	if len(got) != 1 || got[0].SQL != e.SQL {
		t.Errorf("got %+v", got)
	}
}
