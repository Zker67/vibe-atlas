package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillInstallUpdateAndRemoval(t *testing.T) {
	root := t.TempDir()
	t.Setenv("USERPROFILE", root)
	t.Setenv("HOME", root)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, "自定义 Claude"))
	home, err := os.UserHomeDir()
	if err != nil || home != root {
		t.Fatalf("temporary home: %s %v", home, err)
	}
	if err := Change(root, "../outside", true); err == nil {
		t.Fatal("arbitrary target accepted")
	}
	for _, target := range []string{"codex", "claude"} {
		path, err := skillPath(root, target)
		if err != nil || !strings.HasPrefix(path, root+string(os.PathSeparator)) {
			t.Fatal(path, err)
		}
		state := func(want string) {
			t.Helper()
			if got := inspectSkill(target, path); got.State != want {
				t.Fatalf("%s: got %+v, want %s", target, got, want)
			}
		}
		write := func(content string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		change := func(install bool) {
			t.Helper()
			if err := Change(root, target, install); err != nil {
				t.Fatal(err)
			}
		}
		state("missing")
		change(true)
		state("current")
		change(true)
		write(managedSkill("old"))
		state("update")
		change(true)
		state("current")
		for _, body := range []string{managedSkill(entry) + "personal notes", "my own Skill"} {
			write(body)
			state("protected")
			for _, install := range []bool{true, false} {
				if err := Change(root, target, install); err == nil {
					t.Fatal("personal file changed")
				}
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != body {
				t.Fatal("did not preserve user file")
			}
		}
		write(managedSkill(entry))
		other := filepath.Join(filepath.Dir(path), "keep.md")
		if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		change(false)
		change(false)
		state("missing")
		if got, err := os.ReadFile(other); err != nil || string(got) != "keep" {
			t.Fatal("unrelated file removed")
		}
	}
}

func TestPathRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Vibe Atlas", "bin")
	sep := string(os.PathListSeparator)
	for _, old := range []string{"", "%USERPROFILE%/bin", "some dir" + sep + sep + "next" + sep} {
		path, err := editPath(old, dir, true)
		if err != nil || !hasDir(path, dir) {
			t.Fatal(path, err)
		}
		if again, err := editPath(path, dir, true); err != nil || again != path {
			t.Fatal("duplicate PATH entry")
		}
		if back, err := editPath(path, dir, false); err != nil || old != back {
			t.Fatalf("lost original PATH: %q -> %q", old, back)
		}
	}
	if _, err := editPath("safe", dir+sep+"other", true); err == nil {
		t.Fatal("unsafe PATH entry")
	}
}
