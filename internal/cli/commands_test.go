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
		{"item", "status", "2", "done", "--repeat", "daily"}, {"item", "add", "t", "--repeat", "daily"},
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

func TestMarkdownArguments(t *testing.T) {
	t.Setenv("VIBE_ATLAS_SESSION", "")
	const body = "---\r\ntitle: 发布\r\n---\r\n正文"
	for _, args := range [][]string{
		{"item", "note", "12", "--append", body},
		{"item", "update", "12", "--replace", body, "--expected-updated-at", "1"},
		{"item", "note", "12", "--append=" + body},
		{"item", "add", "标题", "--note", body},
		{"project", "update", "--append", body},
	} {
		in, err := parse(args, nil)
		if err != nil {
			t.Error(err)
			continue
		}
		text := in.params["note"]
		switch in.cmd.name {
		case "project update":
			text = in.params["description"]
		case "item add":
			text = in.params["items"].([]map[string]any)[0]["note"]
		}
		if text != body {
			t.Errorf("body changed: %q", text)
		}
	}
	for _, arg := range []string{"--", "--json", "--typo", "--project=work"} {
		if _, err := parse([]string{"item", "note", "12", "--append", arg}, nil); err == nil {
			t.Errorf("consumed %q as Markdown", arg)
		}
	}
}

func TestOrgNeedsProjectForProjectCommands(t *testing.T) {
	for _, args := range [][]string{
		{"items", "--org", "个人"}, {"item", "add", "待办", "--org", "个人"},
		{"project", "show", "--org", "个人"}, {"item", "move", "2", "--org", "个人", "--anchor", "1", "--place", "inside"},
	} {
		if _, err := parse(args, nil); err == nil || !strings.Contains(err.Error(), "--project") || strings.Contains(err.Error(), "仅用于") {
			t.Errorf("missing actionable project hint for %v: %v", args, err)
		}
	}
}

func TestCLIChoiceHints(t *testing.T) {
	for _, tc := range []struct{ args, hint string }{
		{"item add 标题 --type test", "--type"},
		{"item update 12 --type test", "improve"},
		{"items --status doing,bad", "--status"},
		{"item status 12 bad", "reopen"},
		{"project update --stage test", "--stage"},
		{"projects --stage bad", "testing"},
		{"item move 12 --anchor 1 --place bad", "--place"},
		{"item note 12 --replace x --expected-updated-at 123 --image fake.png", "--image"},
	} {
		if _, err := parse(strings.Fields(tc.args), nil); err == nil || !strings.Contains(err.Error(), tc.hint) {
			t.Errorf("%s: %v, want %q", tc.args, err, tc.hint)
		}
	}
}
