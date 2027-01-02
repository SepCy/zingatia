import { flip, levels, pick } from "./rules.js";
import { text } from "./text.js";
import { brand, chip, h, icon, logo, preview } from "./ui.js";

export const fresh = (n, from = "") => ({ agent: "", ask: false, from, n, note: null, open: "", token: false, values: {} });
const asks = { code: text.codeAsk, password: text.passwordAsk, phone: text.phoneAsk };
const example = {
	urgent: [["telegram", text.examplePerson, text.exampleMessage], ["sentry", text.exampleError, text.exampleErrorText]],
	for_you: [["github", text.exampleReview, text.exampleReviewText], ["slack", text.exampleWait, text.exampleQuestion], ["gitlab", text.exampleIssue, text.exampleIssueText]],
	fyi: [["sentry", text.exampleSmall, text.exampleSmallText]],
};

// setup fills the window until the user is ready. su is its state, and all is what Go gives.
export function setup(all, su, on) {
	const step = [welcome, tools, projects, people, ready][su.n];
	return h("div", { class: "setup", "data-keep": "setup" }, h("div", { class: "sheet" },
		h("header", {}, brand(32), su.n > 0 && su.n < 4 && !su.from && h("ol", { class: "steps" }, [text.tools1, text.tools2, text.tools3].map((name, i) =>
			h("li", { "aria-current": su.n === i + 1 && "step", class: su.n > i ? "on" : "" }, name))),
			su.n > 0 && su.n < 4 && link("setup-home", su.from ? text.backToRules : text.toDashboard, on.close)),
		h("div", { class: su.n ? "two" : "two middle" }, h("section", { class: "left" }, ...step(all, su, on)), view(all, su))));
}

const lead = (title, words) => [h("h1", {}, title), h("p", { class: "lead" }, words)];
const first = (id, name, run, off) => h("button", { class: "act first big", "data-id": id, disabled: off, onclick: run }, name, icon("go", 17, 2.4));
const link = (id, name, run) => h("button", { class: "link", "data-id": id, onclick: run }, name);
const wrong = (note) => note && h("p", { class: note.wrong ? "warn" : "quiet", role: note.wrong ? "alert" : "status" }, note.text);

function welcome(all, su, on) {
	return [h("h1", { class: "huge" }, text.setupTitle), h("p", { class: "lead" }, text.setupText),
		h("div", { class: "acts" }, first("setup-start", text.setUp, () => on.step(1)), link("setup-later", text.later, on.close)),
		h("p", { class: "lock quiet" }, icon("lock", 15), text.setupLock)];
}

function tools(all, su, on) {
	const tool = all.setup.tools.find((t) => t.id === su.open);
	if (tool) return guide(all, su, on, tool);
	const linked = all.setup.tools.filter((t) => t.connected).length;
	const count = linked === 0 ? text.connectOne : `${linked === 1 ? text.oneTool : `${linked} ${text.toolsConnected}`} ${text.addToolLater}`;
	return [...lead(text.connectTitle, text.connectText),
		h("div", { class: "tiles" }, all.setup.tools.map((t) => h("button", { class: t.connected ? "tile on" : "tile", "data-id": `tool-${t.id}`, onclick: () => on.open(t) },
			logo(t.id, "l"), h("span", { class: "grow" }, h("b", {}, t.name), h("span", { class: "small quiet" }, t.connected ? text.connected : t.oneClick ? text.oneClick : `${t.steps.length} ${text.steps}`)),
			t.connected && h("span", { class: "accent" }, icon("check", 18, 2.6))))),
		linked > 0 && background(all.setup.background, on),
		wrong(su.note),
		h("div", { class: "acts" }, su.from ? first("setup-ready", text.ready, on.close) : first("setup-next", text.continue, () => on.step(2), linked === 0),
			link("setup-back", text.back, su.from ? on.close : () => on.step(0)), h("span", { class: "quiet" }, count))];
}

function background(now, on) {
	if (now === "runs") return null;
	return h("div", { class: "told" }, h("span", { class: "accent" }, icon("poll", 18)), h("span", { class: "grow" }, { elsewhere: text.backgroundElsewhere, missing: text.backgroundMissing, stopped: text.backgroundText }[now]),
		now === "stopped" && h("button", { class: "plain", "data-id": "background", onclick: on.background }, text.backgroundStart));
}

function guide(all, su, on, tool) {
	const now = all.setup.progress, busy = now.tool === tool.id;
	const head = [logo(tool.id, "xl"), h("h1", {}, `${text.connectIt} ${tool.name}`)];
	const other = link("setup-other", text.otherTool, on.back);
	if (busy) return [...head, ...running(now, su, on)];
	if (tool.oneClick && !su.token) {
		return [...head, h("p", { class: "lead" }, tool.connected ? text.connected : text.browserText), wrong(su.note),
			h("div", { class: "acts" }, first("setup-connect", tool.connected ? text.logInAgain : su.note ? text.tryAgain : text.connectIt, () => on.connect(tool, {})), link("setup-token", text.useToken, on.token), other)];
	}
	return [...head, h("p", { class: "lead" }, tool.why),
		h("ol", { class: "guide" }, tool.steps.map((s) => h("li", {}, s))),
		tool.warning && h("p", { class: "warn" }, icon("alert", 17), h("span", {}, tool.warning)),
		h("form", { onsubmit: (event) => (event.preventDefault(), on.connect(tool, Object.fromEntries(tool.fields.map((f) => [f.key, su.values[f.key] ?? ""])))) },
			h("button", { class: "act", "data-id": "setup-page", onclick: () => on.page(tool), type: "button" }, icon("open", 16), `${text.openIt} ${tool.name}`),
			tool.fields.map((f) => field(f, su, tool.connected)),
			wrong(su.note),
			h("div", { class: "acts" }, h("button", { class: "act first big", "data-id": "setup-connect", type: "submit" }, text.connectIt, icon("go", 17, 2.4)), other))];
}

function field(f, su, connected) {
	const input = h("input", { autocomplete: "off", "data-id": `field-${f.key}`, oninput: () => { su.values[f.key] = input.value; }, placeholder: connected && text.keepOld, spellcheck: "false", type: f.secret ? "password" : "text" });
	input.value = su.values[f.key] ?? "";
	return h("label", { class: "field" }, h("span", {}, f.label, (f.optional || f.company) && h("span", { class: "quiet" }, ` (${text.optional})`)), input);
}

function running(now, su, on) {
	const stop = h("button", { class: "act", "data-id": "setup-stop", onclick: on.stop }, text.stop);
	if (now.step === "question") {
		const input = h("input", { autocomplete: "off", autofocus: true, "data-id": `ask-${now.question}`, oninput: () => { su.values.answer = input.value; }, type: now.question === "password" ? "password" : "text" });
		input.value = su.values.answer ?? "";
		return [h("form", { onsubmit: (event) => (event.preventDefault(), on.answer(input.value)) }, h("label", { class: "field" }, asks[now.question], input),
			now.again && h("p", { class: "warn" }, text.phoneAgain),
			h("div", { class: "acts" }, h("button", { class: "act first big", "data-id": "setup-answer", type: "submit" }, text.continue, icon("go", 17, 2.4)), stop))];
	}
	return [h("p", { class: "lead", role: "status" }, now.step === "browser" ? text.browserText : text.readingTool),
		now.code && h("p", {}, text.browserCode), now.code && h("p", { class: "code" }, now.code),
		now.page && h("p", { class: "quiet small" }, text.browserPage), now.page && h("p", { class: "address small" }, now.page),
		h("div", { class: "acts" }, stop)];
}

const spots = (places) => h("div", { class: "chips" }, places.slice(0, 12).map((p) => h("span", { class: "spot" }, logo(p.place.source, "s"), h("span", { class: "cut" }, p.name))),
	places.length > 12 && h("span", { class: "quiet small" }, `+${places.length - 12} ${text.andMore}`));

// groupsOf gives the projects of the user, or the groups that Zingatia proposes.
function groupsOf(all) {
	const places = all.settings.places, own = all.settings.projects.map((p) => ({ name: p.name, places: places.filter((q) => q.project === p.id) }));
	const groups = own.length ? own : all.setup.groups;
	const same = (a, b) => a.place.name === b.place.name && a.place.source === b.place.source;
	return [groups, places.filter((p) => !groups.some((g) => g.places.some((q) => same(p, q))))];
}

function projects(all, su, on) {
	const [groups, rest] = groupsOf(all);
	const box = (name, places) => h("section", { "aria-label": name, class: "bundle" }, h("h2", {}, name), spots(places));
	return [...lead(text.areProjects, groups.length ? text.areProjectsText : text.groupNone),
		groups.map((g) => box(g.name, g.places)), rest.length > 0 && box(text.noProject, rest), wrong(su.note),
		h("div", { class: "acts" }, first("setup-next", groups.length ? text.yesContinue : text.continue, on.keepProjects),
			h("button", { class: "act big", "data-id": "setup-projects", onclick: on.changeProjects }, text.changeThem), link("setup-back", text.back, () => on.step(1)))];
}

function people(all, su, on) {
	const two = levels.slice(0, 2), set = all.settings, back = set.work.find((w) => w.id === "regressed on production");
	const row = (pic, name, words, control) => h("div", { class: "entry" }, pic, h("span", { class: "grow name" }, h("b", { class: "cut" }, name), words && h("span", { class: "quiet small cut" }, words)), control);
	const known = set.people.slice(0, 6).map((p) => {
		const place = p.spots[0].place, it = all.items.find((o) => o.place?.name === place.name && o.place.source === place.source);
		return row(logo(place.source), p.name, it ? preview(it) : p.spots[0].kind, pick(`s-${place.source}-${place.name}`, p.name, two, p.level, (level) => on.level(place, level)));
	});
	const errors = back && !set.rulesFile && set.tools.some((t) => t.id === "sentry") && row(logo("sentry"), text.errorsBack, text.errorsBackText, pick("s-errors", text.errorsBack, two, back.level, (level) => on.errors(back.id, level)));
	return [...lead(text.whoInterrupts, text.whoInterruptsText), known.length ? known : h("p", { class: "quiet" }, text.noPeopleYet), errors, wrong(su.note),
		h("div", { class: "acts" }, first("setup-next", text.finish, () => on.step(4)), link("setup-back", text.back, () => on.step(2)))];
}

function ready(all, su, on) {
	const count = (lane) => all.items.filter((it) => it.lane === lane).length, now = count("urgent"), rest = count("for_you");
	const row = (sign, name, words, button) => h("div", { class: "entry" }, h("span", { class: "accent" }, icon(sign, 20)), h("span", { class: "grow name" }, h("b", {}, name), h("span", { class: "quiet small" }, words)), button);
	const breaks = all.settings.breaks.filter((b) => b.on).map((b) => b.name).join(", ");
	return [h("span", { class: "tick" }, icon("check", 24, 3)),
		...lead(now === 0 ? `${text.noUrgent}.` : now === 1 ? text.oneNeedsNow : `${now} ${text.needNow}`, rest === 0 ? text.tellsYou : rest === 1 ? text.oneMoreWaits : `${rest} ${text.moreWait}`),
		row("bolt", text.atLoginAsk, text.atLoginText, flip("setup-login", text.atLogin, all.settings.atLogin, on.atLogin)), wrong(!su.ask && su.note),
		h("div", { class: "acts" }, first("setup-finish", text.openDashboard, on.close)),
		h("h2", { class: "quiet" }, text.ifYouWant),
		row("flag", text.setWeekGoals, text.goalsText, h("button", { class: "act", "data-id": "setup-goals", onclick: on.goals }, text.setGoals)),
		row("clock", text.breaks, breaks || text.breaksText, h("button", { class: "act", "data-id": "setup-breaks", onclick: on.breaks }, text.change)),
		row("agent", text.agentTitle, text.agentText, h("button", { "aria-expanded": String(su.ask), class: "act", "data-id": "setup-agents", onclick: on.ask }, su.ask ? text.close : text.showMe)),
		su.ask && agents(all.setup.agents, su, on)];
}

function agents(list, su, on) {
	const agent = list.find((a) => a.id === su.agent) ?? list[0];
	return h("div", { class: "talk" }, h("p", { class: "quiet small" }, text.agentExample), h("p", { class: "me" }, text.agentQuestion), h("p", { class: "it" }, text.agentReply),
		h("p", { class: "quiet" }, text.agentPrivate),
		agent ? [h("div", { "aria-label": text.agentTitle, class: "chips", role: "group" }, list.map((a) => chip(`agent-${a.id}`, a.name, a.id === agent.id, () => on.agent(a.id)))),
			h("p", { class: "small" }, text.agentCommand), h("p", { class: "address small" }, agent.command),
			h("div", { class: "acts" }, h("button", { class: "act", "data-id": "agent-add", onclick: () => on.addToAgent(agent.id) }, text.addToAgent)),
			su.note && [wrong(su.note), !su.note.wrong && h("p", {}, text.agentAsk)]] : h("p", {}, text.noAgent));
}

function view(all, su) {
	const card = (source, title, words, hot) => h("li", { class: hot ? "hotcard" : "" }, logo(source, "s"), h("span", { class: "grow" }, h("b", { class: "cut" }, title), h("span", { class: "small quiet cut" }, words)));
	const lane = (name, rows, max, hot) => rows.length > 0 && h("section", { "aria-label": name }, h("h3", { class: hot ? "hot" : "" }, h("span", { class: "grow" }, name), String(rows.length)),
		h("ul", {}, rows.slice(0, max).map(([source, title, words]) => card(source, title, words, hot))), rows.length > max && h("p", { class: "small quiet" }, `+${rows.length - max} ${text.andMore}`));
	const frame = (name, note, ...rest) => h("aside", { "aria-label": name, class: "yours" }, h("div", { class: "top" }, h("h2", {}, name), h("span", { class: "small quiet" }, note)), rest);
	const lanes = (rows) => [lane(text.interrupts, rows.urgent, 3, true), lane(text.waitsForBreak, rows.for_you, 3), lane(text.inDigest, rows.fyi, 2)];
	if (su.n === 0) return frame(text.yourList, text.example, lanes(example));
	const line = (it) => (it.group === "people" ? [it.source, it.person || it.from, preview(it)] : [it.source, it.title, it.from]);
	const count = all.items.length === 0 ? "" : all.items.length === 1 ? text.oneItem : `${all.items.length} ${text.items}`;
	const linked = all.setup.tools.filter((t) => t.connected), runs = all.setup.background === "runs";
	const reading = runs && linked.some((t) => t.state === "reading"), failed = linked.filter((t) => t.state === "failed").map((t) => t.name).join(", ");
	const state = [reading && h("p", { class: "quiet small", role: "status" }, text.readingNow), failed && h("p", { class: "warn small" }, `${text.notReading} ${failed}.`)];
	if (all.items.length === 0) return frame(text.yourList, "", h("div", { "aria-hidden": "true", class: "ghosts" }, h("span"), h("span"), h("span")), reading || failed ? state : h("p", { class: "quiet small" }, text.appearHere));
	if (su.n === 2) {
		const [groups, rest] = groupsOf(all);
		const inside = (places) => all.items.filter((it) => places.some((p) => p.place.source === it.source && (it.place?.name === p.place.name || it.from.endsWith(`, ${p.name}`)))).map(line);
		return frame(text.projects, count, [...groups.map((g) => lane(g.name, inside(g.places), 2)), lane(text.noProject, inside(rest), 2)], state);
	}
	return frame(text.yourList, count, lanes(Object.fromEntries(["urgent", "for_you", "fyi"].map((name) => [name, all.items.filter((it) => it.lane === name).map(line)]))), state);
}
