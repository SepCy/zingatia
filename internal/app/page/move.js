import { text } from "./text.js";
import { h, icon, label } from "./ui.js";

// open is the item for which the user changes the project. It is not a part of the page, because news draws the page again.
let open = null;

// mover is the label of an open item as a button. The tray has no settings, and a user without projects has nothing to choose.
export function mover(state, item, on) {
	if (!state.settings?.projects.length) return;
	return h("button", { "aria-expanded": String(open?.key === item.key), "aria-label": `${text.project}: ${nameOf(state, item) ?? text.noProject}`, class: "mover", "data-id": "move", onclick: () => toggle(item, on) },
		label(state, item.project) ?? h("span", { class: "cut" }, text.toProject), icon("more", 13, 2.4));
}

export function moves(state, item, on) {
	if (open?.key !== item.key || !state.settings?.projects.length) return;
	const pick = (project) => {
		const { alone } = open;
		open = null;
		on.move(project, alone);
	};
	const scope = (alone, name) => h("button", { "aria-checked": String(open.alone === alone), class: "box", "data-id": alone ? "move-one" : "move-all", onclick: () => {
		open = { ...open, alone };
		on.redraw();
	}, role: "radio" }, h("span", { "aria-hidden": "true" }), h("b", {}, name));
	return h("div", { "aria-label": text.moveTo, class: "moves", role: "group" },
		h("div", { class: "chips" }, h("span", { class: "quiet small" }, text.moveTo), [...state.settings.projects, { id: 0, name: text.noProject }].map((p) =>
			h("button", { "aria-pressed": String(p.id === (nameOf(state, item) ? item.project : 0)), class: "chip", "data-id": "move-" + p.id, onclick: () => pick(p.id) }, p.id ? label(state, p.id) : p.name))),
		item.whole && h("div", { "aria-label": text.for, role: "radiogroup" },
			scope(false, item.mail ? text.allMail : `${text.allOf} ${item.whole}`), scope(true, item.mail ? text.onlyMail : text.onlyItem)));
}

// closeMove tells if there was something to close.
export function closeMove() {
	const was = open;
	open = null;
	return was !== null;
}

function toggle(item, on) {
	open = open?.key === item.key ? null : { alone: item.alone, key: item.key };
	on.redraw();
}

const nameOf = (state, item) => state.settings.projects.find((p) => p.id === item.project)?.name;
