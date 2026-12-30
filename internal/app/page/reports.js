import { addDays, clock, dayName, focusOf, inHours } from "./calendar.js";
import { text } from "./text.js";
import { h, icon, label, logo, preview, told, top } from "./ui.js";

const maxRows = 8, maxOld = 5, maxPeople = 6;

export function reports(state, ui, on) {
	const rep = state.reports;
	return h("div", { class: "dashboard reports" },
		h("div", { class: "date" }, h("h1", {}, text.reportsTitle)),
		told(ui.note, on.undo),
		rep && h("div", { class: "dash" }, hot(state, rep, ui, on), old(state, rep, on)),
		rep && h("div", { class: "dash half" }, people(state, on), focus(state, rep, ui, on)));
}

const count = (n) => (n === 1 ? text.oneItem : `${n} ${text.items}`);

// rowsOf puts the smallest places together, so the table keeps its size. A place with something urgent keeps its row.
function rowsOf(arrivals) {
	const by = Map.groupBy(arrivals, (a) => a.place);
	const rows = [...by].map(([name, list]) => ({ hot: list.filter((a) => a.urgent).length, list, name })).sort((a, b) => b.hot - a.hot || b.list.length - a.list.length || a.name.localeCompare(b.name));
	if (rows.length <= maxRows) return rows;
	return [...rows.slice(0, maxRows - 1), { list: rows.slice(maxRows - 1).flatMap((r) => r.list), name: text.otherPlaces }];
}

function hot(state, rep, ui, on) {
	const today = rep.days.at(-1), rows = rowsOf(rep.arrivals);
	const name = (day) => (day === today ? text.today.toLowerCase() : dayName(day));
	const cells = rows.flatMap((r) => rep.days.map((day) => ({ day, id: `${r.name} ${day}`, items: r.list.filter((a) => a.day === day), row: r.name })));
	const chosen = cells.find((c) => c.id === ui.cell && c.items.length);
	return h("section", { "aria-label": text.hotPoints, class: "panel" }, top("bolt", text.hotPoints), h("p", { class: "quiet small" }, text.hotPointsText),
		!rows.length ? h("p", { class: "quiet" }, text.nothingCame) : [
			h("div", { class: "heat" }, h("span"), rep.days.map((day) => h("span", { class: day === today ? "accent small" : "quiet small" }, day === today ? text.today : dayName(day).slice(0, 3))),
				rows.map((r) => [h("span", { class: "place cut", title: r.name }, r.name), cells.filter((c) => c.row === r.name).map((c) => {
					const n = c.items.length, urgent = c.items.some((a) => a.urgent);
					if (!n) return h("span", { class: "cell l0" });
					return h("button", { "aria-label": `${c.row}, ${name(c.day)}: ${count(n)}${urgent ? ", " + text.urgent : ""}`, "aria-pressed": String(c === chosen), class: `cell l${Math.min(5, n)}`, "data-id": "cell-" + c.id, onclick: () => on.cell(c === chosen ? "" : c.id) },
						String(n), urgent && h("span", { class: "dot" }));
				})])),
			h("p", { class: "legend quiet small" }, h("span", { class: "dot" }), text.hasUrgent),
			chosen ? h("div", { class: "sum" }, h("b", {}, `${chosen.row}, ${name(chosen.day)}: ${count(chosen.items.length)}`),
				chosen.items.slice(0, 5).map((a) => h("div", { class: "entry" }, logo(a.source), h("span", { class: "grow name" }, h("b", {}, a.title), a.urgent && h("span", { class: "hot small" }, text.urgent)), label(state, a.project), next(state, a.key, "cell", a.title, on))),
				chosen.items.length > 5 && h("p", { class: "quiet small" }, `${chosen.items.length - 5} ${text.andMore}`)) : h("p", { class: "quiet small" }, text.selectSquare)]);
}

// next is the button for what the user can still do: go to the time of the item, or give it one.
function next(state, key, id, title, on) {
	const block = state.cal.blocks.find((b) => b.item === key && b.id && !b.done);
	if (block) return h("button", { "aria-label": `${text.openCalendar}: ${title}`, class: "plain", "data-id": `${id}-show-${key}`, onclick: () => on.show(block) }, `${dayName(block.day).slice(0, 3)} ${clock(block.from)}`);
	if (state.items.some((it) => it.key === key)) return h("button", { "aria-label": `${text.plan}: ${title}`, class: "plain", "data-id": `${id}-plan-${key}`, onclick: () => on.plan({ item: key }) }, text.plan);
	return h("span", { class: "quiet small" }, text.notInList);
}

function old(state, rep, on) {
	const list = rep.waits.map((w) => ({ ...w, it: state.items.find((it) => it.key === w.key) })).filter((w) => w.it).slice(0, maxOld);
	const most = Math.max(1, list[0]?.hours ?? 0);
	return h("section", { "aria-label": text.gettingOld, class: "panel" }, top("hourglass", text.gettingOld), h("p", { class: "quiet small" }, text.gettingOldText),
		!list.length ? h("p", { class: "quiet" }, text.nobody) : list.map((w) => h("div", { class: "entry" },
			h("button", { class: "bare grow name", "data-id": "old-" + w.key, onclick: () => on.select(w.key) }, h("b", { class: "cut" }, w.it.task), h("span", { class: "quiet small cut" }, w.it.from),
				h("span", { class: "meter" }, h("span", { css: { width: `${w.hours / most * 100}%` } }))),
			label(state, w.it.project),
			h("b", { class: "small" }, w.hours < 1 ? "< 1 h" : w.hours < 48 ? `${w.hours} h` : `${Math.floor(w.hours / 24)} ${text.daysOld}`), next(state, w.key, "old", w.it.task, on))));
}

function people(state, on) {
	const by = Map.groupBy(state.items.filter((it) => it.person && it.lane !== "fyi"), (it) => it.person);
	const list = [...by].sort((a, b) => b[1].length - a[1].length).slice(0, maxPeople);
	const most = Math.max(1, ...list.map(([, items]) => items.length));
	return h("section", { "aria-label": text.whoWaits, class: "panel" }, top("user", text.whoWaits), h("p", { class: "quiet small" }, text.whoWaitsText),
		!list.length ? h("p", { class: "quiet" }, text.nobody) : list.map(([name, items]) => h("button", { "aria-label": `${name}: ${count(items.length)}`, class: "row person", "data-id": "who-" + name, onclick: () => on.select(items[0].key) },
			h("b", { class: "cut" }, name), h("span", { class: "grow" }, h("span", { class: "meter" }, h("span", { css: { width: `${items.length / most * 100}%` } })), h("span", { class: "sub cut" }, items.map(preview).join(", "))),
			h("b", {}, String(items.length)))));
}

// focus looks back, so on Saturday and Sunday it shows the week that ends, and not the next one as in the calendar.
function focus(state, rep, ui, on) {
	const today = rep.days.at(-1), monday = addDays(today, -((new Date(today + "T00:00:00Z").getUTCDay() + 6) % 7));
	const blocks = state.cal.blocks.filter((b) => !ui.project || b.project === ui.project);
	const week = [0, 1, 2, 3, 4].map((n) => addDays(monday, n)).map((day) => [day, focusOf(blocks, day)]);
	const most = Math.max(60, ...week.map(([, minutes]) => minutes));
	return h("section", { "aria-label": text.yourFocus, class: "panel" }, top("clock", text.yourFocus), h("p", { class: "quiet small" }, text.focusTasks),
		h("div", { class: "columns" }, week.map(([day, minutes]) => h("button", { "aria-label": `${dayName(day)}: ${inHours(minutes)} h`, class: day === today ? "today" : "", "data-id": "focus-" + day, onclick: () => on.day(day) },
			h("b", { class: "small" }, `${inHours(minutes)} h`), h("span", { class: "rod", css: { height: `${Math.max(3, minutes / most * 110)}px` } }), h("span", { class: "quiet small" }, dayName(day).slice(0, 3))))),
		h("p", { class: "small" }, urgentWeek(rep.arrivals.filter((a) => a.urgent && a.day >= monday))));
}

function urgentWeek(list) {
	if (!list.length) return text.noUrgentWeek;
	const from = [...Map.groupBy(list, (a) => a.who)].sort((a, b) => b[1].length - a[1].length);
	const names = from.slice(0, 3).map(([who, items]) => `${items.length} ${text.fromWho} ${who}`);
	const others = from.slice(3).reduce((n, [, items]) => n + items.length, 0);
	if (others) names.push(`${others} ${text.fromOthers}`);
	return `${list.length === 1 ? text.oneUrgentWeek : `${list.length} ${text.manyUrgentWeek}`} ${names.join(", ")}.`;
}
