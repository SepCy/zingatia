import { clock } from "./calendar.js";
import { text } from "./text.js";
import { chip, h, icon, initials, logo, told, turn } from "./ui.js";

export const levels = [["urgent", text.atOnce], ["for_you", text.atBreak], ["fyi", text.inDigest]];
const signs = { "assigned to me": "work", "everything else": "folder", "mail to me": "mail", "mentions me": "chat", "new on production": "bolt",
	"regressed on production": "alert", "review requested": "merge", away: "user", commit: "check", digest: "mail", push: "merge", test: "pipe" };
// The number of a day is the one of Go and of JavaScript: Sunday is 0.
const week = [[1, text.monday], [2, text.tuesday], [3, text.wednesday], [4, text.thursday], [5, text.friday], [6, text.saturday], [0, text.sunday]];
const times = ["09:00", "12:00", "15:00", "17:00"];

export function rules(set, ui, on) {
	return h("div", { class: "dashboard rules" },
		h("div", { class: "date wide" }, h("div", { class: "grow" }, h("h1", {}, text.rulesTitle), h("p", {}, text.rulesText)),
			h("button", { class: "act first", "data-id": "new-rule", onclick: () => on.rule() }, text.makeRule)),
		h("ul", { "aria-label": text.threeChoices, class: "helps" },
			help("bolt", text.atOnce, text.atOnceText, "hot"), help("clock", text.atBreak, text.atBreakText),
			help("mail", text.inDigest, set.digest.length ? `${text.oneList} ${set.digest.join(", ")}.` : text.digestOff)),
		told(ui.note, on.undo),
		h("div", { class: "dash even" },
			h("div", { class: "stack" }, own(set, on), people(set, on), work(set, on)),
			h("div", { class: "stack" }, breaks(set, on), hours(set.hours, on), tools(set, on), agents(set, on), computer(set, on))));
}

const help = (sign, name, words, tone = "accent") => h("li", {}, h("span", { class: tone }, icon(sign, 20)), h("span", {}, h("b", {}, name), h("span", { class: "quiet small" }, words)));

const panel = (name, sign, words, ...rows) => h("section", { "aria-label": name, class: "panel list" },
	h("h2", {}, sign && h("span", { class: "accent" }, icon(sign, 18)), name), h("p", { class: "quiet small" }, words), rows);

const entry = (pic, name, words, ...rest) => h("div", { class: "entry" }, pic, h("span", { class: "grow name" }, h("b", {}, name), words && h("span", { class: "quiet small" }, words)), rest);

const tile = (sign) => h("span", { "aria-hidden": "true", class: "sign" }, icon(sign, 19));

// pick shows some choices in one row, of which one is on.
export const pick = (id, name, options, now, choose) => h("div", { "aria-label": name, class: "pick", role: "group" }, options.map(([value, label]) =>
	h("button", { "aria-label": `${name}: ${label}`, "aria-pressed": String(now === value), "data-id": `${id}-${value}`, onclick: () => now !== value && choose(value, label) }, label)));

export const flip = (id, name, isOn, change) => h("button", { "aria-checked": String(isOn), "aria-label": name, class: "flip", "data-id": id, onclick: () => change(!isOn), role: "switch" }, h("span", {}, h("span", {})));

function own(set, on) {
	return panel(text.myRules, "", text.myRulesText,
		set.own.length ? set.own.map(({ fits, rule, text: words }) => entry(null, words, fits,
			h("button", { "aria-label": `${text.change}: ${words}`, class: "plain", "data-id": `change-${rule.id}`, onclick: () => on.rule(rule) }, text.change),
			h("button", { "aria-label": `${text.remove}: ${words}`, class: "plain", "data-id": `drop-${rule.id}`, onclick: () => on.dropRule(rule.id) }, text.remove)))
			: h("p", { class: "entry quiet" }, text.noRules));
}

function people(set, on) {
	return panel(text.peopleRules, "chat", text.peopleText,
		set.people.length ? set.people.map((p) => {
			const id = `p-${p.spots[0].place.source}-${p.spots[0].place.name}`;
			return entry(h("span", { "aria-hidden": "true", class: "disc" }, initials(p.name)), p.name, waits(p),
				h("button", { "aria-label": `${text.names}: ${p.name}`, class: "logos bare", "data-id": `${id}-names`, onclick: () => on.names(p), title: text.names },
					p.spots.map((s) => logo(s.place.source, "s")), icon("more", 14)),
				pick(id, p.name, levels, p.level, (level, label) => on.level(p.spots[0].place, level, `${p.name}: ${label}.`)));
		}) : h("p", { class: "entry quiet" }, text.noPeople));
}

const waits = (p) => [p.waits ? `${p.waits} ${p.waits === 1 ? text.messageWaits : text.messagesWait}` : text.nothingWaits, p.client && text.client].filter(Boolean).join(". ");

function work(set, on) {
	if (set.rulesFile) return panel(text.workRules, "bolt", `${text.rulesFile} ${set.rulesFile}`,
		set.work.map((w) => entry(tile("work"), w.name, "", h("span", { class: "quiet" }, levels.find(([id]) => id === w.level)[1]))));
	return panel(text.workRules, "bolt", text.workText,
		set.work.map((w) => entry(tile(signs[w.id] ?? "work"), w.name, w.text, pick("w-" + w.id, w.name, levels, w.level, (level, label) => on.work(w.id, level, `${w.name}: ${label}.`)))),
		entry(tile("clock"), text.old, text.oldText, pick("age", text.old, [["", text.days], ["7d", text.week], ["never", text.never]], set.age, (age, label) => on.age(age, `${text.old}: ${label}.`))));
}

function breaks(set, on) {
	const all = [...new Set([...times, ...set.digest])].sort();
	return panel(text.breaks, "clock", text.breaksText,
		set.breaks.map((b) => entry(tile(signs[b.id]), b.name, b.text, flip("b-" + b.id, b.name, b.on, (to) => on.break(b, to)))),
		set.digest.length > 0 && h("div", { class: "entry" }, h("span", { class: "quiet" }, text.digestAt),
			all.map((at) => chip("d-" + at, at, set.digest.includes(at), () => on.digestAt(at, !set.digest.includes(at))))));
}

function hours(now, on) {
	const change = (fields) => on.hours({ days: now.days, end: now.end, start: now.start, ...fields });
	const time = (id, name, minute, low, high, set) => turn(id, name, clock(minute),
		[text.halfEarlier, minute - 30 >= low && (() => set(minute - 30))], [text.halfLater, minute + 30 <= high && (() => set(minute + 30))]);
	const days = (day) => [...now.days.filter((n) => n !== day), ...(now.days.includes(day) ? [] : [day])].sort();
	return panel(text.workHours, "calendar", text.workHoursText,
		entry(tile("clock"), text.dayStarts, "", time("starts", text.dayStarts, now.start, 0, now.end - 60, (start) => change({ start }))),
		entry(tile("moon"), text.dayEnds, "", time("ends", text.dayEnds, now.end, now.start + 60, 1440, (end) => change({ end }))),
		h("div", { "aria-label": text.workDays, class: "entry weekdays", role: "group" }, h("span", { class: "quiet" }, text.workDays),
			week.map(([n, name]) => h("button", { "aria-label": name, "aria-pressed": String(now.days.includes(n)), class: "chip", "data-id": "work-" + n, onclick: () => change({ days: days(n) }) }, name.slice(0, 3)))));
}

function agents(set, on) {
	return panel(text.agents, "agent", text.agentsText,
		entry(tile("agent"), text.agentsWrite, text.agentsWriteText, flip("agents-write", text.agentsWrite, set.agentsWrite, on.agentsWrite)));
}

function computer(set, on) {
	return panel(text.thisComputer, "dash", text.thisComputerText,
		entry(tile("bolt"), text.atLogin, text.atLoginRule, flip("at-login", text.atLogin, set.atLogin, on.atLogin)));
}

function tools(set, on) {
	return panel(text.yourTools, "pipe", text.toolsText, h("button", { class: "act more", "data-id": "connect-tool", onclick: () => on.tools("") }, icon("plus", 16, 2.4), text.connectTool), set.tools.length
		? set.tools.map((t) => entry(h("span", { class: "sign dark" }, logo(t.id)), t.name, t.text, h("button", { "aria-label": `${text.logInAgain}: ${t.name}`, class: "plain", "data-id": `login-${t.id}`, onclick: () => on.tools(t.id) }, text.logInAgain), flip("t-" + t.id, t.name, t.on, (to) => on.toolOn(t, to))))
		: h("p", { class: "entry quiet" }, text.noTools));
}
