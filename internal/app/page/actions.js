import { addDays, clock, dayName, startOf } from "./calendar.js";
import { mover, moves } from "./move.js";
import { text } from "./text.js";
import { h, icon, logo, preview, turn } from "./ui.js";

const half = 30;
const months = text.months.split(" ");
// open is the item for which the user chooses a time. It is not a part of the page, because news draws the page again.
let open = null;

export function doNow(item, next, state, opened, on, goal) {
	const hot = item.lane === "urgent";
	const hint = opened ? text.opened : next ? `${text.next} ${next.task}` : text.last;
	const line = preview(item) === item.task ? item.lines[0]?.text : preview(item);
	const words = item.group === "work" || line === item.from ? "" : line;
	return h("section", { "aria-label": text.now, class: "now" },
		h("div", { class: hot ? "label hot" : "label" }, icon("bolt"), hot ? `${text.now}. ${text.urgent}` : text.now),
		h("h2", {}, item.task),
		words && h("p", { class: "text" }, words),
		h("p", { class: "from small" }, logo(item.source, "s"), h("span", {}, `${item.from}, ${item.age}`), mover(state, item, on)),
		moves(state, item, on),
		goal && h("p", { class: "from small" }, h("span", { class: "accent" }, icon("flag", 15)), h("span", {}, `${text.for} ${goal}`)),
		buttons(item, state, on),
		h("p", { class: "hint cut" }, hint));
}

// buttons shows the actions of one item. The caller decides what comes after them.
export function buttons(item, state, on) {
	const act = (id, name, sign, run, first) => h("button", { class: first ? "act first" : "act", "data-id": id, onclick: run }, icon(sign, 16, 2.4), name);
	return [h("div", { class: "acts" },
		item.open && act("open", item.open, "open", on.open, true),
		act("done", text.done, "check", on.done, !item.open),
		h("button", { "aria-expanded": String(open?.key === item.key), class: "act", "data-id": "later", onclick: () => toggle(item.key, on) }, icon("clock", 16, 2.4), text.hideUntil),
		on.plan && act("plan", text.plan, "calendar", on.plan),
		item.mail && item.lane !== "fyi" && act("quiet", text.notImportant, "mute", on.quiet),
		item.mail && item.lane === "fyi" && act("show-sender", text.alwaysShow, "user", on.showSender)),
		open?.key === item.key && laters(state, on)];
}

// closeLater tells if there was something to close.
export function closeLater() {
	const was = open;
	open = null;
	return was !== null;
}

function toggle(key, on) {
	open = open?.key === key ? null : { key };
	on.redraw();
}

function laters(state, on) {
	const send = async (at) => {
		const was = open;
		open = null;
		if (await on.later(at)) return;
		open = was;
		on.redraw();
	};
	const start = state.later.find((l) => l.id === "tomorrow").at;
	const choose = () => {
		open = { ...open, day: start.slice(0, 10), minute: Number(start.slice(11, 13)) * 60 + Number(start.slice(14)), month: start.slice(0, 8) + "01" };
		on.redraw();
	};
	return h("div", { "aria-label": text.hideUntil, class: "laters", role: "group" },
		h("div", { class: "chips" }, state.later.map((l) => h("button", { class: "chip", "data-id": "later-" + l.id, onclick: () => send(l.id) }, l.name, l.text && h("span", {}, l.text))),
			h("button", { "aria-pressed": String(Boolean(open.day)), class: "chip", "data-id": "later-choose", onclick: choose }, text.chooseDay)),
		open.day && picker(state.today, send, on));
}

function picker(today, send, on) {
	const { day, minute, month } = open, first = (new Date(month + "T00:00:00Z").getUTCDay() + 6) % 7;
	const change = (fields) => {
		open = { ...open, ...fields };
		on.redraw();
	};
	const firstOf = (other) => other.slice(0, 8) + "01";
	const all = Array.from({ length: 31 }, (_, n) => addDays(month, n)).filter((d) => d.startsWith(month.slice(0, 7)));
	return h("div", { class: "picker" },
		h("div", { class: "month" }, h("button", { "aria-label": text.monthBefore, class: "step", "data-id": "month-back", disabled: month <= today, onclick: () => change({ month: firstOf(addDays(month, -1)) }) }, icon("back", 15, 2.4)),
			h("b", {}, `${months[Number(month.slice(5, 7)) - 1]} ${month.slice(0, 4)}`),
			h("button", { "aria-label": text.monthAfter, class: "step", "data-id": "month-next", onclick: () => change({ month: firstOf(addDays(month, 31)) }) }, icon("more", 15, 2.4))),
		h("div", { class: "dates" }, [0, 1, 2, 3, 4, 5, 6].map((n) => h("span", { "aria-hidden": "true", class: "quiet small" }, dayName(addDays("2027-01-11", n)).slice(0, 2))),
			all.map((d, n) => h("button", { "aria-label": `${dayName(d)} ${Number(d.slice(8))}`, "aria-pressed": String(d === day), css: n ? {} : { gridColumnStart: String(first + 1) }, "data-id": "on-" + d, disabled: d < today, onclick: () => change({ day: d }) }, String(Number(d.slice(8)))))),
		h("div", { class: "acts" }, turn("until", text.time, clock(minute), [text.halfEarlier, minute >= half && (() => change({ minute: minute - half }))], [text.halfLater, minute + half < 1440 && (() => change({ minute: minute + half }))]),
			h("button", { class: "act first", "data-id": "later-set", onclick: () => send(startOf(day, minute)) }, text.hideIt)));
}
