import { doNow } from "./actions.js";
import { box, clock, colorOf, days, dayName, focusOf, hours, inHours, keyOf, look, share, signOf } from "./calendar.js";
import { digestOf } from "./inbox.js";
import { text } from "./text.js";
import { h, icon, label, labelOf, logo, preview, ring, told, top } from "./ui.js";

const hourPx = 88;

export function dashboard(state, ui, on) {
	const find = (key) => state.items.find((it) => it.key === key);
	const [first, second] = state.queue.map(find);
	const lane = (name) => state.items.filter((it) => it.lane === name);
	const urgent = lane("urgent"), yours = lane("for_you");
	const people = state.queue.map(find).filter((it) => it.group === "people").slice(0, 5);
	const cal = state.cal, blocks = cal.blocks.filter((b) => !ui.project || b.project === ui.project);
	const today = blocks.filter((b) => b.day === cal.today && b.id && b.kind !== "meeting"), done = today.filter((b) => b.done).length;
	const week = days({ view: "week", week: cal.week }, cal).map((day) => [day, focusOf(blocks, day)]);
	const goal = first && cal.blocks.find((b) => b.item === first.key && b.id && !b.done)?.goalName;
	return h("div", { class: "dashboard" },
		h("div", { class: "date" }, h("h1", {}, state.date), h("p", {}, summary(state, urgent.length, today.length - done))),
		state.idle && h("section", { "aria-label": text.idle, class: "monday" }, h("span", { class: "sign" }, icon("poll", 20)),
			h("div", { class: "grow" }, h("h2", {}, text.idle), h("p", {}, state.idle === "missing" ? text.backgroundMissing : text.backgroundText)),
			state.idle === "stopped" && h("div", { class: "acts" }, h("button", { class: "act first", "data-id": "background", onclick: on.background }, text.backgroundStart))),
		cal.askGoals && h("section", { "aria-label": text.askGoals, class: "monday" }, h("span", { class: "sign" }, icon("flag", 20)),
			h("div", { class: "grow" }, h("h2", {}, text.askGoals), h("p", {}, text.askGoalsText)),
			h("div", { class: "acts" }, h("button", { class: "act first", "data-id": "set-goals", onclick: on.goals }, text.setGoals), h("button", { class: "act", "data-id": "no-goals", onclick: on.closeGoals }, text.notNow))),
		h("section", { "aria-label": text.dashboard, class: "cards" },
			card("alert", text.urgent, urgent.length, tools(urgent), urgent.length ? urgent[0].task : text.noUrgent, () => on.lane("urgent"), urgent.length > 0),
			card("inbox", text.forYou, yours.length, tools(yours), yours.length ? text.canWait : text.nobody, () => on.lane("for_you")),
			card("check", text.tasksToday, today.length ? `${done} ${text.of} ${today.length}` : "0", ring(today.length ? done / today.length : 0), today.length ? text.doneInCalendar : text.noTasksToday, on.calendar),
			card("clock", text.focusWeek, `${inHours(week.reduce((n, [, m]) => n + m, 0))} h`, bars(week, cal.today), text.focusTasks, on.calendar)),
		digestLine(state, on),
		told(ui.note, on.undo),
		h("div", { class: "dash" },
			h("div", { class: "stack" },
				h("div", { class: "panel" }, first
					? doNow(first, second, state, ui.opened === first.key, on.item(first.key), goal)
					: h("h2", {}, text.allDone)),
				yourDay(state, blocks, on)),
			h("div", { class: "stack" }, goals(state, on),
				h("section", { "aria-label": text.messages, class: "panel" },
					top("chat", text.messages, "open-inbox", text.openInbox, () => on.lane("all")),
					people.length ? people.map((it) => h("button", { class: "row", "data-id": "m-" + it.key, onclick: () => on.select(it.key) },
						logo(it.source),
						h("span", { class: "grow" }, h("b", { class: "cut" }, it.person, it.lane === "urgent" && h("span", { class: "hot small" }, " " + text.urgent)),
							h("span", { class: "sub cut" }, preview(it))),
						label(state, it.project), h("span", { class: "quiet small" }, it.age))) : h("p", { class: "quiet" }, text.nobody)),
				h("section", { "aria-label": text.focusTime, class: "panel" }, top("focus", text.focusTime), h("p", { class: "quiet small" }, text.focusHours), bars(week, cal.today, true)))));
}

function summary(state, urgent, left) {
	if (!state.items.length && !state.checked) return text.noItems;
	const items = urgent === 1 ? text.oneUrgentItem : `${urgent} ${text.manyUrgentItems}`, tasks = left === 1 ? text.oneLeft : `${left} ${text.manyLeft}`;
	if (urgent && left) return `${text.youHave} ${items} ${text.and} ${tasks}`;
	if (urgent) return `${text.youHave} ${items}.`;
	return left ? `${text.youHave} ${tasks}` : text.allTasksDone;
}

// digestLine never counts as work. It goes away when the user opened the digest.
function digestLine(state, on) {
	const n = digestOf(state).reduce((sum, g) => sum + g.items.length, 0);
	return state.digest.new && n > 0 && h("button", { class: "digest", "data-id": "digest", onclick: () => on.lane("fyi") }, icon("mail", 17),
		h("span", { class: "grow cut" }, `${text.digest}, ${state.digest.at}: ${n} ${text.digestItems}`), icon("more", 16, 2.2));
}

const tools = (items) => h("span", { class: "logos" }, [...new Set(items.map((it) => it.source))].slice(0, 4).map((t) => h("span", {}, logo(t, "s"))));

function card(sign, name, n, picture, foot, open, hot) {
	return h("button", { class: hot ? "stat hotcard" : "stat", "data-id": "card-" + sign, onclick: open },
		h("span", { class: "head" }, h("span", { class: "tile" }, icon(sign, 21)), h("span", { class: "grow" }, name), icon("more", 16, 2.2)),
		h("span", { class: "mid" }, h("span", { class: "n" }, String(n)), picture),
		h("span", { class: "foot cut" }, foot));
}

function bars(week, today, large) {
	const most = Math.max(60, ...week.map(([, minutes]) => minutes));
	return h("span", { "aria-hidden": large ? undefined : "true", class: large ? "bars large" : "bars" }, week.map(([day, minutes]) => h("span", { class: day === today ? "today" : "" },
		large && h("span", { class: "small" }, `${inHours(minutes)} h`),
		h("span", { class: "rod", css: { height: `${Math.max(3, minutes / most * (large ? 80 : 40))}px` } }),
		large && h("span", { class: "quiet small" }, dayName(day).slice(0, 3)))));
}

function goals(state, on) {
	const list = state.cal.goals, projects = [...state.settings.projects, { id: 0, name: text.noProject }];
	// A goal can have a project that the user removed.
	const of = (g) => (projects.some((p) => p.id === g.project) ? g.project : 0);
	return h("section", { "aria-label": text.goalsWeek, class: "panel goals" }, top("flag", text.goalsWeek, "goals", text.change, on.goals),
		!list.length && h("p", { class: "quiet" }, text.noGoals),
		projects.map((p) => ({ ...p, goals: list.filter((g) => of(g) === p.id) })).filter((p) => p.goals.length).map((p) => h("div", { class: "of" }, h("h3", { class: "quiet small" }, p.id ? labelOf(p) : p.name),
			p.goals.map((g) => h("div", { class: "aim" }, h("b", {}, g.name), h("span", { class: "quiet small" }, g.all ? `${g.done} ${text.of} ${g.all} ${text.doneOf}` : text.noTasks),
				h("div", { class: "meter" }, h("span", { css: { width: `${g.all ? g.done / g.all * 100 : 0}%` } })))))));
}

// yourDay shows the rest of today. The free time between two blocks has its length, so the user sees what still fits.
function yourDay(state, blocks, on) {
	const cal = state.cal;
	const early = Math.min(cal.hours.start, ...blocks.filter((b) => b.day === cal.today).map((b) => b.from));
	const low = Math.floor(Math.max(early, cal.minute) / 60);
	const list = blocks.filter((b) => b.day === cal.today && b.to > low * 60).map((b) => ({ ...b, from: Math.max(b.from, low * 60) })).sort((a, b) => a.from - b.from);
	const high = Math.ceil(Math.max(list.length ? cal.hours.end : 0, ...list.map((b) => b.to)) / 60);
	const lanes = share({ blocks: list, days: [cal.today] }), view = { low, projects: state.settings.projects }, free = [];
	let end = Math.max(cal.minute, low * 60);
	for (const b of [...list, { from: high * 60, to: 0 }]) {
		if (b.from - end >= 30) free.push({ from: end, to: b.from });
		end = Math.max(end, b.to);
	}
	return h("section", { "aria-label": text.yourDay, class: "panel" }, top("calendar", text.yourDay, "open-calendar", text.openCalendar, on.calendar),
		!list.length ? h("p", { class: "quiet" }, text.dayEmpty) : h("div", { class: "today-grid", css: { height: `${(high - low) * hourPx}px` } },
			h("div", { class: "hours" }, Array.from({ length: high - low }, (_, n) => h("span", { css: { top: `${n * hourPx + 2}px` } }, String(low + n)))),
			h("div", { class: "col" }, Array.from({ length: high - low }, (_, n) => h("span", { class: "hour", css: { top: `${n * hourPx}px` } })),
				free.map((f) => h("span", { class: "free small", css: { height: `${(f.to - f.from) / 60 * hourPx}px`, top: `${(f.from / 60 - low) * hourPx}px` } }, `${text.free} ${hours(Math.floor((f.to - f.from) / 15) * 15)}`)),
				list.map((b) => piece(b, lanes.get(b), view, on)),
				cal.minute >= low * 60 && cal.minute <= high * 60 && h("span", { "aria-hidden": "true", class: "nowline", css: { top: `${(cal.minute / 60 - low) * hourPx}px` } }))));
}

function piece(b, lane, view, on) {
	const key = keyOf(b), short = b.to - b.from < 45;
	const button = (name, run) => h("button", { "aria-label": `${name}: ${b.title}`, class: "plain", "data-id": `day-do-${key}`, onclick: run }, name);
	return h("div", { class: `block still ${look(b)} ${colorOf(b, view)} ${short ? "short" : ""}`, css: box(b, lane, view, hourPx) },
		h("button", { class: "open", "data-id": `day-${key}`, onclick: () => on.show(b) },
			h("span", { class: "title" }, b.source ? logo(b.source, "s") : icon(b.done ? "check" : signOf(b), 14, 2.4), h("b", { class: "cut" }, b.title)),
			!short && h("span", { class: "cut" }, `${clock(b.from)} ${text.to} ${clock(b.to)}${b.suggested ? ", " + text.suggested : ""}`)),
		b.suggested ? button(text.accept, () => on.accept(b)) : !b.done && b.kind !== "meeting" && button(text.done, () => on.doneTask(b)));
}
