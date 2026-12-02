package main

import (
	"errors"

	"github.com/egoist/mygo"
)

// paletteChecks are the checks of smokePalette, each true when it passed.
var paletteChecks = []string{"button", "toggles", "lists", "pinyin", "opensProject", "notes", "opensItem", "command", "backHome"}

// smokePalette checks the command palette: the search in the title bar
// opens it, Ctrl+K opens and closes it; with nothing typed it lists what
// can be done; a project of another organization is found by the first
// letters of its pinyin, and Enter opens it there; an item is found by a
// word of its note alone, with the note's words around it, and Enter
// shows it in its project's queue; > narrows it to what can be done, and
// Enter on 设置 opens 设置; @ and Enter on 个人 go back.
func (a *app) smokePalette(main *mygo.Window) (map[string]any, error) {
	result, err := mygo.EvalAs[map[string]any](main.Page(), `
		const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
		const until = async (check, ms = 5000) => {
			for (let t = 0; t < ms; t += 50) {
				if (await check()) return true;
				await sleep(50);
			}
			return false;
		};
		const key = (k, init = {}) => document.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true, ...init }));
		const input = () => document.querySelector("[cmdk-input]");
		const rows = () => [...document.querySelectorAll("[cmdk-item]")];
		const row = (text) => rows().find((r) => r.textContent.includes(text));
		const picked = () => document.querySelector('[cmdk-item][aria-selected="true"]');
		const type = (text) => {
			if (!input()) throw new Error("palette: no field to type " + text + " in: " + JSON.stringify(out));
			const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
			set.call(input(), text);
			input().dispatchEvent(new Event("input", { bubbles: true }));
		};
		const enter = () => input().dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }));
		const aside = () => document.querySelector("aside");
		const sideRow = (name) => [...aside().querySelectorAll("button")].find((b) => b.textContent.trim().startsWith(name));
		const bar = () => document.querySelector("[data-titlebar]");
		const home = "冒烟测试项目";
		const out = {};

		const personal = (await mygo.call("Atlas.Orgs")).find((o) => o.personal);
		const org = await mygo.call("Atlas.CreateOrg", { name: "冒烟搜索组织", icon: "" });
		const project = await mygo.call("Atlas.CreateProject", "冒烟搜索项目");
		await mygo.call("Atlas.SetProjectOrg", project.id, org.id);
		const item = await mygo.call("Atlas.CreateItem", { projectId: project.id, parentId: 0, moduleId: 0, type: "improve", title: "标题里没有那个词" });
		await mygo.call("Atlas.SetItemNote", item.id, "前面的话 斑马线Zebra 后面的话");

		bar().querySelector('button[aria-label="搜索或跳转"]').click();
		out.button = await until(() => input());
		key("k", { ctrlKey: true });
		const closed = await until(() => !input());
		key("k", { ctrlKey: true });
		// A hidden window takes no focus: that the field has the keyboard is seen in a real window.
		out.toggles = closed && (await until(() => input()));
		out.lists = await until(() => !!row("新建项目") && !!row("使用说明") && !!picked());

		type("myss");
		out.pinyin = await until(() => picked()?.textContent.includes("冒烟搜索项目") && picked()?.textContent.includes("冒烟搜索组织") &&
			!!picked()?.querySelector("mark"));
		enter();
		out.opensProject = await until(() => !input() && bar().textContent.includes("冒烟搜索组织") &&
			sideRow("冒烟搜索项目")?.getAttribute("data-active") === "true");

		key("k", { ctrlKey: true });
		await until(() => input());
		type("zebra");
		out.notes = await until(() => {
			const r = row("标题里没有那个词");
			return !!r && r.textContent.includes("斑马线Zebra") && [...r.querySelectorAll("mark")].some((m) => m.textContent === "Zebra");
		});
		row("标题里没有那个词")?.dispatchEvent(new PointerEvent("pointermove", { bubbles: true }));
		await until(() => picked()?.textContent.includes("标题里没有那个词"));
		enter();
		out.opensItem = await until(() => !input() &&
			(document.querySelector("[data-queue-row][aria-current]")?.textContent ?? "").includes("标题里没有那个词"));

		key("k", { ctrlKey: true });
		await until(() => input());
		type(">设置");
		await until(() => picked()?.textContent.trim() === "设置Ctrl+,");
		const onlyCommands = !row("冒烟搜索项目") && rows().every((r) => !r.textContent.includes("切换到这个组织"));
		enter();
		const settings = () => [...document.querySelectorAll('[role="dialog"]')].find((d) => d.textContent.includes("常规") && d.textContent.includes("数据"));
		out.command = onlyCommands && (await until(() => !input() && !!settings()));
		// Escape goes to the palette while it still fades out: 设置 closes once it is the only dialog.
		await until(() => document.querySelectorAll('[role="dialog"]').length === 1);
		key("Escape");
		await until(() => !document.querySelector('[role="dialog"]'));

		key("k", { ctrlKey: true });
		await until(() => input());
		type("@" + personal.name);
		await until(() => picked()?.textContent.includes(personal.name));
		enter();
		await until(() => !input() && bar().textContent.includes(personal.name));
		sideRow(home)?.click();
		out.backHome = await until(() => sideRow(home)?.getAttribute("data-active") === "true");

		await mygo.call("Atlas.DeleteOrg", org.id);
		await mygo.call("Atlas.DeleteProject", project.id);
		return out;
	`)
	if err != nil {
		return nil, err
	}
	for _, k := range paletteChecks {
		if result[k] != true {
			return result, errors.New("palette: " + k + " failed: " + jsonString(result))
		}
	}
	return result, nil
}
