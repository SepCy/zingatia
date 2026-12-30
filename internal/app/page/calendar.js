import { mover, moves } from "./move.js";
import { text } from "./text.js";
import { chip, findings, h, icon, label, logo, told } from "./ui.js";

const hourPx = 68;
const wholeDay = 1440;
const names = [text.monday, text.tuesday, text.wednesday, text.thursday, text.friday, text.saturday, text.sunday];
const months = text.months.split(" ");

// A day is a text such as 2027-01-11. UTC keeps the calculation free of clock changes.
const date = (day) => new Date(day + "T00:00:00Z");
export const addDays = (day, n) => new Date(date(day).getTime() + n * 864e5).toISOString().slice(0, 10);
export const clock = (n) => `${String(Math.floor(n / 60)).padStart(2, "0")}:${String(n % 60).padStart(2, "0")}`;
export const startOf = (day, from) => `${day}T${clock(from)}`;
export const dayName = (day) => names[(date(day).getUTCDay() + 6) % 7];
export const keyOf = (b) => (b.id ? `t${b.id}` : `s${b.item}`);
export const signOf = (b) => ({ goal: "flag", meeting: "meet" })[b.kind] ?? "work";
export const hours = (minutes) => (minutes < 60 ? `${minutes} min` : `${minutes / 60} h`);
const keep = (n, low, high) => Math.max(low, Math.min(high, n));
const snap = (n) => Math.round(n / 15) * 15;

// Only tasks of one hour or more are focus time. A suggestion is not in the plan yet.
export const focusOf = (blocks, day) => blocks.filter((b) => b.day === day && b.id && b.kind !== "meeting" && b.to - b.from >= 60).reduce((n, b) => n + b.to - b.from, 0);
export const inHours = (minutes) => `${Math.round(minutes / 6) / 10}`;

const works = (hours, day) => hours.days.includes(date(day).getUTCDay());

// days gives the days on the screen. The week has a Saturday or a Sunday only when the user works then, or has a block there.
export const days = (ui, cal) => (ui.view === "day" ? [addDays(ui.week, ui.day)] : [0, 1, 2, 3, 4, 5, 6].map((n) => addDays(ui.week, n))
	.filter((day, n) => n < 5 || works(cal.hours, day) || cal.blocks.some((b) => b.day === day)));

// aim shows the time now, or the start of the work day when today is not on the screen.
export function aim(cal) {
	const now = document.querySelector(".scroll .nowline"), area = document.querySelector(".scroll");
	if (now) now.scrollIntoView({ block: "center" });
	else if (area) area.scrollTop = Math.max(0, cal.hours.start / 60 - 0.5) * hourPx;
}

export function calendar(state, ui, on) {
	const cal = state.cal, shown = days(ui, cal), first = shown[0], last = shown.at(-1);
	const drag = ui.drag;
	const blocks = cal.blocks.filter((b) => !drag || keyOf(b) !== drag.key).concat(drag?.day ? [{ ...drag.block, ...drag, moving: true }] : []);
	const here = blocks.filter((b) => shown.includes(b.day));
	const view = { ...ui, blocks: here, days: shown, low: 0, projects: state.settings.projects, today: cal.today };
	const noTime = cal.noTime.filter((u) => !ui.project || u.project === ui.project);
	const range = ui.view === "day" ? `${dayName(first)} ${dayText(first)}` : `${Number(first.slice(8))}${first.slice(5, 7) === last.slice(5, 7) ? "" : " " + months[Number(first.slice(5, 7)) - 1]} ${text.to} ${dayText(last)}`;
	const square = (id, sign, name, run) => h("button", { "aria-label": name, class: "step", "data-id": id, onclick: run }, icon(sign, 17, 2.4));
	return h("div", { class: "calendar" },
		h("div", { class: "calbar" },
			h("button", { class: "plain", "data-id": "today", onclick: on.today }, text.today), square("back", "back", text.back, () => on.step(-1)), square("forward", "more", text.forward, () => on.step(1)),
			h("h1", {}, range),
			h("button", { "aria-label": text.addFile, class: "tool", "data-id": "import", onclick: on.import, title: text.addFile }, h("span", { class: "accent" }, icon("meet", 17)), text.addMeetings),
			h("button", { "aria-expanded": String(ui.panel), "aria-pressed": String(ui.panel), class: "tool", "data-id": "no-time", onclick: on.panel }, h("span", { class: "accent" }, icon("inbox", 17)), text.noTime, h("span", { class: "bubblet" }, String(noTime.length))),
			h("button", { class: "tool", "data-id": "goals", onclick: on.goals }, h("span", { class: "accent" }, icon("flag", 17)), text.goals, h("span", { class: "bubblet" }, String(cal.goals.length))),
			h("div", { "aria-label": text.view, class: "pick", role: "group" }, [["day", text.day], ["week", text.workWeek]].map(([id, name]) =>
				h("button", { "aria-pressed": String(ui.view === id), "data-id": "view-" + id, onclick: () => on.view(id) }, name)))),
		ui.note && h("div", { class: "calnote" }, told(ui.note, on.undo)),
		cal.agentChange && h("div", { class: "calnote" }, told({ text: cal.agentChange, undo: true }, on.undoAgent, "undo-agent")),
		h("div", { class: "calbody" },
			h("div", { class: "scroll", "data-keep": "calendar" }, h("div", { class: ui.view === "day" ? "week one" : "week" }, heads(cal, view), grid(state, view, on))),
			ui.draft && !ui.draft.day && form(ui.draft, state, view, on),
			ui.panel && h("aside", { "aria-label": text.noTime, class: "untimed", "data-keep": "untimed" }, h("h2", {}, text.noTime), h("p", { class: "quiet small" }, text.noTimeText),
				noTime.length ? noTime.map((u) => unplanned(u, state, view, on)) : h("p", { class: "quiet" }, text.allHasTime))));
}

const dayText = (day) => `${Number(day.slice(8))} ${months[Number(day.slice(5, 7)) - 1]} ${day.slice(0, 4)}`;

function heads(cal, view) {
	return h("div", { class: "heads" }, h("span"), view.days.map((day) => {
		const focus = focusOf(view.blocks, day);
		return h("div", { class: day === cal.today ? "head today" : "head" }, h("b", {}, String(Number(day.slice(8)))), h("span", {}, dayName(day)),
			focus > 0 && h("span", { class: "quiet small focus" }, `${inHours(focus)} ${text.hoursFocus}`));
	}));
}

function grid(state, view, on) {
	const cal = state.cal, list = Array.from({ length: 24 }, (_, n) => n);
	const lanes = share(view);
	const chosen = view.blocks.find((b) => keyOf(b) === view.chosen && !view.drag);
	return h("div", { class: "grid", css: { height: `${wholeDay / 60 * hourPx}px` }, "data-grid": "" },
		h("div", { class: "hours" }, list.map((n) => h("span", { css: { top: `${n * hourPx + 2}px` } }, String(n)))),
		view.days.map((day) => h("div", { class: day === cal.today ? "col today" : "col", "data-day": day, onpointerdown: (ev) => drawNew(ev, day, gone(cal, day), view, on) },
			free(cal.hours, day).map(([from, to]) => h("span", { class: "off", css: { height: `${(to - from) / 60 * hourPx}px`, top: `${from / 60 * hourPx}px` } })),
			gone(cal, day) > 0 && h("span", { class: "past", css: { height: `${gone(cal, day) / 60 * hourPx}px` } }),
			list.map((n) => h("span", { class: "hour", css: { top: `${n * hourPx}px` } })),
			view.blocks.filter((b) => b.day === day).map((b) => block(b, lanes.get(b), view, on)),
			view.draft?.day === day && h("div", { class: "block task new", css: box(view.draft, [0, 1], view) }, h("b", {}, view.draft.title || text.newTask), h("span", {}, `${clock(view.draft.from)} ${text.to} ${clock(view.draft.to)}`)),
			day === cal.today && h("span", { "aria-hidden": "true", class: "nowline", css: { top: `${cal.minute / 60 * hourPx}px` } }))),
		chosen && card(chosen, state, view, on),
		view.draft?.day && !view.draft.drawing && form(view.draft, state, view, on));
}

// free gives the parts of a day in which the user does not work.
const free = (hours, day) => (works(hours, day) ? [[0, hours.start], [hours.end, wholeDay]] : [[0, wholeDay]]).filter(([from, to]) => to > from);

// gone gives the minutes of a day that are over.
const gone = (cal, day) => (day < cal.today ? wholeDay : day === cal.today ? cal.minute : 0);

// box also draws the dashboard, where the day starts later than at midnight.
export const box = (b, [lane, of], view, px = hourPx) => ({ height: `${(b.to - b.from) / 60 * px - 3}px`, left: `calc(${lane / of * 100}% + 2px)`, top: `${(b.from / 60 - view.low) * px + 1}px`, width: `calc(${100 / of}% - 5px)` });

// share gives blocks at the same time a part of the width.
export function share(view) {
	const out = new Map();
	for (const day of view.days) {
		let run = [], end = 0;
		const close = () => {
			const of = Math.max(0, ...run.map((b) => out.get(b)[0] + 1));
			for (const b of run) out.get(b)[1] = of;
			run = [];
		};
		for (const b of view.blocks.filter((o) => o.day === day).sort((x, y) => x.from - y.from || y.to - x.to)) {
			if (b.from >= end) close();
			let lane = 0;
			while (run.some((o) => out.get(o)[0] === lane && o.to > b.from)) lane++;
			out.set(b, [lane, 1]);
			end = Math.max(run.length ? end : 0, b.to);
			run.push(b);
		}
		close();
	}
	return out;
}

const nameOf = (b, view) => view.projects.find((p) => p.id === b.project)?.name;

// colorOf gives the class for the colour of the project.
export const colorOf = (b, view) => {
	const p = view.projects.find((o) => o.id === b.project);
	return p ? `of-project c${p.color}` : "";
};

export const look = (b) => (b.done ? "done" : b.suggested ? (b.urgent ? "maybe hotblock" : "maybe") : b.kind);

function block(b, lane, view, on) {
	const key = keyOf(b), height = (b.to - b.from) / 60 * hourPx - 3, short = height < 40;
	const faded = view.project && b.project !== view.project;
	const state = b.done ? text.done : b.suggested ? text.suggested : "";
	const keys = (ev) => {
		const by = { ArrowDown: [0, 15], ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -15] }[ev.key];
		if (!by || b.done) return;
		ev.preventDefault();
		const day = addDays(b.day, by[0]), from = keep(b.from + by[1], 0, 1440 - (b.to - b.from));
		if (view.view === "day" ? by[0] === 0 : view.days.includes(day)) on.settle(b, day, from, from + b.to - b.from);
	};
	return h("button", { "aria-label": [b.title, `${clock(b.from)} ${text.to} ${clock(b.to)}`, nameOf(b, view), state].filter(Boolean).join(", "), "aria-pressed": String(view.chosen === key),
		class: `block ${look(b)} ${colorOf(b, view)} ${short ? "short" : ""} ${b.moving ? "moving" : ""} ${faded ? "faded" : ""}`, css: box(b, lane, view), "data-id": key,
		onclick: () => on.choose(key), onkeydown: keys, onpointerdown: (ev) => (b.done ? ev.stopPropagation() : grab(ev, b, view, on)) },
	h("span", { class: "title" }, b.source ? logo(b.source, "s") : icon(b.done ? "check" : signOf(b), 14, 2.4), h("b", { class: short ? "cut" : "" }, b.title), !short && b.done && b.source && icon("check", 14, 3)),
	!short && h("span", { class: "cut" }, b.moving ? `${clock(b.from)} ${text.to} ${clock(b.to)}` : [nameOf(b, view), b.place || (b.kind === "task" && b.goalName) || (nameOf(b, view) && b.kind === "task" ? "" : kindName(b))].filter(Boolean).join(", ")),
	height > 110 && b.note && h("span", { class: "notes" }, b.note),
	!b.done && h("span", { class: "size", onpointerdown: (ev) => stretch(ev, b, view, on) }));
}

const kindName = (b) => ({ goal: text.goalTime, meeting: text.meeting })[b.kind] ?? text.yourTask;

// follow calls move until the user lets go. A small move is still a click. At the edge of the calendar, it scrolls.
function follow(ev, move, end) {
	const { clientX, clientY } = ev;
	let at = ev, moved = false;
	const track = (to) => {
		at = to;
		if (!moved && Math.abs(to.clientX - clientX) + Math.abs(to.clientY - clientY) < 5) return;
		moved = true;
		to.preventDefault();
		move(to);
	};
	const edge = setInterval(() => {
		const area = document.querySelector(".scroll"), r = area?.getBoundingClientRect();
		if (!moved || !area || at.clientX < r.left || at.clientX > r.right) return;
		const before = area.scrollTop;
		// The names of the days cover the top of the calendar.
		area.scrollTop += at.clientY > r.bottom - 30 ? 10 : at.clientY < r.top + 70 ? -10 : 0;
		if (area.scrollTop !== before) move(at);
	}, 30);
	const stop = () => {
		clearInterval(edge);
		for (const [name, run] of all) window.removeEventListener(name, run);
		end(moved);
	};
	const all = [["pointermove", track], ["pointerup", stop], ["pointercancel", stop]];
	for (const [name, run] of all) window.addEventListener(name, run);
}

// spot tells which day and minute are under the pointer. The grid is a new element after each move, so it looks again.
function spot(ev, view) {
	const col = [...document.querySelectorAll("[data-day]")].find((el) => {
		const r = el.getBoundingClientRect();
		return ev.clientX >= r.left && ev.clientX < r.right;
	});
	const area = document.querySelector(".scroll").getBoundingClientRect();
	const top = document.querySelector("[data-grid]").getBoundingClientRect().top;
	return { day: col?.dataset.day, inside: Boolean(col) && ev.clientY > area.top && ev.clientX > area.left && ev.clientX < area.right && ev.clientY < area.bottom, minute: (ev.clientY - top) / hourPx * 60 };
}

function grab(ev, b, view, on) {
	if (ev.button) return;
	ev.stopPropagation();
	const off = spot(ev, view).minute - b.from, length = b.to - b.from;
	let to;
	follow(ev, (move) => {
		const p = spot(move, view), from = keep(snap(p.minute - off), 0, wholeDay - length);
		to = { day: p.day ?? to?.day ?? b.day, from, to: from + length };
		on.drag({ block: b, key: keyOf(b), ...to });
	}, (moved) => moved && on.settle(b, to.day, to.from, to.to));
}

function stretch(ev, b, view, on) {
	if (ev.button) return;
	ev.stopPropagation();
	let to = b.to;
	follow(ev, (move) => {
		to = keep(snap(spot(move, view).minute), b.from + 15, wholeDay);
		on.drag({ block: b, day: b.day, from: b.from, key: keyOf(b), to });
	}, (moved) => moved && on.settle(b, b.day, b.from, to));
}

function drawNew(ev, day, over, view, on) {
	if (ev.button) return;
	const from = keep(Math.floor(spot(ev, view).minute / 30) * 30, 0, wholeDay - 30);
	if (from + 30 <= over) return void ((view.chosen || view.draft) && on.draft(null));
	const draft = { day, from, goal: 0, meeting: false, project: view.project, title: "", to: Math.min(from + 60, wholeDay) };
	follow(ev, (move) => {
		draft.to = keep(snap(spot(move, view).minute), from + 30, wholeDay);
		on.draft({ ...draft, drawing: true });
	}, (moved) => (!moved && (view.chosen || view.draft) ? on.draft(null) : on.draft(draft)));
}

function unplanned(u, state, view, on) {
	const key = keyOf(u);
	const start = (ev) => {
		if (ev.button || ev.target.closest("button")) return;
		let to;
		follow(ev, (move) => {
			const p = spot(move, view), from = keep(snap(p.minute - 15), 0, wholeDay - u.minutes);
			to = p.inside ? { day: p.day, from, to: from + u.minutes } : null;
			on.drag({ block: { ...u, kind: "task" }, key, ...to });
		}, (moved) => moved && (to ? on.settle(u, to.day, to.from, to.to) : on.drag(null)));
	};
	return h("div", { class: view.drag?.key === key ? "untask faded" : "untask", onpointerdown: start },
		u.source ? logo(u.source, "s") : icon("work", 16),
		h("span", { class: "grow" }, h("b", {}, u.title), h("span", { class: u.urgent ? "hot small" : "quiet small" }, [u.urgent && text.urgent, u.late && text.late, u.place, hours(u.minutes)].filter(Boolean).join(", ")), label(state, u.project)),
		h("button", { "aria-label": `${text.plan}: ${u.title}`, class: "plain", "data-id": "plan-" + key, onclick: () => on.plan(u) }, text.plan),
		u.id > 0 && !u.item && h("button", { "aria-label": `${text.remove}: ${u.title}`, class: "step", "data-id": "remove-" + key, onclick: () => on.dropTask(u) }, icon("close", 14)));
}

// beside puts a card next to its day, on the side with more room.
function beside(day, minute, view, width, height) {
	// The column of today is one and a half times as wide.
	const at = view.days.indexOf(day), now = view.days.indexOf(view.today), of = view.days.length;
	const edge = (n) => (n + (now >= 0 && now < n ? 0.5 : 0)) / (of + (now >= 0 ? 0.5 : 0));
	const left = of === 1 ? `calc(100% - ${width + 14}px)` : at < of / 2 ? `calc(52px + (100% - 52px) * ${edge(at + 1)} + 8px)` : `calc(52px + (100% - 52px) * ${edge(at)} - ${width + 8}px)`;
	return { left: `clamp(8px, ${left}, calc(100% - ${width + 8}px))`, top: `${keep(minute / 60 * hourPx, 4, wholeDay / 60 * hourPx - height)}px`, width: `${width}px` };
}

const goalChips = (cal, now, pick) => cal.goals.length > 0 && h("div", { "aria-label": text.forGoal, class: "chips", role: "group" }, h("span", { class: "quiet small" }, text.for), cal.goals.map((g) => chip("goal-" + g.id, g.name, g.id === now, () => pick(g.id === now ? 0 : g.id))));

const projectChips = (state, now, pick) => state.settings.projects.length > 0 && h("div", { "aria-label": text.project, class: "chips", role: "group" }, h("span", { class: "quiet small" }, text.project),
	state.settings.projects.map((p) => chip("in-" + p.id, p.name, p.id === now, () => pick(p.id === now ? 0 : p.id))));

function card(b, state, view, on) {
	const act = (id, name, sign, run, first) => h("button", { class: first ? "act first" : "act", "data-id": id, onclick: run }, icon(sign, 16, 2.4), name);
	const actions = b.suggested ? [act("accept", text.accept, "check", () => on.accept(b), true), act("skip", text.notNow, "close", () => on.skip(b))]
		: b.done ? [act("not-done", text.notDone, "undo", () => on.notDone(b))]
			: b.kind === "meeting" ? [act("take-out", text.remove, "close", () => on.unplan(b))]
				: [act("finish", text.done, "check", () => on.doneTask(b), true), act("take-out", b.kind === "goal" ? text.remove : text.takeOut, "inbox", () => on.unplan(b))];
	const item = b.item && state.items.find((it) => it.key === b.item);
	return h("section", { "aria-label": text.details, class: b.urgent && !b.done ? "card hotcard" : "card", css: beside(b.day, b.from, view, 340, 390), onpointerdown: (ev) => ev.stopPropagation() },
		h("div", { class: "cardtop" }, h("div", { class: "acts" }, h("span", { class: "sign dark" }, b.source ? logo(b.source) : icon(signOf(b), 18)), h("span", { class: "grow quiet small" }, b.place || kindName(b)), !item && label(state, b.project),
			h("span", { class: "tag" }, b.done ? text.done : b.suggested ? text.suggested : b.kind === "meeting" ? text.meeting : text.toDo),
			h("button", { "aria-label": text.close, class: "step", "data-id": "close-card", onclick: () => on.choose(view.chosen) }, icon("close", 15))),
		h("h2", {}, b.title)),
		h("div", { class: "cardbody" }, h("div", { class: "cardtime" }, h("p", { class: "grow" }, h("b", {}, `${dayName(b.day)} ${clock(b.from)} ${text.to} ${clock(b.to)}`), `, ${hours(b.to - b.from)}`), item && mover(state, item, on.item(b.item))),
			item && moves(state, item, on.item(b.item)),
			b.note && h("p", { class: "cardnote" }, b.note),
			item && findings(item, on),
			b.kind === "goal" && h("p", { class: "quiet" }, text.goalTimeText),
			b.kind !== "goal" && b.id > 0 && !b.done && !b.source && projectChips(state, b.project, (project) => on.inProject(b, project)),
			b.kind === "task" && b.id > 0 && !b.done && goalChips(state.cal, b.goal, (goal) => on.link(b, goal)),
			b.done && b.goalName && h("p", { class: "quiet small" }, `${text.for} ${b.goalName}`),
			h("div", { class: "acts" }, actions),
			b.item && h("button", { class: "link", "data-id": "to-inbox", onclick: () => on.select(b.item) }, text.showInInbox)));
}

// fits tells if a task of this project can work for the goal. A goal without a project fits each one.
const fits = (state, goal, project) => [0, project].includes(state.cal.goals.find((g) => g.id === goal)?.project ?? 0);

function form(draft, state, view, on) {
	const timed = Boolean(draft.day), length = timed ? draft.to - draft.from : draft.minutes;
	const input = h("input", { "aria-label": text.whatToDo, "data-id": "task-title", oninput: () => { draft.title = input.value; }, placeholder: text.whatToDo, type: "text" });
	input.value = draft.title;
	input.addEventListener("keydown", (ev) => {
		if (ev.key === "Enter") on.add(true);
		if (ev.key === "Escape") on.draft(null);
	});
	const change = (fields) => on.draft({ ...draft, ...fields });
	const resize = (n) => (timed ? { from: Math.min(draft.from, wholeDay - n), to: Math.min(draft.from, wholeDay - n) + n } : { minutes: n });
	return h("section", { "aria-label": text.newTask, class: "card form", css: timed ? beside(draft.day, draft.from, view, 330, 360) : { left: "60px", top: "66px", width: "330px" }, onpointerdown: (ev) => ev.stopPropagation() },
		h("div", { class: "cardbody" }, h("div", { class: "acts" }, h("h2", { class: "grow" }, draft.meeting ? text.newMeeting : text.newTask), h("button", { "aria-label": text.close, class: "step", "data-id": "close-card", onclick: () => on.draft(null) }, icon("close", 15))),
			input,
			h("div", { "aria-label": text.howLong, class: "chips", role: "group" }, [30, 60, 90, 120].map((n) => chip("length-" + n, hours(n), n === length, () => change(resize(n))))),
			h("p", { class: "small" }, timed ? `${dayName(draft.day)}, ${clock(draft.from)} ${text.to} ${clock(draft.to)}` : draft.when ?? ""),
			timed && h("button", { "aria-checked": String(draft.meeting), class: "box", "data-id": "meeting", onclick: () => change({ goal: 0, meeting: !draft.meeting }), role: "checkbox" }, h("span", { "aria-hidden": "true" }, draft.meeting && icon("check", 14, 3)), text.isMeeting),
			projectChips(state, draft.project, (project) => change({ goal: fits(state, draft.goal, project) ? draft.goal : 0, project })),
			!draft.meeting && goalChips(state.cal, draft.goal, (goal) => change({ goal, project: state.cal.goals.find((g) => g.id === goal)?.project || draft.project })),
			h("div", { class: "acts" }, h("button", { class: "act first", "data-id": "add-task", onclick: () => on.add(true) }, text.add), !draft.meeting && h("button", { class: "act", "data-id": "add-later", onclick: () => on.add(false) }, text.addNoTime))));
}
