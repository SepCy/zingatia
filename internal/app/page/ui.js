import { go } from "./bridge.js";
import { text } from "./text.js";

const paths = {
	alert: "M12 3 2 20h20zM12 10v4M12 17v.01",
	agent: "M5 9h14v10H5zM12 9V5M9 13v2M15 13v2M2 13v3M22 13v3",
	back: "M15 5l-7 7 7 7",
	bolt: "M13 2L4 14h7l-1 8 9-12h-7z",
	calendar: "M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2M3 10h18M8 3v4M16 3v4",
	chat: "M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z",
	check: "M4 12l5 5L20 6",
	clock: "M12 7v5l3 2M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0",
	close: "M5 5l14 14M19 5L5 19",
	dash: "M3 3h8v10H3zM13 3h8v6h-8zM13 11h8v10h-8zM3 15h8v6H3z",
	file: "M6 3h8l5 5v13H6zM14 3v5h5",
	folder: "M3 6h6l2 2h10v11H3z",
	flag: "M4 22V3h14l-3 5 3 5H4",
	focus: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0",
	go: "M5 12h14M13 6l6 6-6 6",
	hourglass: "M6 3h12M6 21h12M7 3v3l5 6-5 6v3M17 3v3l-5 6 5 6v3",
	inbox: "M22 12h-6l-2 3h-4l-2-3H2M5.5 5h13L22 12v6a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-6z",
	info: "M12 8v.01M12 11v5M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0",
	lock: "M6 11h12v9H6zM8 11V8a4 4 0 0 1 8 0v3",
	mail: "M3 6h18v12H3zM3 7l9 7 9-7",
	meet: "M22 8l-6 4 6 4zM4 6h10a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2z",
	merge: "M9 6a3 3 0 1 1-6 0 3 3 0 0 1 6 0M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0M21 15a3 3 0 1 1-6 0 3 3 0 0 1 6 0M6 9v6M6 9c0 5 5 6 9 6",
	moon: "M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5z",
	more: "M9 5l7 7-7 7",
	mute: "M18 9a6 6 0 0 0-9.5-4.9M6 9c0 5-2 7-2 7h12M10 20h4M3 3l18 18",
	open: "M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5",
	pipe: "M8 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0M22 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0M8 12h8",
	plus: "M12 5v14M5 12h14",
	poll: "M20 11a8 8 0 1 0-.7 4.5M20 5v6h-6",
	search: "M18 11a7 7 0 1 1-14 0 7 7 0 0 1 14 0M20.5 20.5 16 16",
	stats: "M5 21V11M12 21V4M19 21v-7",
	sun: "M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4",
	undo: "M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3",
	user: "M16 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0M4 21c0-4 3.5-7 8-7s8 3 8 7",
	work: "M4 4h16v16H4zM8 9h8M8 13h8M8 17h5",
};

const svgns = "http://www.w3.org/2000/svg";

// h makes an element. A child that is a text becomes a text node, so text of other people can never become HTML.
export function h(tag, props = {}, ...children) {
	const el = document.createElement(tag);
	for (const [name, value] of Object.entries(props)) {
		if (value === undefined || value === null || value === false) continue;
		if (name.startsWith("on")) el[name] = value;
		// The content policy blocks a style attribute, but not a change of el.style.
		else if (name === "css") Object.assign(el.style, value);
		else el.setAttribute(name === "class" ? "class" : name, value === true ? "" : value);
	}
	el.append(...children.flat(Infinity).filter((c) => c !== null && c !== undefined && c !== false && c !== ""));
	return el;
}

export function icon(name, size = 18, width = 2) {
	const svg = document.createElementNS(svgns, "svg");
	const all = { "aria-hidden": "true", fill: "none", height: size, stroke: "currentColor", "stroke-linecap": "round",
		"stroke-linejoin": "round", "stroke-width": width, viewBox: "0 0 24 24", width: size };
	for (const [key, value] of Object.entries(all)) svg.setAttribute(key, value);
	const path = document.createElementNS(svgns, "path");
	path.setAttribute("d", paths[name]);
	svg.append(path);
	return svg;
}

// ring shows a part of a whole, from 0 to 1.
export function ring(part) {
	const svg = document.createElementNS(svgns, "svg");
	for (const [key, value] of Object.entries({ "aria-hidden": "true", class: "ring", height: 48, viewBox: "0 0 48 48", width: 48 })) svg.setAttribute(key, value);
	for (const [name, share] of [["rest", 1], ["part", part]]) {
		const circle = document.createElementNS(svgns, "circle");
		const all = { class: name, cx: 24, cy: 24, fill: "none", pathLength: 100, r: 20, "stroke-dasharray": `${share * 100} 100`, "stroke-width": 6, transform: "rotate(-90 24 24)" };
		for (const [key, value] of Object.entries(all)) circle.setAttribute(key, value);
		svg.append(circle);
	}
	return svg;
}

export const brand = (size) => h("div", { class: "brand" }, h("img", { alt: "", height: size, src: "logo.svg", width: size }), h("span", { class: "word" }, "zingatia"));

export const initials = (name) => name.split(/[\s@._-]+/).filter((w) => /^[\p{L}\p{N}]/u.test(w)).slice(0, 2).map((w) => [...w][0].toUpperCase()).join("") || "#";

export const chip = (id, name, on, pick) => h("button", { "aria-pressed": String(on), class: "chip", "data-id": id, onclick: pick }, name);

// label shows the project of a piece of work. The user can remove a project that still has work. The tray has no settings.
export const label = (state, id) => {
	const p = state.settings?.projects.find((o) => o.id === id);
	return p && labelOf(p);
};

export const labelOf = (p) => h("span", { class: `label-of c${p.color}` }, h("span", { class: "cut" }, p.name));

export const logo = (source, size = "") => h("span", { "aria-hidden": "true", class: `logo ${size} ${source}` });

// draw replaces the content, and keeps the place of the user: the scroll positions and the element with the focus.
export function draw(root, ...children) {
	const places = new Map([...root.querySelectorAll("[data-keep]")].map((el) => [el.dataset.keep, el.scrollTop]));
	const active = root.contains(document.activeElement) ? document.activeElement.dataset.id : undefined;
	root.replaceChildren(...children.flat(Infinity).filter(Boolean));
	for (const el of root.querySelectorAll("[data-keep]")) el.scrollTop = places.get(el.dataset.keep) ?? 0;
	if (active) root.querySelector(`[data-id="${CSS.escape(active)}"]`)?.focus({ preventScroll: true });
}

export function applyTheme() {
	document.documentElement.dataset.theme = localStorage.getItem("theme") ?? "dark";
}

export function toggleTheme() {
	localStorage.setItem("theme", isLight() ? "dark" : "light");
	applyTheme();
}

export const isLight = () => document.documentElement.dataset.theme === "light";

export const top = (sign, name, id, link, open) => h("div", { class: "top" }, h("span", { class: "accent" }, icon(sign, 19)), h("h2", {}, name), link && h("button", { class: "link", "data-id": id, onclick: open }, link));

// findings shows what the agents of the user found out about an item.
export const findings = (item, on) => (item?.notes ?? []).map((n) => h("div", { class: "finding" }, h("span", { class: "accent" }, icon("agent", 18)),
	h("div", { class: "grow" }, h("b", { class: "small" }, `${n.agent} ${text.added}`), h("span", { class: "quiet small" }, " " + n.age), h("p", {}, n.text)),
	h("button", { "aria-label": `${text.remove}: ${n.text}`, class: "step", "data-id": "drop-note-" + n.id, onclick: () => on.dropNote(n) }, icon("close", 14))));

export const told = (note, undo, id = "undo") => note && h("div", { class: note.wrong ? "told wrong" : "told", role: "status" },
	h("span", { class: "accent" }, icon(note.wrong ? "alert" : "check", 16, 3)), h("span", { class: "grow" }, note.text),
	note.undo && h("button", { class: "plain", "data-id": id, onclick: undo }, text.undo));

// act runs an action in Go and gives the line to show. An error of Go is a text for the user.
export async function act(run, undo) {
	try {
		return { text: await run(), undo };
	} catch (err) {
		return { text: reason(err), wrong: true };
	}
}

// Wails gives the error of Go as JSON text in the message.
function reason(err) {
	const message = String(err?.message ?? err);
	try {
		return JSON.parse(message).message ?? message;
	} catch {
		return message;
	}
}

// preview is one line about the item. The subject of a mail says more than the first words of its text.
export const preview = (item) => {
	if (item.mail) return item.title;
	const last = item.lines.filter((l) => l.name).at(-1) ?? item.lines[0];
	const words = last?.name && last.name !== item.person ? `${last.name}: ${last.text}` : last?.text;
	return item.group === "people" ? (words || item.title) : item.from;
};

const point = /^\s*(?:[-*•–]|(\d{1,3}[.)]))\s+/;

// prose shows the lines of a message as paragraphs and lists. All of it stays text, because other people write it.
export function prose(words) {
	const out = [];
	for (const line of words.split("\n").filter((l) => l.trim())) {
		const mark = line.match(point);
		if (!mark) {
			out.push(h("p", {}, line));
			continue;
		}
		if (out.at(-1)?.tagName !== "UL") out.push(h("ul", {}));
		out.at(-1).append(h("li", {}, h("span", { class: "accent" }, mark[1] ?? "•"), h("span", {}, line.slice(mark[0].length))));
	}
	return out;
}

// quiet and showSender change the level of the sender for all mail that comes from it.
export const quiet = (item) => [() => go.person(item.place, "fyi"), `${item.person} ${text.quietNow}`];
export const showSender = (item) => [() => go.person(item.place, "for_you"), `${item.person} ${text.shownNow}`];

// turn changes a value in steps. A step without a function is not possible now.
export const turn = (id, name, value, [earlier, back], [later, forward]) => h("div", { "aria-label": name, class: "pick turn", role: "group" },
	h("button", { "aria-label": `${name}: ${earlier}`, "data-id": id + "-earlier", disabled: !back, onclick: back }, icon("back", 15, 2.4)),
	h("b", {}, value),
	h("button", { "aria-label": `${name}: ${later}`, "data-id": id + "-later", disabled: !forward, onclick: forward }, icon("more", 15, 2.4)));

export { go };
