import { levels } from "./rules.js";
import { text } from "./text.js";
import { act, chip, draw, go, h, icon, labelOf, logo } from "./ui.js";

const samePlace = (a, b) => a.name === b.name && a.source === b.source;

// show opens a window over the page. make draws its title and its content, and gets a function that draws it again.
// A click next to the window closes it only when saved is true, because then the user loses nothing.
function show(name, make, saved = false) {
	const box = h("dialog", { "aria-label": name });
	const close = () => (box.close(), box.remove());
	const redraw = () => {
		const [title, ...content] = make(redraw, close);
		draw(box, h("div", { class: "titlebar" }, title, h("button", { "aria-label": text.close, class: "step", "data-id": "close-window", onclick: close, title: text.close }, icon("close", 17))), content);
	};
	box.addEventListener("keydown", (event) => {
		if (event.key !== "Escape") return;
		event.preventDefault();
		event.stopPropagation();
		close();
	});
	box.addEventListener("pointerdown", (event) => {
		const r = box.getBoundingClientRect();
		const outside = event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom;
		if (saved && event.target === box && outside) close();
	});
	box.addEventListener("close", () => box.remove());
	document.body.append(box);
	redraw();
	box.showModal();
}

const wrong = (note) => note?.wrong && h("p", { class: "hot", role: "alert" }, note.text);

export function ruleDialog(set, old, saved) {
	const rule = { id: 0, person: 0, priority: "for_you", project: 0, source: "", what: "", ...old };
	let shown, note;
	const known = set.people.filter((p) => p.id);
	show(old ? text.changeRule : text.makeRule, (redraw, close) => {
		const change = async (fields) => {
			Object.assign(rule, fields);
			note = await act(async () => { shown = await go.tryRule(rule); });
			redraw();
		};
		if (!shown && !note) change({});
		const ask = (id, title, options, on, choose) => h("div", { "aria-label": title, class: "ask", role: "group" }, h("h3", {}, title),
			h("div", { class: "chips" }, options.map(([value, label]) => chip(`${id}-${value}`, label, on(value), () => change(choose(value))))));
		const what = [["", text.anything], ...known.map((p) => ["person " + p.id, p.name]), ["error", text.anError], ["work", text.workForMe], ["review", text.aReview], ["mention", text.aMention], ["newsletter", text.aNewsletter]];
		return [h("h2", {}, old ? text.changeRule : text.makeRule),
			ask("what", text.whatComes, what, (v) => v === (rule.what === "person" ? "person " + rule.person : rule.what),
				(v) => (v.startsWith("person ") ? { person: Number(v.slice(7)), what: "person" } : { person: 0, what: v })),
			ask("source", text.whichTool, [["", text.anyTool], ...set.tools.map((t) => [t.id, t.name])], (v) => v === rule.source, (source) => ({ source })),
			set.projects.length > 0 && ask("project", text.whichProject, [[0, text.anyProject], ...set.projects.map((p) => [p.id, p.name])], (v) => v === rule.project, (project) => ({ project })),
			ask("level", text.whenTell, levels, (v) => v === rule.priority, (priority) => ({ priority })),
			wrong(note) || h("div", { class: "sum", role: "status" }, h("b", {}, shown?.text ?? ""), h("p", { class: "quiet" }, shown?.fits ?? "")),
			h("div", { class: "acts" },
				h("button", { class: "act first", "data-id": "save-rule", onclick: async () => {
					note = await act(() => go.saveRule(rule));
					if (note.wrong) return redraw();
					close();
					saved(`${text.saved} ${shown?.text ?? ""}`);
				} }, text.saveRule),
				h("button", { class: "act", "data-id": "cancel", onclick: close }, text.cancel))];
	});
}

// The project window saves each choice at once, so a person can leave it at any time.
export function projectDialog(settings, closed) {
	let note, name = "";
	show(text.projects, (redraw, close) => {
		const set = settings();
		const save = async (run) => {
			note = await act(run);
			await closed();
			redraw();
		};
		const add = () => save(async () => {
			await go.addProject(name);
			name = "";
		});
		const input = h("input", { "aria-label": text.projectName, autofocus: true, "data-id": "project-name", oninput: () => { name = input.value; }, placeholder: text.projectName, type: "text" });
		input.value = name;
		input.addEventListener("keydown", (event) => event.key === "Enter" && add());
		const groups = [...set.projects, { id: 0, name: text.noProject }];
		return [h("h2", {}, text.projects), h("p", { class: "quiet" }, text.projectsText),
			set.suggested && h("div", { class: "told" }, h("span", { class: "grow" }, `${text.foundGroups} ${set.suggested}.`),
				h("button", { class: "plain", "data-id": "suggest", onclick: () => save(go.suggestProjects) }, text.addThese)),
			h("div", { class: "ask add" }, input, h("button", { class: "plain", "data-id": "add-project", onclick: add }, text.addProject)),
			wrong(note),
			groups.map((g) => {
				const places = set.places.filter((p) => p.project === g.id);
				return h("section", { "aria-label": g.name, class: "places" },
					h("h3", {}, h("span", { class: "grow" }, g.id ? labelOf(g) : g.name), h("span", { class: "quiet" }, places.length ? String(places.length) : text.emptyGroup),
						g.id > 0 && h("button", { "aria-label": `${text.remove}: ${g.name}`, class: "link", "data-id": `drop-project-${g.id}`, onclick: () => save(() => go.dropProject(g.id)) }, text.remove)),
					places.map((p) => h("div", { class: "entry" }, logo(p.place.source), h("span", { class: "grow name" }, h("b", {}, p.name), h("span", { class: "quiet small" }, p.kind)),
						set.projects.length > 0 && h("div", { "aria-label": p.name, class: "chips", role: "group" }, groups.map((q) => chip(`put-${p.place.source}-${p.place.name}-${q.id}`, q.id ? q.name : text.none, q.id === g.id,
							() => save(() => go.put(p.place, q.id))))))));
			}),
			h("div", { class: "acts" }, h("button", { class: "act first", "data-id": "ready", onclick: close }, text.ready))];
	}, true);
}

export function namesDialog(settings, person, changed) {
	const first = person.spots[0].place;
	let note;
	show(`${text.names}: ${person.name}`, (redraw, close) => {
		const all = settings().people;
		const me = all.find((p) => p.spots.some((s) => samePlace(s.place, first))) ?? person;
		const save = async (run) => {
			note = await act(run);
			await changed();
			redraw();
		};
		const line = (spot, on) => {
			const self = samePlace(spot.place, first);
			return h("div", { class: "entry" }, logo(spot.place.source), h("span", { class: "grow name" }, h("b", {}, spot.name), h("span", { class: "quiet small" }, spot.kind)),
				!self && h("button", { "aria-label": `${on ? text.notSame : text.same}: ${spot.name}`, class: "plain", "data-id": `join-${spot.place.source}-${spot.place.name}`,
					onclick: () => save(() => (on ? go.split(spot.place) : go.join(first, spot.place))) }, on ? text.notSame : text.same));
		};
		return [h("h2", {}, me.name), h("p", { class: "quiet" }, text.namesText), wrong(note),
			me.spots.map((s) => line(s, true)),
			all.length > 1 && h("h3", {}, text.otherPeople),
			all.filter((p) => p !== me).flatMap((p) => p.spots).map((s) => line(s, false)),
			h("div", { class: "acts" }, h("button", { class: "act first", "data-id": "ready", onclick: close }, text.ready))];
	}, true);
}

// goalDialog changes no goal before the user selects Save. Each project has its own goals, and a goal can be without a project.
export function goalDialog(all, old, reload, saved) {
	const first = all().cal.goals;
	const names = {};
	let rows = first.length ? first : old.map((g) => ({ ...g, id: 0 })), note;
	rows = rows.map(({ blocks, id, name, project }) => ({ blocks, id, name, project }));
	show(text.goalsWeek, (redraw, close) => {
		const { cal, settings } = all(), projects = settings.projects;
		const groups = [...projects, { id: 0, name: text.noProject }];
		// The user can remove a project that still has a goal.
		const own = (g) => (projects.some((p) => p.id === g.project) ? g.project : 0);
		const change = (next) => {
			rows = next;
			redraw();
		};
		const typed = (project) => (names[project]?.trim() ? [{ blocks: 1, id: 0, name: names[project].trim(), project }] : []);
		const add = (project) => {
			const next = [...rows, ...typed(project)];
			names[project] = "";
			change(next);
			document.querySelector(`[data-id=goal-name-${project}]`)?.focus();
		};
		const changed = async () => {
			await reload();
			redraw();
		};
		const suggest = async () => {
			note = await act(go.suggestProjects);
			await changed();
		};
		const row = (g) => {
			const at = rows.indexOf(g);
			return h("div", { class: "entry" }, h("span", { class: "grow name" }, h("b", {}, g.name)),
				[[0, text.noHours], [1, "1.5 h"], [2, "3 h"]].map(([n, label]) => chip(`goal-${at}-${n}`, label, g.blocks === n, () => change(rows.map((o) => (o === g ? { ...o, blocks: n } : o))))),
				h("button", { "aria-label": `${text.remove}: ${g.name}`, class: "step", "data-id": `goal-drop-${at}`, onclick: () => change(rows.filter((o) => o !== g)) }, icon("close", 15)));
		};
		const part = (p, n) => {
			const input = h("input", { "aria-label": projects.length ? `${p.name}: ${text.goalName}` : text.goalName, autofocus: n === 0, "data-id": `goal-name-${p.id}`, oninput: () => { names[p.id] = input.value; }, placeholder: text.goalName, type: "text" });
			input.value = names[p.id] ?? "";
			input.addEventListener("keydown", (ev) => ev.key === "Enter" && add(p.id));
			return h("section", { "aria-label": p.name, class: "aims" }, projects.length > 0 && h("h3", {}, p.id ? labelOf(p) : p.name), rows.filter((g) => own(g) === p.id).map(row),
				h("div", { class: "ask add" }, input, h("button", { "aria-label": `${text.add}: ${p.name}`, class: "plain", "data-id": `goal-add-${p.id}`, onclick: () => add(p.id) }, text.add)));
		};
		const open = (id, name) => h("button", { class: projects.length ? "link" : "plain", "data-id": id, onclick: () => projectDialog(() => all().settings, changed) }, name);
		const used = rows.reduce((n, g) => n + g.blocks * 1.5, 0), over = used > cal.room;
		return [h("h2", {}, text.goalsWeek), h("p", { class: "quiet" }, !cal.goals.length && old.length ? text.oldGoals : text.goalsText),
			!projects.length && h("div", { class: "told" }, h("span", { class: "grow" }, h("b", {}, text.goalsProjects), h("span", { class: "quiet small" }, settings.suggested ? ` ${text.foundGroups} ${settings.suggested}.` : ` ${text.goalsProjectsText}`)),
				settings.suggested && h("button", { class: "plain", "data-id": "goal-suggest", onclick: suggest }, text.addThese), open("goal-projects", text.setProjects)),
			groups.map(part),
			projects.length > 0 && open("goal-projects", text.changeProjects),
			h("div", { class: "closing" },
				h("div", { class: "sum", role: "status" }, over ? `${text.goalsNeed} ${used} h, ${text.goalsOnly} ${cal.room}. ${text.goalsRest}` : `${text.goalsUse} ${used} ${text.hoursOf} ${cal.room} ${text.hoursFree}`,
					h("div", { class: over ? "meter hot" : "meter" }, h("span", { css: { width: `${Math.min(100, cal.room ? used / cal.room * 100 : 100)}%` } }))),
				wrong(note),
				h("div", { class: "acts" }, h("button", { class: "act first", "data-id": "save-goals", onclick: async () => {
					// A name that the user typed without Add is a goal too.
					const goals = [...rows.map((g) => ({ ...g, project: own(g) })), ...groups.flatMap((p) => typed(p.id))];
					note = await act(() => go.setGoals(goals, first.map((g) => g.id)));
					if (note.wrong) return redraw();
					close();
					saved();
				} }, text.save), h("button", { class: "act", "data-id": "cancel", onclick: close }, text.cancel), h("span", { class: "quiet small" }, text.goalsChange)))];
	});
}
