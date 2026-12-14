package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConflictUsesFreshConfiguredPath(t *testing.T) {
	install := func() (string, string) {
		dir := filepath.Join(t.TempDir(), "命令 目录")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		program := filepath.Join(dir, "vibe-atlas.exe")
		if err := os.WriteFile(program, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir, program
	}
	ours, program := install()
	old, conflict := install()
	t.Setenv("PATH", old)
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	for _, tc := range []struct{ machine, user, want string }{
		{"", ours, ""},
		{"", ours + ";" + old, ""},
		{"", old + ";" + ours, conflict},
		{old, ours, conflict},
		{ours, old, ""},
		{"", "", ""},
	} {
		if got := pathConflict(program, tc.machine, tc.user); !sameDir(got, tc.want) {
			t.Errorf("machine %q, user %q: got %q, want %q", tc.machine, tc.user, got, tc.want)
		}
	}
	if os.Getenv("PATH") != old {
		t.Fatal("changed the process environment")
	}
}
