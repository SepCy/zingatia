import { closeLater, doNow } from "./actions.js";
import { onChange, showWindow } from "./bridge.js";
import { text } from "./text.js";
import { act, applyTheme, brand, draw, go, h, icon, logo, quiet, told } from "./ui.js";

const listed = 3;
let state, note = null, opened = "";

const root = h("main", { "aria-label": "Zingatia", class: "tray" });
applyTheme();
document.body.append(root);
// The main window changes the theme. Both windows share the storage.
window.addEventListener("storage", applyTheme);
window.addEventListener("focus", () => load());
document.addEventListener("keydown", (ev) => ev.key === "Escape" && closeLater() && render());
onChange(() => load());
load();

async function load(always) {
	try {
		const next = await go.state();
		const same = JSON.stringify(next) === JSON.stringify(state);
		state = next;
		if (!same || always) render();
	} catch (err) {
		draw(root, h("p", { class: "empty" }, String(err?.message ?? err)));
	}
}

function render() {
	const items = state.queue.map((key) => state.items.find((it) => it.key === key));
	const [first, ...rest] = items;
	const waiting = rest.length - listed;
	draw(root,
		h("header", {}, brand(26), h("button", { "aria-pressed": String(state.focus !== ""), class: "tool", "data-id": "focus", onclick: () => run(() => go.focus(state.focus === "")) },
			state.focus ? `${text.stopFocus}, ${state.focus}` : text.focus)),
		h("div", { class: "body", "data-keep": "body" }, told(note, () => run(note.back ?? go.undo)),
			first ? doNow(first, rest[0], state, opened === first.key, {
				done: () => run(() => go.done(first.key), true),
				later: (at) => run(() => go.later(first.key, at), true),
				quiet: async () => {
					const [change, words] = quiet(first);
					await run(async () => (await change(), words), true);
					if (!note.wrong) note.back = async () => (await go.undoChoice(), text.undone);
				},
				redraw: render,
				open: () => run(async () => { await go.open(first.key); opened = first.key; }),
			}) : h("h2", {}, state.items.length || state.checked ? text.allDone : text.noItems),
			rest.length > 0 && h("div", { class: "next" }, rest.slice(0, listed).map((it) =>
				h("button", { class: "row", "data-id": "n-" + it.key, onclick: () => showWindow(it.key) }, logo(it.source, "s"),
					h("b", { class: "grow cut" }, it.task), it.lane === "urgent" && h("span", { class: "hot small" }, text.urgent))))),
		h("footer", {}, h("span", {}, waiting > 0 ? `${waiting} ${text.wait}` : ""), h("button", { class: "plain", "data-id": "window", onclick: () => showWindow("") }, text.openWindow)));
}

async function run(action, undo) {
	const result = await act(action, undo);
	note = result.text ? result : null;
	await load(true);
	return !result.wrong;
}
