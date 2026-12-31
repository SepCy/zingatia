import { buttons } from "./actions.js";
import { clock, dayName } from "./calendar.js";
import { mover, moves } from "./move.js";
import { levels, pick } from "./rules.js";
import { text } from "./text.js";
import { findings, h, icon, initials, label, logo, preview, prose, told } from "./ui.js";

const groups = [["people", text.people, "chat"], ["work", text.work, "work"], ["errors", text.errors, "alert"]];
const lanes = [["all", text.all], ["urgent", text.urgent], ["for_you", text.forYou], ["fyi", text.forInfo]];

// The tab All leaves out the items for information: they do not need the user.
const inLane = (it, lane) => (lane === "all" ? it.lane !== "fyi" : it.lane === lane);

export function visible(state, ui) {
	const words = ui.query.trim().toLowerCase();
	const found = state.items.filter((it) => (words ? matches(it, words) : inLane(it, ui.lane)) && (!ui.tool || it.source === ui.tool));
	return sections(state, ui, found).flatMap((s) => s.items);
}

// sections puts the items of the last digest first, by chat or project, because the list for information is long.
function sections(state, ui, found) {
	const digest = ui.lane !== "fyi" || ui.query.trim() ? [] : digestOf(state).map((g) => ({ ...g, digest: true, items: g.items.filter((it) => found.includes(it)) }));
	const told = new Set(digest.flatMap((g) => g.items));
	return [...digest, ...groups.map(([id, name, sign]) => ({ items: found.filter((it) => it.group === id && !told.has(it)), name, sign }))].filter((s) => s.items.length);
}

// digestOf gives the groups of the digest with their items. The state can be one project only.
export function digestOf(state) {
	const byKey = new Map(state.items.map((it) => [it.key, it]));
	return state.digest.groups.map((g) => ({ items: g.keys.map((key) => byKey.get(key)).filter(Boolean), name: g.name })).filter((g) => g.items.length);
}

const matches = (it, words) => [it.title, it.person, it.from, it.key, ...it.lines.map((l) => `${l.topic ?? ""} ${l.name} ${l.text}`)].join(" ").toLowerCase().includes(words);

export function inbox(state, ui, on) {
	const list = visible(state, ui);
	const item = list.find((it) => it.key === ui.selected);
	const searching = ui.query.trim() !== "";
	const inTabs = state.items.filter((it) => searching ? matches(it, ui.query.trim().toLowerCase()) : inLane(it, ui.lane));
	const tools = [...new Set(inTabs.map((it) => it.source))].sort();
	const next = item && list[list.indexOf(item) + 1];
	const empty = searching || ui.tool ? text.noMatch : text.calm;
	return h("div", { class: item && !ui.list ? "inbox reading" : "inbox" },
		h("section", { "aria-label": text.inbox, class: "rows", "data-keep": "rows" },
			h("div", { class: "filters" },
				h("div", { class: "chips" }, lanes.map(([id, name]) => {
					const n = state.items.filter((it) => inLane(it, id)).length;
					return h("button", { "aria-pressed": String(!searching && ui.lane === id), class: "chip", "data-id": "lane-" + id, onclick: () => on.lane(id) },
						name, h("span", { class: id === "urgent" && n ? "hot" : "" }, String(n)));
				})),
				tools.length > 1 && h("div", { "aria-label": text.tools, class: "chips", role: "group" }, tools.map((t) => {
					const name = state.items.find((it) => it.source === t).tool;
					return h("button", { "aria-label": name, "aria-pressed": String(ui.tool === t), class: "chip pic", "data-id": "tool-" + t, onclick: () => on.tool(t), title: name }, logo(t));
				}))),
			list.length ? rows(state, ui, list, on) : h("p", { class: "empty" }, empty)),
		h("div", { class: "read", "data-keep": "read" }, h("div", {},
			item && h("button", { class: "link tolist", "data-id": "to-list", onclick: on.list }, text.toList),
			told(ui.note, on.undo),
			item ? reading(state, ui, item, next, on) : h("div", { class: "calm" }, h("span", { class: "disc" }, icon("check", 28)), h("h2", {}, empty)))));
}

function rows(state, ui, list, on) {
	const all = sections(state, ui, list), lines = (s) => s.items.map((it) => line(it, state, ui, on));
	const digest = all.filter((s) => s.digest);
	return [digest.length > 0 && h("div", { class: "group" }, h("h2", {}, icon("mail", 16, 2.2), `${text.digestNew}, ${state.digest.at}`), digest.map((s) => [h("h3", { class: "cut" }, s.name), lines(s)])),
		all.filter((s) => !s.digest).map((s) => h("div", { class: "group" }, h("h2", {}, icon(s.sign, 16, 2.2), s.name), lines(s)))];
}

function line(it, state, ui, on) {
	return h("button", { "aria-pressed": String(ui.selected === it.key), class: "line", "data-id": "i-" + it.key, onclick: () => on.select(it.key) },
		disc(it),
		h("span", { class: "grow" }, h("b", { class: "cut" }, it.person || it.title, it.client && h("span", { class: "tag" }, text.client)), h("span", { class: "sub cut" }, preview(it))),
		h("span", { class: "side" }, h("span", { class: it.lane === "urgent" ? "hot small" : "quiet small" }, it.age), label(state, it.project)));
}

function disc(it, big) {
	const kind = big ? "disc big" : "disc";
	if (!it.person) return h("span", { "aria-hidden": "true", class: kind }, logo(it.source, big ? "l" : ""));
	return h("span", { "aria-hidden": "true", class: kind }, initials(it.person), h("span", { class: "badge" }, logo(it.source, "s")));
}

function reading(state, ui, it, next, on) {
	const also = it.person ? state.items.filter((o) => o.person === it.person && o.key !== it.key).slice(0, 5) : [];
	const block = state.cal.blocks.find((b) => b.item === it.key && b.id && !b.done);
	const mail = it.group === "people" && !it.lines.some((l) => l.name);
	return h("section", { "aria-label": it.title, class: "item" },
		h("div", { class: "who" }, disc(it, true),
			h("div", { class: "grow" }, h("h2", {}, it.person || it.title), h("p", {}, `${it.from}, ${it.age}`)),
			mover(state, it, on.item(it.key)),
			it.lane === "urgent" && h("span", { class: "urgent" }, icon("alert", 14, 2.4), text.urgent)),
		moves(state, it, on.item(it.key)),
		mail && h("h2", {}, it.title),
		it.facts.length > 0 && h("div", { class: "facts" }, it.facts.map((f) => h("span", { class: "fact" }, h("span", {}, f.label + ": "), f.value))),
		it.lines.length > 0 && h("div", { class: "bubbles" }, it.lines.map((l, i) => [
			l.topic && l.topic !== it.lines[i - 1]?.topic && h("h3", { class: "topic" }, icon("chat", 15), l.topic),
			bubble(it, l)])),
		findings(it, on),
		h("div", {}, buttons(it, state, { ...on.item(it.key), plan: block ? null : () => on.plan({ item: it.key }) }),
			block && h("p", { class: "hint" }, `${text.planned} ${dayName(block.day)} ${clock(block.from)}. `, h("button", { class: "link", "data-id": "to-calendar", onclick: () => on.show(block) }, text.openCalendar)),
			h("p", { class: "hint cut" }, ui.opened === it.key ? text.opened : next ? `${text.next} ${next.task}` : "")),
		it.place && sender(state, it, on),
		also.length > 0 && h("div", {}, h("h3", {}, `${text.alsoFrom} ${it.person}`), also.map((o) =>
			h("button", { class: "row", "data-id": "a-" + o.key, onclick: () => on.select(o.key) }, logo(o.source),
				h("span", { class: "grow cut" }, o.title), h("span", { class: "quiet small" }, o.age)))));
}

function bubble(it, l) {
	if (it.kind === "error") return h("div", { class: "bubble error" }, l.text);
	const name = l.name !== it.person && l.name;
	return h("div", { class: l.mention ? "bubble mention" : "bubble" }, (name || l.at) && h("div", { class: "by" }, name && h("b", {}, name), l.at && h("small", {}, l.at)), prose(l.text));
}

// sender lets the user decide about the person next to the message.
function sender(state, it, on) {
	const p = state.settings.people.find((o) => o.spots.some((s) => s.place.name === it.place.name && s.place.source === it.place.source));
	return h("div", { class: "sender" }, h("h3", {}, `${text.when} ${it.person} ${text.writes}`), h("div", { class: "acts" },
		pick("sender", it.person, levels, p?.level, (level, label) => on.level(it.place, level, `${it.person}: ${label}.`)),
		h("button", { "aria-checked": String(it.client), class: "box", "data-id": "client", onclick: () => on.client(it.place, !it.client, it.person), role: "checkbox" },
			h("span", { "aria-hidden": "true" }, it.client && icon("check", 14, 3)), text.isClient)));
}
