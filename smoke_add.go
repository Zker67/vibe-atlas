package main

import (
	"errors"

	"github.com/egoist/mygo"
)

// addChecks are the checks of smokeSectionAdd, each true when it passed.
var addChecks = []string{"opened", "savedDoing", "flashSaysStatus", "statusReset", "oneOrgHidden", "orgShown", "orgSwitched", "savedInChores", "orgBack", "orgHiddenAgain", "draftDetails", "draftSaved", "draftFolded"}

// smokeSectionAdd adds items the new ways: the + of the 进行中 section of
// the main window's queue opens quick capture set to 进行中, and what it
// saves starts doing; quick capture leaves the organization out while
// there is only one, shows it once there are two and switches to the other
// with Ctrl+O, an empty one showing its own empty state, and back; Shift+Enter in the field under the queue opens the notes and the
// link, and Ctrl+Enter in the notes saves the item with both. The main
// window must show the queue of a project.
func (a *app) smokeSectionAdd(main, capture *mygo.Window) (map[string]any, error) {
	out := map[string]any{}
	const helpers = `
		const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
		const until = async (check, ms = 5000) => {
			for (let t = 0; t < ms; t += 50) {
				if (await check()) return true;
				await sleep(50);
			}
			return false;
		};
		const setValue = (el, value) => {
			Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(el, value);
			el.dispatchEvent(new Event("input", { bubbles: true }));
		};
		const key = (el, init) => el.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init }));
		const findItem = async (title) => {
			for (const p of await mygo.call("Atlas.Projects")) {
				const item = (await mygo.call("Atlas.Items", p.id)).find((it) => it.title === title);
				if (item) return item;
			}
			return null;
		};
	`
	merge := func(part map[string]any) {
		for k, v := range part {
			out[k] = v
		}
	}

	clicked, err := mygo.EvalAs[map[string]any](main.Page(), helpers+`
		const plus = () => document.querySelector('[data-section-add="doing"]');
		const found = await until(() => plus());
		plus()?.click();
		return { plusShown: found };
	`)
	if err != nil {
		return out, err
	}
	merge(clicked)

	inCapture, err := mygo.EvalAs[map[string]any](capture.Page(), helpers+`
		const r = {};
		r.opened = await until(() => document.querySelector('[data-capture-status="doing"]'));
		const title = document.querySelector("[data-capture-title]");
		setValue(title, "分组加号记下的");
		await sleep(50);
		key(title, { key: "Enter" });
		let item = null;
		await until(async () => (item = await findItem("分组加号记下的")));
		r.savedDoing = !!item && item.status === "doing" && item.startedAt > 0 && item.doneAt === 0;
		r.flashSaysStatus = await until(() => document.body.innerText.includes("· 进行中"));
		// Back to 待办 for what comes after: the chip steps 进行中 → 完成 → 待办.
		for (let i = 0; i < 2; i++) {
			document.querySelector("[data-capture-status]")?.click();
			await sleep(50);
		}
		r.statusReset = await until(() => document.querySelector('[data-capture-status="todo"]'));

		const orgs = await mygo.call("Atlas.Orgs");
		const personal = orgs.find((o) => o.personal);
		const footerHas = (name) => !!document.querySelector("footer")?.textContent.includes(name);
		const option = (name) => [...document.querySelectorAll('[data-capture-picker="组织"] [role="option"]')].find((el) => el.textContent.includes(name));
		// One organization: no organization in the bar, and Ctrl+O opens nothing.
		key(document.querySelector("[data-capture-title]"), { key: "o", code: "KeyO", ctrlKey: true });
		await sleep(150);
		r.oneOrgHidden = orgs.length === 1 && !footerHas(personal.name) && !document.querySelector('[data-capture-picker="组织"]');
		const org = await mygo.call("Atlas.CreateOrg", { name: "冒烟新增组织", icon: "" });
		r.orgShown = await until(() => footerHas(personal.name));
		key(document.querySelector("[data-capture-title]"), { key: "o", code: "KeyO", ctrlKey: true });
		const listed = await until(() => option("冒烟新增组织"));
		option("冒烟新增组织")?.click();
		// A new organization has its chores (杂务) alone: they are the project.
		const titleField = () => document.querySelector("[data-capture-title]");
		r.orgSwitched = listed && (await until(() => titleField() && footerHas("冒烟新增组织") && footerHas("杂务")));
		const theirs = (await mygo.call("Atlas.Projects")).find((p) => p.orgId === org.id && p.kind === "chores");
		if (titleField()) {
			setValue(titleField(), "冒烟杂务记下的");
			await sleep(50);
			key(titleField(), { key: "Enter" });
		}
		let chore = null;
		await until(async () => (chore = (await mygo.call("Atlas.Items", theirs?.id ?? 0)).find((i) => i.title === "冒烟杂务记下的")));
		r.savedInChores = !!theirs && !!chore;
		if (titleField()) key(titleField(), { key: "o", code: "KeyO", ctrlKey: true });
		await until(() => option(personal.name));
		option(personal.name)?.click();
		r.orgBack = await until(() => titleField() && footerHas(personal.name));
		await mygo.call("Atlas.DeleteOrg", org.id);
		r.orgHiddenAgain = await until(() => !footerHas(personal.name));
		if (chore) await mygo.call("Atlas.DeleteItems", [chore.id]);
		return r;
	`)
	if err != nil {
		return out, err
	}
	merge(inCapture)

	drafted, err := mygo.EvalAs[map[string]any](main.Page(), helpers+`
		const r = {};
		const title = document.querySelector('[data-queue-new] input[aria-label="新改进点的标题"]');
		title.focus();
		setValue(title, "新增框写了详情的");
		await sleep(50);
		key(title, { key: "Enter", shiftKey: true });
		const content = () => document.querySelector("[data-queue-new-details] .cm-content");
		r.draftDetails = await until(() => content());
		// A hidden window takes no focus: the note comes in as pasted text.
		const data = new DataTransfer();
		data.setData("text/plain", "冒烟备注");
		content()?.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
		const link = document.querySelector('[data-queue-new-details] input[aria-label="deeplink"]');
		if (link) setValue(link, "https://example.com/queue");
		await sleep(150);
		if (content()) key(content(), { key: "Enter", ctrlKey: true });
		let item = null;
		await until(async () => (item = await findItem("新增框写了详情的")));
		r.draftSaved = !!item && item.note === "冒烟备注" && item.deeplink === "https://example.com/queue" && item.status === "todo";
		r.draftFolded = await until(() => !document.querySelector("[data-queue-new-details]") && title.value === "");
		// The checks after count the items of the project as they were.
		for (const t of ["分组加号记下的", "新增框写了详情的"]) {
			const it = await findItem(t);
			if (it) await mygo.call("Atlas.DeleteItem", it.id);
		}
		return r;
	`)
	if err != nil {
		return out, err
	}
	merge(drafted)

	for _, k := range addChecks {
		if out[k] != true {
			return out, errors.New("section add: " + k + " failed: " + jsonString(out))
		}
	}
	return out, nil
}
