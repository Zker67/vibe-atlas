package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zker67/vibe-atlas/internal/mcp"
)

func TestCommandCatalog(t *testing.T) {
	text, err := skill("test", "all")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range commands {
		if !strings.Contains(text, "vibe-atlas "+c.name) {
			t.Errorf("guide is missing %s", c.name)
		}
		seen[c.method] = true
		for _, key := range strings.Fields(c.options) {
			if _, ok := options[key]; !ok {
				t.Errorf("%s has an unknown option %q", c.name, key)
			}
		}
		for _, key := range strings.Fields(c.options + " " + globalFlags) {
			h, err := help(c.name)
			if err != nil || !strings.Contains(h, "--"+key) {
				t.Errorf("help %s lacks --%s", c.name, key)
			}
		}
	}
	for _, tool := range append(mcp.ToolsOf(mcp.TierFull), "start_next", "wrap_up") {
		if !seen[tool] {
			t.Errorf("missing command for %s", tool)
		}
	}
}

func TestCLIParsing(t *testing.T) {
	t.Setenv("VIBE_ATLAS_SESSION", "")
	for _, args := range [][]string{
		{"item", "add", "--version"}, {"item", "note", "12", "--replace", "text"},
		{"item", "update", "12", "--append", "a", "--replace", "b", "--expected-updated-at", "2"},
		{"item", "add", "t", "--project", "one", "--project", "two"},
		{"item", "add", "t", "--link-session", "--deeplink", "url"},
		{"item", "add", "--stdin"}, {"item", "note", "12", "--append", "-"},
		{"item", "move", "12", "--anchor", "2"}, {"item", "trash", "1,-3"},
		{"item", "status", "2", "scheduled"}, {"item", "status", "2", "done", "--scheduled-at", "1"},
		{"items", "--unknown"}, {"items", "--limit", "0"}, {"item", "show", "0"},
		{"item", "add", "t", "--json=false"}, {"item", "note", "12", "--append", "--json"},
	} {
		if _, err := parse(args, strings.NewReader("")); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	got, err := parse([]string{"item", "add", "--project=work", "--image", "a.png", "--image", "b.png", "--", "--json"}, nil)
	if err != nil || got.json {
		t.Fatal(got, err)
	}
	item := got.params["items"].([]map[string]any)[0]
	images := item["images"].([]string)
	if item["title"] != "--json" || len(images) != 2 || !filepath.IsAbs(images[0]) {
		t.Fatal(item)
	}
	list, err := parse([]string{"items", "--status", "doing,todo", "--limit", "8"}, nil)
	if err != nil || !slices.Equal(list.params["status"].([]string), []string{"doing", "todo"}) || list.params["limit"] != int64(8) {
		t.Fatal(list, err)
	}
}

func TestOfflineErrorsAndInput(t *testing.T) {
	t.Setenv("VIBE_ATLAS_SESSION", "")
	app := App{Version: "test", DataDir: t.TempDir()}
	for _, text := range []string{"[]", "[null]", `[{"title":"ok"}]{}`, strings.Repeat("x", 1<<20+1), "\xff"} {
		var stdout, stderr bytes.Buffer
		code := app.Run([]string{"item", "add", "--stdin", "--json"}, strings.NewReader(text), &stdout, &stderr)
		if code != 2 || !json.Valid(stdout.Bytes()) || stderr.Len() != 0 {
			t.Fatalf("exit %d, stdout=%s stderr=%s", code, &stdout, &stderr)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := app.Run([]string{"item", "show", "oops"}, nil, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatal(code, &stdout, &stderr)
	}
}
