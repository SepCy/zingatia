import { closeLater } from "./actions.js";
import { onChange, onShow } from "./bridge.js";
import { addDays, aim, calendar, keyOf, startOf } from "./calendar.js";
import { dashboard } from "./dashboard.js";
import { goalDialog, namesDialog, projectDialog, ruleDialog } from "./dialogs.js";
import { inbox, visible } from "./inbox.js";
import { closeMove } from "./move.js";
import { reports } from "./reports.js";
import { rules } from "./rules.js";
import { fresh, setup } from "./setup.js";
import { text } from "./text.js";
import { act, applyTheme, brand, draw, go, h, icon, isLight, labelOf, quiet, showSender, toggleTheme } from "./ui.js";

const ui = { cell: "", chosen: "", day: 0, draft: null, drag: null, lane: "all", list: false, note: null, opened: "", panel: false, page: "dashboard", project: 0, projects: false, query: "", selected: "", setup: null, tool: "", view: "week", week: "" };
// all is what Go gives. state is the part of the project that the user selected.
let all;
let state;
let shown = "";
let openedDigest = "";

const menu = h("nav", { "aria-label": "Zingatia", class: "menu" });
const bar = h("div", { class: "grow" });
const note = h("div");
const page = h("main", { class: "page", "data-keep": "page" });
const input = h("input", { "aria-label": text.search, oninput: search, placeholder: text.search, type: "search" });
const project = h("div", { class: "switcher" });
const header = h("header", { class: "bar" }, project, h("label", { class: "search" }, icon("search"), input), bar);
bar.className = "acts";
// The page draws itself again while the window with the files is open, so this element is not a part of it.
const file = h("input", { accept: ".ics,text/calendar", "aria-label": text.addFile, "data-id": "file", hidden: true, onchange: addFile, type: "file" });

const on = {
	item: (key) => ({
		done: () => finish(key, () => go.done(key)),
		later: (at) => finish(key, () => go.later(key, at)),
		move: (project, alone) => choose(() => go.moveItem(key, project, alone)),
		open: async () => {
			const result = await act(() => go.open(key));
			ui.note = result.wrong ? result : null;
			ui.opened = result.wrong ? "" : key;
			await load(true);
		},
		quiet: () => sender(key, quiet),
		redraw: render,
		showSender: () => sender(key, showSender),
	}),
	// The notification of the digest is about all projects.
	digest: () => {
		ui.project = 0;
		on.lane("fyi");
		page.querySelector(".rows")?.scrollTo(0, 0);
	},
	lane: (lane) => {
		clearSearch();
		put({ lane, list: lane === "fyi", note: null, page: "inbox", selected: "", tool: "" });
	},
	// A narrow window has room for the list or for one item. A wide one shows both.
	list: () => put({ list: true }),
	select: (key) => {
		const it = all.items.find((o) => o.key === key);
		if (ui.project && it?.project !== ui.project) ui.project = 0;
		state = scope();
		if (!visible(state, ui).some((o) => o.key === key) || ui.page !== "inbox") {
			clearSearch();
			Object.assign(ui, { lane: it?.lane === "fyi" ? "fyi" : "all", tool: "" });
		}
		put({ list: false, note: null, page: "inbox", selected: key });
	},
	tool: (tool) => put({ selected: "", tool: ui.tool === tool ? "" : tool }),
	undo: async () => {
		const back = ui.note?.back;
		ui.note = await act(back ? async () => (await back(), text.undone) : go.undo);
		await load(true);
	},
	agentsWrite: (to) => choose(() => go.agentsWrite(to), to ? text.agentsNext : "", () => go.agentsWrite(!to)),
	atLogin: (to) => choose(() => go.atLogin(to), "", () => go.atLogin(!to)),
	age: (age, words) => choose(() => go.age(age), words),
	break: (b, to) => {
		// Go turns the digest on with its usual times, so the undo brings back the times of the user.
		const times = b.id === "digest" && !to ? all.settings.digest : [];
		choose(() => go.break(b.id, to), "", times.length ? async () => { for (const at of times) await go.digestAt(at, true); } : () => go.break(b.id, !to));
	},
	client: (place, to) => choose(() => go.client(place, to)),
	digestAt: (at, to) => choose(() => go.digestAt(at, to), "", () => go.digestAt(at, !to)),
	dropRule: (id) => choose(() => go.dropRule(id), text.ruleGone),
	level: (place, level, words) => choose(() => go.person(place, level), words),
	names: (person) => namesDialog(() => all.settings, person, () => load(true)),
	rule: (rule) => ruleDialog(all.settings, rule, (words) => choose(() => {}, words)),
	toolOn: (tool, to) => choose(() => go.tool(tool.id, to)),
	accept: (b) => plan(() => go.planItem(b.item, startOf(b.day, b.from), b.to - b.from)),
	add: async (timed) => {
		const d = ui.draft;
		if (!d.title.trim()) return document.querySelector("[data-id=task-title]")?.focus();
		const minutes = d.day ? d.to - d.from : d.minutes;
		const start = !timed ? "" : d.day ? startOf(d.day, d.from) : "free";
		await plan(() => go.addTask({ goal: d.goal, meeting: d.meeting, minutes, project: d.project, start, title: d.title }));
	},
	calendar: () => {
		put({ ...weekOf(all.cal.today), chosen: "", draft: null, note: null, page: "calendar" });
		aim(all.cal);
	},
	cell: (cell) => put({ cell }),
	choose: (key) => {
		put({ chosen: ui.chosen === key ? "" : key, draft: null });
		page.querySelector(".card")?.scrollIntoView({ block: "nearest" });
	},
	background: async () => {
		const result = await act(go.runBackground);
		put({ note: result.wrong ? result : null });
		await load(true);
	},
	closeGoals: async () => {
		await act(go.closeGoals);
		await load(true);
	},
	day: (day) => {
		put({ ...weekOf(day, all.cal, "day"), chosen: "", draft: null, note: null, page: "calendar", view: "day" });
		aim(all.cal);
	},
	doneTask: (b) => plan(() => go.doneTask(b.id), "", () => go.notDone(b.id)),
	draft: async (draft) => {
		const free = draft && !draft.day && draft.minutes !== ui.draft?.minutes;
		if (free) draft.when = (await act(() => go.freeTime(draft.minutes))).text;
		put({ chosen: "", draft });
		if (!draft || draft.drawing) return;
		document.querySelector("[data-id=task-title]")?.focus({ preventScroll: true });
		page.querySelector(".card")?.scrollIntoView({ block: "nearest" });
	},
	drag: (drag) => put({ chosen: "", drag, draft: null }),
	dropNote: (n) => choose(() => go.dropNote(n.id, true), text.noteGone, () => go.dropNote(n.id, false)),
	dropTask: (u) => plan(() => go.dropTask(u.id), `${text.remove}: ${u.title}.`),
	goals: async () => {
		const old = all.cal.goals.length ? [] : await go.oldGoals().catch(() => []);
		goalDialog(() => all, old, () => load(true), () => plan(() => {}, text.goalsSaved));
	},
	hours: (hours) => choose(() => go.hours(hours)),
	import: () => file.click(),
	inProject: (b, project) => plan(() => go.taskProject(b.id, project), text.saved, go.undoPlan, true),
	link: (b, goal) => plan(() => go.linkTask(b.id, goal), text.saved, go.undoPlan, true),
	notDone: (b) => plan(() => go.notDone(b.id), text.saved, () => go.doneTask(b.id)),
	panel: () => put({ panel: !ui.panel }),
	plan: (u) => plan(() => (u.id ? go.planTask(u.id) : go.planItem(u.item, "", 0))),
	reports: async () => {
		Object.assign(ui, { cell: "", note: null, page: "reports" });
		await load(true);
	},
	settle: (b, day, from, to) => plan(() => (b.id ? go.moveTask(b.id, startOf(day, from), to - from) : go.planItem(b.item, startOf(day, from), to - from))),
	show: (b) => {
		put({ ...weekOf(b.day), chosen: keyOf(b), draft: null, note: null, page: "calendar" });
		page.querySelector(".block[aria-pressed=true]")?.scrollIntoView({ block: "center" });
		page.querySelector(".card")?.scrollIntoView({ block: "nearest" });
	},
	skip: (b) => plan(() => go.skipItem(b.item), text.skipped),
	step: (n) => {
		if (ui.view === "week") return put({ chosen: "", draft: null, week: addDays(ui.week, n * 7) });
		const day = ui.day + n;
		put({ chosen: "", day: (day + 7) % 7, draft: null, week: addDays(ui.week, day < 0 ? -7 : day > 6 ? 7 : 0) });
	},
	today: () => {
		put({ ...weekOf(all.cal.today), chosen: "", draft: null });
		aim(all.cal);
	},
	undoAgent: async () => {
		ui.note = await act(async () => (await go.undoPlan(), text.undoneAgent));
		await load(true);
	},
	unplan: (b) => plan(() => go.unplan(b.id), text.takenOut),
	view: (view) => put({ chosen: "", draft: null, view }),
	tools: (id) => {
		ui.setup = { ...fresh(1, "rules"), open: id };
		load(true);
	},
	work: (rule, level, words) => choose(() => go.work(rule, level), words),
};

const move = (changes) => {
	Object.assign(ui.setup, { note: null }, changes);
	render();
};
// save keeps the page of the setup, and shows only what went wrong.
const save = async (run) => {
	const result = await act(run);
	ui.setup.note = result.wrong ? result : null;
	await load(true);
	return !result.wrong;
};
const steps = {
	addToAgent: async (id) => move({ note: await act(() => go.addToAgent(id)) }),
	agent: (agent) => move({ agent }),
	atLogin: (to) => save(() => go.atLogin(to)),
	answer: async (words) => {
		delete ui.setup.values.answer;
		await save(() => go.answer(words));
	},
	ask: () => move({ ask: !ui.setup.ask }),
	back: () => move({ open: "", token: false, values: {} }),
	background: () => save(go.runBackground),
	breaks: () => {
		ui.setup = null;
		put({ note: null, page: "rules" });
	},
	changeProjects: async () => {
		if (all.setup.groups.length && !await save(go.suggestProjects)) return;
		projectDialog(() => all.settings, () => load(true));
	},
	close: async () => {
		const page = ui.setup.from || "dashboard";
		// A login that waits for an answer would block the next one.
		if (all.setup.progress.tool) await act(go.stopConnect);
		ui.setup = null;
		Object.assign(ui, { note: null, page });
		await load(true);
	},
	// connect answers only when the tool works, and the setup shows the progress until then.
	connect: async (tool, values) => {
		const own = ui.setup;
		own.note = null;
		const waiting = act(() => go.connect(tool.id, values));
		await load(true);
		const result = await waiting;
		if (ui.setup !== own) return load(true);
		own.note = result.wrong || result.text ? result : null;
		if (!result.wrong) Object.assign(own, { open: "", token: false, values: {} });
		await load(true);
	},
	errors: (rule, level) => save(() => go.work(rule, level)),
	goals: () => on.goals(),
	keepProjects: async () => {
		if (all.setup.groups.length && !await save(go.suggestProjects)) return;
		move({ n: 3 });
	},
	level: (place, level) => save(() => go.person(place, level)),
	open: (tool) => {
		move({ open: tool.id, token: false, values: {} });
		if (tool.oneClick && !tool.connected) steps.connect(tool, {});
	},
	page: async (tool) => {
		const result = await act(() => go.openPage(tool.id, ui.setup.values));
		move({ note: result.wrong ? result : null });
	},
	step: (n) => move({ n }),
	stop: () => save(go.stopConnect),
	token: () => move({ token: true }),
};

applyTheme();
const shell = h("div", { class: "shell" }, menu, h("div", { class: "main" }, header, note, page));
const first = h("div", { class: "first" });
document.body.append(shell, first, file);
document.addEventListener("keydown", keys);
window.addEventListener("focus", see);
onChange(() => load());
// A login, the background program and the first poll change without a write in the store.
setInterval(() => ui.setup && load(), 1000);
onShow((key) => load().then(() => key === "digest" ? on.digest() : key && on.select(key)));
load().then(() => all && location.hash === "#digest" && on.digest());

// load asks Go for the items, and draws only when something changed, so a click never lands on a new element.
async function load(always) {
	try {
		const [next, settings, cal, su, rep] = await Promise.all([go.state(), go.settings(), go.calendar(), !all || ui.setup || all.idle ? go.setup() : null, ui.page === "reports" ? go.reports() : null]);
		// Without the background program no item comes, and the user can leave the setup before it starts.
		const idle = su && su.tools.some((t) => t.connected) && ["missing", "stopped"].includes(su.background) ? su.background : "";
		Object.assign(next, { cal, idle, reports: rep, settings, setup: su });
		if (!all && su.first) ui.setup = fresh(0);
		if (!ui.week) Object.assign(ui, weekOf(cal.today, cal));
		const same = JSON.stringify(next) === JSON.stringify(all);
		all = next;
		// Go reverses only the last change, so an older undo of the user would now reverse the change of the agent.
		if (cal.agentChange && ui.note?.back === go.undoPlan) ui.note = null;
		// A new page in the middle of a pull or of typing would lose the work of the user.
		if (always || !same && !ui.drag && !ui.draft) render();
	} catch (err) {
		draw(page, h("p", { class: "empty" }, String(err?.message ?? err)));
	}
}

function put(changes) {
	Object.assign(ui, changes);
	render();
}

// choose saves a choice of the user. back reverses it when it is not in the store of the choices.
async function choose(run, words, back = go.undoChoice) {
	const result = await act(run);
	ui.note = result.wrong ? result : { back, text: words || text.saved, undo: true };
	await load(true);
}

// sender changes the level of a sender. The item leaves the list, so the next one opens.
async function sender(key, change) {
	const list = visible(state, ui), at = list.findIndex((it) => it.key === key);
	if (ui.page === "inbox") ui.selected = (list[at + 1] ?? list[at - 1])?.key ?? "";
	await choose(...change(all.items.find((it) => it.key === key)));
}

// plan changes the calendar. The answer of Go says what changed, so it can name a goal that moved.
async function plan(run, words, back = go.undoPlan, stay = false) {
	const result = await act(run);
	ui.note = result.wrong ? result : { back, text: words || result.text, undo: true };
	Object.assign(ui, { chosen: stay || result.wrong ? ui.chosen : "", drag: null, draft: result.wrong ? ui.draft : null });
	await load(true);
}

async function addFile() {
	const [chosen] = file.files;
	if (!chosen) return;
	await plan(async () => {
		if (chosen.size > 10e6) throw new Error(text.fileTooBig);
		return go.importCalendar(await chosen.text());
	});
	// The same file gives no event a second time while it is the value.
	file.value = "";
}

// On a free weekend, the week of today is the next one. One day alone is always the day itself.
function weekOf(day, cal = all.cal, view = ui.view) {
	const at = (new Date(day + "T00:00:00Z").getUTCDay() + 6) % 7, week = addDays(day, -at);
	return view === "week" && day === cal.today && cal.week > week ? { day: 0, week: cal.week } : { day: at, week };
}

function newTask() {
	const away = ui.page !== "calendar";
	put({ page: "calendar", note: null });
	if (away) aim(all.cal);
	on.draft({ goal: 0, meeting: false, minutes: 60, project: ui.project, title: "" });
}

function scope() {
	if (!all.settings.projects.some((p) => p.id === ui.project)) ui.project = 0;
	if (!ui.project) return all;
	const items = all.items.filter((it) => it.project === ui.project);
	const goals = all.cal.goals.filter((g) => g.project === ui.project);
	const rep = all.reports && { ...all.reports, arrivals: all.reports.arrivals.filter((a) => a.project === ui.project) };
	return { ...all, cal: { ...all.cal, goals }, items, queue: all.queue.filter((key) => items.some((it) => it.key === key)), reports: rep };
}

function switcher() {
	const list = [{ id: 0, name: text.allProjects }, ...all.settings.projects];
	const count = (id, hot) => all.items.filter((it) => (!id || it.project === id) && (hot ? it.lane === "urgent" : it.lane !== "fyi")).length;
	const toggle = () => put({ projects: !ui.projects });
	const open = () => {
		put({ projects: false });
		projectDialog(() => all.settings, () => load(true));
	};
	return [h("button", { "aria-expanded": String(ui.projects), "aria-label": `${text.project}: ${list.find((p) => p.id === ui.project).name}`, "aria-pressed": String(ui.project > 0), class: "tool", "data-id": "project", onclick: toggle },
		h("span", { class: "accent" }, icon("folder", 17)), h("span", { class: "word cut" }, list.find((p) => p.id === ui.project).name)),
	ui.projects && h("div", { class: "veil", onclick: toggle }),
	ui.projects && h("div", { "aria-label": text.project, class: "drop", role: "group" }, list.map((p) => h("button", { "aria-pressed": String(p.id === ui.project), "data-id": `project-${p.id}`,
		onclick: () => put({ note: null, project: p.id, projects: false, selected: "", tool: "" }) },
	h("span", { class: "grow" }, p.id ? labelOf(p) : h("b", { class: "cut" }, p.name), h("span", { class: "quiet small" }, count(p.id) ? `${count(p.id)} ${text.waits}` : text.nothingWaits)),
	count(p.id, true) > 0 && h("span", { class: "hot small" }, `${count(p.id, true)} ${text.urgent}`))),
	h("button", { class: "link", "data-id": "set-projects", onclick: open }, text.setProjects))];
}

function render() {
	state = scope();
	// load does not draw while a form is open, so a form must not stay open behind another page.
	if (ui.page !== "calendar") ui.draft = ui.drag = null;
	shell.hidden = Boolean(ui.setup);
	draw(first, ui.setup && all.setup && setup(all, ui.setup, steps));
	if (ui.setup) return;
	if (ui.page === "inbox") select();
	const needed = state.queue.length;
	const tab = (id, sign, name, count, open) => h("button", { "aria-current": ui.page === id && "page", "aria-label": name, "data-id": id, onclick: open },
		icon(sign), h("span", { class: "word" }, name), count > 0 && h("span", { class: "count" }, String(count)));
	draw(menu, brand(30),
		h("button", { "aria-label": text.newTask, class: "make", "data-id": "new-task", onclick: newTask }, icon("plus", 16, 2.6), h("span", { class: "word" }, text.newTask)),
		tab("dashboard", "dash", text.dashboard, 0, () => put({ note: null, page: "dashboard" })),
		tab("inbox", "inbox", text.inbox, needed, () => on.lane("all")),
		tab("calendar", "calendar", text.calendar, 0, on.calendar),
		tab("reports", "stats", text.reports, 0, on.reports),
		tab("rules", "file", text.rules, 0, () => put({ note: null, page: "rules" })));
	draw(project, ...switcher());
	draw(bar, checked(),
		h("button", { "aria-label": isLight() ? text.dark : text.light, class: "tool square", "data-id": "theme", onclick: () => (toggleTheme(), render()), title: isLight() ? text.dark : text.light }, icon(isLight() ? "moon" : "sun", 19)),
		h("button", { "aria-pressed": String(state.focus !== ""), class: "tool", "data-id": "focus", onclick: focus }, h("span", { class: "accent" }, icon("focus", 17)), state.focus ? text.stopFocus : text.focus));
	draw(note, state.focus && h("p", { class: "note", role: "status" }, `${text.focusNote} ${state.focus}.`));
	draw(page, ui.page === "inbox" ? inbox(state, ui, on) : ui.page === "reports" ? reports(state, ui, on) : ui.page === "rules" ? rules(all.settings, ui, on) : ui.page === "calendar" ? calendar(state, ui, on) : dashboard(state, ui, on));
}

// select keeps one item open.
function select() {
	const list = visible(state, ui);
	if (!list.some((it) => it.key === ui.selected)) ui.selected = list[0]?.key ?? "";
	see();
}

// see tells Go that the user saw the open item, one time for each item. Behind another window or in the tray, nobody sees it,
// and a seen item gives no notification.
function see() {
	if (ui.setup || ui.page !== "inbox" || !document.hasFocus()) return;
	if (ui.selected && ui.selected !== shown) go.seen(ui.selected).catch(() => {});
	shown = ui.selected;
	if (ui.lane === "fyi" && !ui.query && state.digest.new && state.digest.id !== openedDigest) {
		openedDigest = state.digest.id;
		go.digestOpened(openedDigest).then(() => load(), () => {});
	}
}

function checked() {
	if (state.failing.length) return h("span", { class: "checked hot", title: text.failed }, icon("alert", 15), `${state.failing.join(", ")}: ${text.failed}`);
	if (state.waiting.length) return h("span", { class: "checked", title: text.waitsText }, icon("clock", 15), `${state.waiting.join(", ")} ${state.waiting.length > 1 ? text.askToWait : text.asksToWait}`);
	if (!state.checked) return h("span", { class: "checked hot" }, icon("poll", 15), text.notChecked);
	return h("span", { class: state.stale ? "checked hot" : "checked fresh" }, icon("poll", 15), state.checked === "now" ? "now" : `${state.checked} ago`);
}

// finish goes to the next item of the list, so the user can work through it.
async function finish(key, run) {
	const list = visible(state, ui);
	const at = list.findIndex((it) => it.key === key);
	const result = await act(run, true);
	ui.note = result;
	if (!result.wrong && ui.page === "inbox") ui.selected = (list[at + 1] ?? list[at - 1])?.key ?? "";
	await load(true);
	return !result.wrong;
}

async function focus() {
	const result = await act(() => go.focus(state.focus === ""));
	if (result.wrong) ui.note = result;
	await load(true);
}

function search() {
	put({ note: null, page: "inbox", query: input.value, selected: "" });
}

function clearSearch() {
	input.value = "";
	ui.query = "";
}

function keys(event) {
	if (ui.setup || document.querySelector("dialog")) return;
	if (event.key === "Escape" && (closeMove() || closeLater())) return render();
	if (event.key === "Escape" && ui.projects) return put({ projects: false });
	if (event.key === "Escape" && (ui.chosen || ui.draft)) return put({ chosen: "", draft: null });
	const typing = event.target === input;
	if (event.key === "Escape" && typing) {
		clearSearch();
		input.blur();
		return render();
	}
	if (typing || event.target.tagName === "INPUT" || event.ctrlKey || event.metaKey || event.altKey) return;
	if (event.key === "/") {
		event.preventDefault();
		input.focus();
	}
	if (ui.page === "inbox" && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
		event.preventDefault();
		const list = visible(state, ui);
		const it = list[list.findIndex((o) => o.key === ui.selected) + (event.key === "ArrowDown" ? 1 : -1)];
		if (it) {
			put({ note: null, selected: it.key });
			page.querySelector("[aria-pressed=true].line")?.scrollIntoView({ block: "nearest" });
		}
	}
}
