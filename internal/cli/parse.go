package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Zker67/vibe-atlas/internal/mcp"
)

type invocation struct {
	cmd            command
	params         map[string]any
	session        string
	json, showHelp bool
	topic          string
}

func parse(args []string, stdin io.Reader) (invocation, error) {
	in := invocation{params: map[string]any{}, session: os.Getenv("VIBE_ATLAS_SESSION")}
	var words []string
	var keys []string
	version := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--":
			words = append(words, args[i+1:]...)
			i = len(args)
			continue
		case "-h":
			arg = "--help"
		case "-v", "--version":
			version = true
			continue
		}
		if !strings.HasPrefix(arg, "--") {
			words = append(words, arg)
			continue
		}
		key, value, supplied := strings.Cut(arg[2:], "=")
		opt, ok := options[key]
		if !ok {
			return in, fmt.Errorf("未知选项 --%s", key)
		}
		if opt.value == "" && supplied {
			return in, fmt.Errorf("--%s 不接受值", key)
		}
		if opt.value != "" && !supplied {
			if i+1 == len(args) || looksLikeOption(key, args[i+1]) {
				return in, fmt.Errorf("--%s 需要%s，内容以 -- 开头时用 --%s=值", key, opt.value, key)
			}
			i++
			value = args[i]
		}
		switch key {
		case "json":
			in.json = true
		case "help":
			in.showHelp = true
		case "session":
			if strings.TrimSpace(value) == "" {
				return in, errors.New("--session 需要非空名称")
			}
			in.session = value
		default:
			keys = append(keys, key)
			if err := in.setOption(key, value, opt); err != nil {
				return in, err
			}
		}
	}
	if version {
		if len(words) != 0 || len(keys) != 0 {
			return in, errors.New("--version 不能和其他命令同时使用")
		}
		words = []string{"version"}
	}
	if len(in.session) > 128 || strings.ContainsAny(in.session, "\r\n") {
		return in, errors.New("会话名称最多 128 字节，不能换行")
	}
	if len(words) > 0 && words[0] == "help" {
		in.showHelp = true
		words = words[1:]
	}
	if len(words) == 0 || in.showHelp {
		in.showHelp = true
		in.topic = strings.Join(words, " ")
		return in, nil
	}
	for _, c := range commands {
		parts := strings.Fields(c.name)
		if len(words) < len(parts) || !slices.Equal(parts, words[:len(parts)]) {
			continue
		}
		in.cmd = c
		for _, key := range keys {
			if !slices.Contains(strings.Fields(c.options), key) {
				return in, fmt.Errorf("%s 不接受 --%s，请运行 vibe-atlas %s --help", c.name, key, c.name)
			}
		}
		err := in.arguments(words[len(parts):], stdin)
		return in, err
	}
	return in, fmt.Errorf("未知命令 %q，请运行 vibe-atlas --help", words[0])
}

// A Markdown horizontal rule or front matter can start the entire value.
// Keep rejecting a missing argument followed by --json or a misspelled flag.
func looksLikeOption(key, value string) bool {
	if (key == "append" || key == "replace" || key == "note") && strings.HasPrefix(value, "---") {
		return false
	}
	return strings.HasPrefix(value, "--")
}

func positive(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("需要正整数，收到 %q", s)
	}
	return n, nil
}

func (c command) checkChoice(path, label, value string) error {
	values := mcp.EnumValues(c.method, path)
	if !slices.Contains(values, value) {
		return fmt.Errorf("%s 的值 %q 无效，可选 %s", label, value, strings.Join(values, "、"))
	}
	return nil
}

func (in *invocation) setOption(key, value string, opt option) error {
	p := in.params
	if _, seen := p[opt.field]; seen && key != "image" {
		return fmt.Errorf("--%s 不能重复指定", key)
	}
	if opt.value == "" {
		p[opt.field] = true
		return nil
	}
	if strings.TrimSpace(value) == "" && key != "module" && key != "deeplink" && key != "replace" {
		return fmt.Errorf("--%s 不能为空", key)
	}
	switch key {
	case "limit", "parent", "anchor", "expected-updated-at":
		n, err := positive(value)
		if err != nil {
			return fmt.Errorf("--%s %w", key, err)
		}
		p[opt.field] = n
	case "image":
		path, err := filepath.Abs(value)
		if err != nil {
			return err
		}
		images, _ := p[opt.field].([]string)
		p[opt.field] = append(images, path)
	default:
		p[opt.field] = value
	}
	return nil
}

// Keep malformed and oversize stdin from becoming a partial write. The
// transport applies its own bound to the whole encoded request as well.
func readInput(r io.Reader) (string, error) {
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return "", err
	}
	if len(b) > limit || !utf8.Valid(b) {
		return "", errors.New("标准输入须为不超过 1 MiB 的 UTF-8 文本")
	}
	text := strings.TrimPrefix(string(b), "\uFEFF")
	if strings.TrimSpace(text) == "" {
		return "", errors.New("标准输入为空，请通过管道传入内容")
	}
	return text, nil
}

func (in *invocation) arguments(args []string, stdin io.Reader) error {
	c, p := in.cmd, in.params
	usage := fmt.Errorf("用法为 vibe-atlas %s %s，运行时可加 --help 查看选项", c.name, c.args)
	if len(args) > 0 && strings.TrimSpace(args[0]) == "" {
		return usage
	}
	if strings.HasPrefix(c.args, "[项目]") {
		if len(args) > 1 || len(args) == 1 && p["project"] != nil {
			return usage
		}
		if len(args) == 1 {
			p["project"] = args[0]
		}
	}
	if slices.Contains(strings.Fields(c.options), "project") && p["project"] == nil {
		if p["org"] != nil {
			return errors.New("请用 --project 指定这个组织中的项目，例如 --project 杂务 --org 个人。杂务改名后也可用新名称")
		}
		if c.name != "item move" {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			p["project"] = cwd
		}
	}
	if p["append"] != nil && p["replace"] != nil {
		return errors.New("--append 和 --replace 只能选一个")
	}
	if p["replace"] != nil && p["expectedUpdatedAt"] == nil {
		return fmt.Errorf("整段替换前先用 %s 读取最新内容，再把 updatedAt 传给 --expected-updated-at", c.readCommand())
	}
	if p["replace"] != nil && p["images"] != nil {
		return errors.New("--replace 不能与 --image 同用，请在替换正文中保留图片的 Markdown 引用")
	}
	for _, key := range []string{"stage", "status", "type", "place"} {
		value, ok := p[key].(string)
		if !ok {
			continue
		}
		path, values := key, []string{value}
		switch c.method {
		case "list_items":
			path, values = key+"[]", strings.Split(value, ",")
			p[key] = values
		case "create_items":
			path = "items[]." + key
		}
		for _, part := range values {
			if err := c.checkChoice(path, "--"+key, part); err != nil {
				return err
			}
		}
	}
	if p["linkSession"] != nil && (p["deeplink"] != nil || in.session != "") {
		return errors.New("--link-session 需要自动识别的真实对话，不能与 --deeplink 或自定会话同用")
	}
	for _, key := range []string{"append", "replace", "note"} {
		text, ok := p[key].(string)
		if !ok {
			continue
		}
		if text == "-" {
			var err error
			if text, err = readInput(stdin); err != nil {
				return err
			}
		}
		field := "note"
		if c.name == "project update" {
			field = "description"
		}
		delete(p, key)
		p[field] = text
		if key != "note" {
			p[field+"Mode"] = key
		}
	}

	switch c.name {
	case "skill", "guide":
		if len(args) > 1 {
			return usage
		}
		if len(args) == 1 {
			in.topic = args[0]
			p["topic"] = args[0]
		}
	case "context":
		if len(args) != 0 {
			return usage
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		p["cwd"] = cwd
	case "project show", "next":
		// Project arguments are resolved above.
	case "project update":
		if p["description"] == nil && p["stage"] == nil && p["name"] == nil {
			return usage
		}
	case "items":
		if len(args) != 0 {
			return usage
		}
	case "item add":
		return in.newItems(args, stdin)
	case "item show", "item update", "item note":
		if len(args) != 1 {
			return usage
		}
		id, err := positive(args[0])
		if err != nil {
			return err
		}
		if c.method == "update_item" && (len(p) == 0 || len(p) == 1 && p["expectedUpdatedAt"] != nil) {
			return usage
		}
		p["id"] = id
	case "module add", "search":
		if len(args) != 1 {
			return usage
		}
		if c.name == "search" {
			p["query"] = args[0]
		} else {
			p["name"] = args[0]
		}
	case "item link":
		if len(args) != 2 {
			return usage
		}
		for i, key := range []string{"before", "after"} {
			n, err := positive(args[i])
			if err != nil {
				return err
			}
			p[key] = n
		}
	case "item move", "item trash", "item status":
		if c.name == "item status" {
			if len(args) != 2 {
				return usage
			}
			if err := c.checkChoice("status", "状态", args[1]); err != nil {
				return err
			}
			p["status"] = args[1]
			args = args[:1]
			if err := checkSchedule(p); err != nil {
				return err
			}
		}
		if c.name == "item move" {
			if (p["project"] == nil) == (p["anchor"] == nil) || (p["anchor"] == nil) != (p["place"] == nil) {
				return errors.New("指定 --project，或同时指定 --anchor 和 --place")
			}
		}
		if len(args) != 1 {
			return usage
		}
		var ids []int64
		for _, id := range strings.Split(args[0], ",") {
			n, err := positive(id)
			if err != nil {
				return err
			}
			ids = append(ids, n)
		}
		p["ids"] = ids
	default:
		if len(args) != 0 {
			return usage
		}
	}
	return nil
}

func checkSchedule(p map[string]any) error {
	if (p["status"] == "scheduled") != (p["scheduledAt"] != nil) {
		return errors.New("定时需要同时指定 scheduled 和 --scheduled-at")
	}
	if p["repeat"] != nil && p["status"] != "scheduled" {
		return errors.New("--repeat 需要同时指定 scheduled 和 --scheduled-at")
	}
	return nil
}

func (in *invocation) newItems(args []string, stdin io.Reader) error {
	item := in.params
	p := map[string]any{"project": item["project"]}
	delete(item, "project")
	if org, ok := item["org"]; ok {
		p["org"] = org
		delete(item, "org")
	}
	in.params = p
	if item["stdin"] == true {
		if len(args) != 0 || len(item) != 1 {
			return errors.New("--stdin 只接受项目和组织选项，标题和其他字段写进 JSON 数组")
		}
		text, err := readInput(stdin)
		if err != nil {
			return err
		}
		var items []map[string]json.RawMessage
		if err := json.Unmarshal([]byte(text), &items); err != nil || len(items) == 0 {
			return errors.New("标准输入应是非空的 JSON 对象数组，每条至少包含 title")
		}
		for i, it := range items {
			if len(it["title"]) == 0 {
				return fmt.Errorf("第 %d 条缺少 title", i+1)
			}
		}
		p["items"] = items
		return nil
	}
	if len(args) != 1 {
		return errors.New("请给出一个标题，或用 --stdin 传入 JSON 数组")
	}
	if err := checkSchedule(item); err != nil {
		return err
	}
	item["title"] = args[0]
	p["items"] = []map[string]any{item}
	return nil
}
