package main

import (
	"errors"

	"github.com/egoist/mygo"
)

// boardChecks are the checks of smokeBoard, each true when it passed.
var boardChecks = []string{"listsDoing", "choresNotCounted", "todoTab", "pausedStage", "opensItem"}

// smokeBoard checks the items of 全部项目: an item doing in another project
// shows there, under its project; 待办 lists the items to do instead; a
// project put on hold (搁置中) shows under that stage; a click on an item
// opens its project's queue with the item picked.
func (a *app) smokeBoard(main *mygo.Window) (map[string]any, error) {
	result, err := mygo.EvalAs[map[string]any](main.Page(), `
		const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
		const until = async (check, ms = 5000) => {
			for (let t = 0; t < ms; t += 50) {
				if (await check()) return true;
				await sleep(50);
			}
			return false;
		};
		const aside = () => document.querySelector("aside");
		const sideRow = (name) => [...aside().querySelectorAll("button")].find((b) => b.textContent.trim().startsWith(name));
		const other = await mygo.call("Atlas.CreateProject", "冒烟总览项目");
		const doing = await mygo.call("Atlas.CreateItem", { projectId: other.id, parentId: 0, moduleId: 0, type: "bug", title: "总览进行中" });
		await mygo.call("Atlas.SetItemStatus", doing.id, "doing");
		await mygo.call("Atlas.CreateItem", { projectId: other.id, parentId: 0, moduleId: 0, type: "improve", title: "总览待办" });

		const card = () => document.querySelector('[data-board="items"]');
		const tab = (label) => [...(card()?.querySelectorAll('[aria-label="按状态看改进点"] button') ?? [])].find((b) => b.textContent.startsWith(label));
		const listed = (title) => [...(card()?.querySelectorAll("button") ?? [])].some((b) => b.textContent.includes(title));
		const out = {};
		if (!(await until(() => sideRow("全部项目")))) return { error: "no 全部项目 in the sidebar" };
		sideRow("全部项目").click();
		out.listsDoing = await until(() =>
			tab("进行中")?.getAttribute("aria-pressed") === "true" && listed("冒烟总览项目") && listed("总览进行中") && !listed("总览待办"));
		// The header counts the projects, not the chores (杂务).
		const projects = (await mygo.call("Atlas.Projects")).filter((p) => p.orgId === other.orgId && p.kind === "project").length;
		const headerCount = () => [...document.querySelectorAll("h2")].find((h) => h.textContent === "全部项目")?.parentElement.querySelector(".meta-mono")?.textContent;
		out.choresNotCounted = await until(() => headerCount() === String(projects));
		tab("待办").click();
		out.todoTab = await until(() => listed("总览待办") && !listed("总览进行中"));
		await mygo.call("Atlas.SetProjectStage", other.id, "paused");
		const pausedGroup = () => [...document.querySelectorAll("h3")].find((h) => h.textContent.startsWith("搁置中"));
		out.pausedStage = await until(() => pausedGroup()?.textContent.includes("1") &&
			!!document.querySelector('button[aria-pressed] [class*="--paused"], button[aria-pressed][class*="--paused"]'));
		tab("进行中").click();
		await until(() => listed("总览进行中"));
		[...card().querySelectorAll("button")].find((b) => b.textContent.includes("总览进行中")).click();
		out.opensItem = await until(() =>
			sideRow("冒烟总览项目")?.getAttribute("data-active") === "true" &&
			(document.querySelector("[data-queue-row][aria-current]")?.textContent ?? "").includes("总览进行中"));

		// Back to the project the later checks work in.
		sideRow("冒烟测试项目")?.click();
		await until(() => sideRow("冒烟测试项目")?.getAttribute("data-active") === "true");
		await mygo.call("Atlas.DeleteProject", other.id);
		return out;
	`)
	if err != nil {
		return nil, err
	}
	if msg, ok := result["error"].(string); ok {
		return result, errors.New(msg)
	}
	for _, k := range boardChecks {
		if result[k] != true {
			return result, errors.New("board: " + k + " failed: " + jsonString(result))
		}
	}
	return result, nil
}
