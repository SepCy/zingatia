// Example data for the tests of the page in a browser. It has the same functions as page/bridge.js.
const long = "A very long title from another person that does not fit on one line of any list and goes on for much longer than you expect it to";
const from = (more, tool) => (more.from ?? tool).split(", ").at(-1);
const item = (key, source, tool, group, lane, title, more = {}) => ({
	age: "15 min", alone: false, facts: [], from: tool, group, key, mail: false, kind: group === "people" ? "message" : group === "errors" ? "error" : "issue",
	client: false, lane, lines: [], notes: [], place: null, project: source === "gitlab" ? 1 : 0, open: `Open in ${tool}`, person: "", source, task: title, title, tool, whole: group === "people" ? "" : from(more, tool), ...more,
});
const chat = (key, source, tool, lane, person, words, more = {}) => item(key, source, tool, "people", lane, "2 messages", {
	lines: [{ at: "10:41", mention: false, name: person, text: "Hi" }, { at: "10:44", mention: false, name: person, text: words }],
	person, place: { name: person, source }, project: person === "Ana" ? 1 : 0, task: `Answer ${person}`, ...more,
});
const all = [
	item("sentry:1", "sentry", "Sentry", "errors", "urgent", "Payments time out again", { notes: [{ age: "5 min", agent: "Claude Code", id: 3, text: "The bank answers in 40 s since the last release. The limit in checkout.js is 30 s." }], facts: [{ label: "Events", value: "58 in 24h" }, { label: "Users", value: "31" }], from: "Sentry, shop", lines: [{ at: "", mention: false, name: "", text: "TimeoutError: the bank did not answer in 30 s\n  at pay (checkout.js:41)" }] }),
	chat("telegram:1", "telegram", "Telegram", "urgent", "Rosa Lim", "The checkout stops after I pay. Can you look today?"),
	chat("slack:1", "slack", "Slack", "for_you", "Ana", "<script>document.title = 'broken'</script><b>bold</b>", { lines: [{ at: "09:12", mention: true, name: "Ana", text: "<script>document.title = 'broken'</script><b>bold</b>" }] }),
	item("gitlab:1!4", "gitlab", "GitLab", "work", "for_you", long, { facts: [{ label: "Pipeline", value: "failed" }], from: "GitLab, acme/shop", kind: "change", task: "Review: " + long }),
	item("mail:1", "jmap", "Fastmail", "people", "for_you", "Invoice for December", { lines: [{ at: "", mention: false, name: "", text: "Here is the invoice. Please pay it before the end of the month." }], open: "", person: "The accountant", mail: true, place: { name: "The accountant", source: "jmap" }, task: "Answer The accountant", whole: "The accountant" }),
	...Array.from({ length: 40 }, (_, i) => item("github:" + i, "github", "GitHub", "work", "fyi", `Release ${i}`, { from: "GitHub, acme/site" })),
];
const params = new URLSearchParams(location.search);
if (params.has("auto")) all.unshift(item("gmail:7", "gmail", "Gmail", "people", "for_you", "Your ride report", { from: "Gmail, no-reply@rides.example", lines: [{ at: "", mention: false, name: "", text: "Payment 12.50, cash" }],
	mail: true, person: "Rides", place: { name: "Rides <no-reply@rides.example>", source: "gmail" }, task: "Your ride report" }));
if (params.has("group")) all.push(chat("telegram:9", "telegram", "Telegram", "for_you", "Print team", "", { lines: [
	{ at: "19:37", mention: false, name: "Theo", text: "The new map is ready. Thanks!\nCan we print it for the visitors?", topic: "General" },
	{ at: "12:19", mention: true, name: "Nils", text: "The seeds are here.\nWhat we plant first:\n- The beans: only the poles are missing.\n- The herbs: " + long + ".\n1. <b>First</b>\nIs this the right order?", topic: "Garden plans" },
], place: null }));
let items = params.has("empty") || params.has("setup") ? [] : all;
const digest = params.has("digest") ? { at: "12:00", groups: [{ keys: ["github:30", "github:7"], name: "GitHub acme/site" }, { keys: ["slack:9", "gone:1"], name: "Slack " + long }], id: "2027-01-13T12:00:04Z", new: true } : { at: "", groups: [], id: "", new: false };
if (params.has("digest")) all.push(chat("slack:9", "slack", "Slack", "fyi", "Nils", "The kitchen is closed on Friday."));
let focus = "", last = [];
export const calls = [];
globalThis.calls = calls;

const spot = (source, name, kind, project = 0) => ({ kind, name, place: { name, source }, project });
const human = (id, name, level, waits, client, ...spots) => ({ client, id, level, name, spots, waits });
const level = (id, name, text, now) => ({ id, level: now, name, text });
const toggle = (id, name, text, on = true) => ({ id, name, on, text });
const usual = { days: [1, 2, 3, 4, 5], end: 1020, start: 540 };
const settings = params.has("empty") ? { age: "", agentsWrite: false, atLogin: false, breaks: [], digest: [], hours: usual, own: [], people: [], places: [], projects: [], rulesFile: "", suggested: "", tools: [], work: [] } : {
	age: "", agentsWrite: false, atLogin: false, digest: ["12:00", "17:00"], hours: usual, rulesFile: params.has("file") ? "/home/ana/.local/share/zingatia/rules.yaml" : "", suggested: params.has("fail") ? "Shop, Api" : "",
	breaks: [toggle("away", "When I come back", "After 5 minutes away"), toggle("commit", "After a commit", "In your terminal"), toggle("push", "After a push", "In your terminal", false), toggle("test", "After a test run", "In your terminal"), toggle("digest", "Digest", "For information only")],
	own: [{ fits: "It fits 1 item now: Payments time out again.", rule: { id: 9, priority: "urgent", project: 2, what: "error" }, text: "When there is an error for API, tell me at once." }],
	people: [human(5, "Rosa Lim", "urgent", 1, true, spot("telegram", "Rosa Lim", "Telegram, direct message")), human(0, "Ana", "for_you", 1, false, spot("slack", "Ana", "Slack, direct message")), human(0, long, "for_you", 0, false, spot("jmap", long, "Fastmail, mail from this person"))],
	places: [spot("gitlab", "acme/shop", "GitLab, repository", 1), spot("slack", "Ana", "Slack, direct message", 1), spot("github", "acme/a-very-long-repository-name-that-goes-on-and-on-and-on", "GitHub, repository"), spot("sentry", "api", "Sentry, errors", 2), ...(params.has("many") ? Array.from({ length: 21 }, (_, i) => spot("github", "acme/repo-" + i, "GitHub, repository")) : [])],
	projects: params.has("fail") || params.has("setup") ? [] : [{ color: 0, id: 1, name: "Shop" }, { color: 1, id: 2, name: "API" }],
	tools: [toggle("gitlab", "GitLab", "Your to-do list"), toggle("sentry", "Sentry", "Open issues in production"), toggle("telegram", "Telegram", "Private chats and mentions")],
	work: [level("regressed on production", "An error comes back", "You resolved it, and it is in production again", "urgent"), level("assigned to me", "Work for me", "An issue or a task has your name", "for_you"), level("everything else", "Everything else", "Newsletters, group chats, old issues", "fyi")],
};
const none = { again: false, code: "", page: "", question: "", step: "", tool: "" };
let progress = none, background = params.has("setup") || params.has("stopped") ? "stopped" : "runs", linked = params.has("setup") ? [] : settings.tools.map((t) => t.id), answered, stopped;
const secret = (key, label) => ({ company: false, help: "", key, label, optional: false, secret: true });
const steps = ["Zingatia opens the correct page.", "Copy the token to Zingatia."];
const setupTools = [["gitlab", "GitLab", true, [{ ...secret("GITLAB_URL", "GitLab address"), company: true, secret: false }, secret("GITLAB_TOKEN", "Token")]], ["sentry", "Sentry", true, []], ["jmap", "Fastmail", false, []], ["github", "GitHub", true, []], ["slack", "Slack", false, []],
	["telegram", "Telegram", false, [{ ...secret("TELEGRAM_APP_ID", "api_id"), secret: false }, secret("TELEGRAM_APP_HASH", "api_hash")]], ["gmail", "Gmail", false, []], ["outlook", "Outlook", false, []]]
	.map(([id, name, oneClick, fields]) => ({ connected: false, fields, id, name, oneClick, state: "", steps, warning: id === "telegram" ? "Telegram has no read-only access. Zingatia only reads, but the saved login can do everything." : "", why: `${name} needs a token that can only read.` }));
// The items of a tool come only when the background program runs.
const link = (id) => {
	linked = [...new Set([...linked, id])];
	progress = none;
	setTimeout(() => { if (background === "runs") items = all; }, 300);
	return "";
};
const save = (name, change) => async (...args) => {
	calls.push([name, ...args.map((a) => (typeof a === "object" ? JSON.stringify(a) : a))].join(" "));
	return change?.(...args);
};

const run = (name, change) => async (...args) => {
	calls.push([name, ...args].join(" "));
	return change?.(...args);
};
const take = (key) => {
	last = items;
	const it = items.find((o) => o.key === key);
	items = items.filter((o) => o.key !== key);
	return it.title;
};

// Wednesday 13 January 2027, 11:20.
const block = (id, day, from, to, title, more = {}) => ({ day: "2027-01-" + day, done: false, from, goal: 0, goalName: "", id, item: "", kind: "task", note: "", place: "", project: 0, source: "", suggested: false, title, to, urgent: false, ...more });
const goal = { goal: 1, goalName: "Finish the order export", project: 1 };
const calendar = params.has("empty") ? { agentChange: "", askGoals: false, blocks: [], goals: [], hours: usual, minute: 680, noTime: [], room: 12, today: "2027-01-13", week: "2027-01-11" } : {
	agentChange: params.has("agent") ? "Claude Code moved “Call the bank” to Thursday 14 January 2027, 09:00 to 10:00." : "", askGoals: params.has("monday"), hours: usual, minute: 680, room: 12, today: "2027-01-13", week: "2027-01-11",
	blocks: [
		block(1, "11", 540, 630, "Write the export", { ...goal, done: true }), block(2, "12", 600, 690, "Finish the order export", { ...goal, kind: "goal" }),
		block(3, "13", 540, 600, "Review: Dark mode", { done: true, project: 1, source: "gitlab" }), block(4, "13", 720, 750, "Team meeting", { kind: "meeting" }),
		block(5, "13", 840, 930, "Finish the order export", { ...goal, kind: "goal" }), block(6, "13", 870, 930, long),
		block(7, "14", 540, 600, "Call the bank"),
		...(params.has("sunday") ? [block(10, "17", 1200, 1260, "Pack for the trip")] : []),
		...(params.has("finding") ? [block(9, "14", 840, 900, "Payments time out again", { item: "sentry:1", place: "Sentry, shop", source: "sentry" })] : []),
		block(0, "13", 690, 720, "Answer Rosa Lim", { item: "telegram:1", note: "The checkout stops after I pay.", place: "Telegram", source: "telegram", suggested: true, urgent: true }),
		block(0, "14", 600, 660, "Review: " + long, { item: "gitlab:1!4", place: "GitLab, acme/shop", project: 1, source: "gitlab", suggested: true }),
	],
	goals: params.has("monday") ? [] : [{ all: 4, blocks: 2, done: 1, id: 1, name: "Finish the order export", project: 1 }, { all: 0, blocks: 0, done: 0, id: 2, name: "New price page", project: 0 }, { all: 0, blocks: 0, done: 0, id: 3, name: "Clean the desk", project: 99 }],
	noTime: [{ id: 0, item: "slack:1", late: false, minutes: 30, place: "Slack", project: 1, source: "slack", title: "Answer Ana", urgent: false }, { id: 8, item: "", late: true, minutes: 60, place: "", project: 0, source: "", title: "Order a new chair", urgent: false }],
};
// The last day is Wednesday 13 January 2027.
const days = [7, 8, 9, 10, 11, 12, 13].map((n) => `2027-01-${String(n).padStart(2, "0")}`);
const came = (place, source, who, project, counts, urgent = []) => counts.flatMap((n, d) => Array.from({ length: n }, (_, i) => ({ day: days[d], key: `${place}:${d}:${i}`, place, project, source, title: i ? `Issue ${i}` : long, urgent: i === 0 && urgent.includes(d), who })));
const reports = params.has("empty") ? { arrivals: [], days, waits: [] } : {
	arrivals: [...came("acme/shop", "gitlab", "GitLab", 1, [4, 7, 0, 0, 2, 3, 1], [1]), ...came("acme/a-very-long-repository-name", "github", "GitHub", 0, [1, 2, 0, 0, 1, 0, 1]), ...came("Messages", "telegram", "Rosa Lim", 0, [0, 1, 1, 0, 2, 1, 1], [4]), ...came("Mail", "jmap", "The accountant", 0, [2, 0, 0, 0, 3, 1, 1]),
		{ day: days[6], key: "sentry:1", place: "Sentry", project: 0, source: "sentry", title: "Payments time out again", urgent: true, who: "Sentry" }, ...["b", "c", "d", "e", "f"].flatMap((n) => came("other/" + n, "github", "GitHub", 0, [0, 0, 0, 0, 0, 1, 0]))],
	days, waits: [{ hours: 71, key: "gitlab:1!4" }, { hours: 26, key: "slack:1" }, { hours: 9, key: "mail:1" }, { hours: 1, key: "telegram:1" }, { hours: 0, key: "sentry:1" }],
};
const at = (start) => ({ day: start.slice(0, 10), from: Number(start.slice(11, 13)) * 60 + Number(start.slice(14, 16)) });
const byID = (id) => calendar.blocks.find((b) => b.id === id);
let newest = 20, before = null;

export const go = {
	addTask: save("addTask", (task) => {
		if (task.start) calendar.blocks.push(block(++newest, "13", 960, 960 + task.minutes, task.title, { project: task.project, ...(task.start === "free" ? {} : { ...at(task.start), to: at(task.start).from + task.minutes }) }));
		return `${task.title}: today, 16:00.`;
	}),
	calendar: async () => structuredClone(calendar),
	closeGoals: save("closeGoals", () => { calendar.askGoals = false; }),
	doneTask: save("doneTask", (id) => { byID(id).done = true; return `Done: ${byID(id).title}.`; }),
	atLogin: save("atLogin", (on) => { settings.atLogin = on; }),
	agentsWrite: save("agentsWrite", (on) => { settings.agentsWrite = on; }),
	dropNote: save("dropNote", (id, drop) => { items = items.map((it) => (it.key === "sentry:1" ? { ...it, notes: drop ? [] : all[0].notes } : it)); }),
	importCalendar: save("importCalendar", (words) => {
		if (!words.startsWith("BEGIN:VCALENDAR")) throw new Error("This is not a calendar file.");
		calendar.blocks.push(block(++newest, "15", 600, 660, "Call with the bank", { kind: "meeting" }));
		return "Your calendar has 1 meeting from this file, for the next 3 months.";
	}),
	reports: async () => structuredClone(reports),
	dropTask: save("dropTask", () => { calendar.noTime = calendar.noTime.filter((u) => u.id !== 8); }),
	freeTime: async (minutes) => `First free time: today, ${minutes > 60 ? "15:30" : "13:00"}.`,
	taskProject: save("taskProject", (id, to) => { byID(id).project = to; }),
	linkTask: save("linkTask", (id, to) => { byID(id).goal = to; }),
	moveItem: save("moveItem", (key, project, alone) => {
		before = items;
		const { whole } = items.find((it) => it.key === key);
		items = items.map((it) => (it.key === key || !alone && whole && it.whole === whole ? { ...it, alone, project } : it));
		for (const b of calendar.blocks) if (b.item === key) b.project = project;
	}),
	moveTask: save("moveTask", (id, start, minutes) => {
		Object.assign(byID(id), at(start), { to: at(start).from + minutes });
		return `${byID(id).title}: Thursday, ${start.slice(11)}.`;
	}),
	notDone: save("notDone", (id) => { byID(id).done = false; }),
	oldGoals: async () => [{ all: 3, blocks: 1, done: 1, id: 1, name: "Finish the order export", project: 1 }],
	planItem: save("planItem", (key, start) => {
		const b = calendar.blocks.find((o) => o.item === key);
		if (b) Object.assign(b, { id: ++newest, suggested: false }, start ? { ...at(start), to: at(start).from + b.to - b.from } : {});
		calendar.noTime = calendar.noTime.filter((u) => u.item !== key);
		return "It is in your calendar.";
	}),
	planTask: save("planTask", () => "Order a new chair: today, 16:00."),
	setGoals: save("setGoals"),
	skipItem: save("skipItem", (key) => { calendar.blocks = calendar.blocks.filter((b) => b.item !== key); }),
	undoPlan: save("undoPlan", () => { calendar.agentChange = ""; }),
	unplan: save("unplan", (id) => { calendar.blocks = calendar.blocks.filter((b) => b.id !== id); }),
	addProject: save("addProject", (name) => {
		if (!name) throw new Error('{"message":"Give the project a name with 1 to 60 letters."}');
		settings.projects = [...settings.projects, { color: 2, id: 7, name }];
	}),
	age: save("age", (age) => { settings.age = age; }),
	break: save("break", (id, on) => { settings.breaks.find((b) => b.id === id).on = on; }),
	client: save("client", (place, on) => { items = items.map((it) => (it.place?.name === place.name ? { ...it, client: on } : it)); }),
	digestAt: save("digestAt"),
	dropProject: save("dropProject"),
	dropRule: save("dropRule", () => { settings.own = []; }),
	hours: save("hours", (hours) => { settings.hours = calendar.hours = hours; }),
	join: save("join"),
	person: save("person", (place, to) => {
		const p = settings.people.find((o) => o.name === place.name);
		if (p) p.level = to;
		if (place.source === "gmail") items = items.map((it) => (it.key === "gmail:7" ? { ...it, lane: to } : it));
	}),
	put: save("put", (place, project) => { settings.places.find((p) => p.name === place.name).project = project; }),
	saveRule: save("saveRule"),
	settings: async () => structuredClone(settings),
	addToAgent: save("addToAgent", () => "Codex has Zingatia now."),
	answer: save("answer", (words) => { progress = words === "12" ? { ...progress, again: true } : progress.question === "phone" ? { ...progress, again: false, question: "code" } : (answered(), none); }),
	connect: save("connect", (id, values) => {
		if (values.GITLAB_TOKEN === "bad") throw new Error("gitlab: 401 Unauthorized. Check the token and its scope.");
		if (id === "gitlab") return link(id);
		progress = id === "telegram" ? { ...none, question: "phone", step: "question", tool: id } : { ...none, code: "ABCD-1234", page: "https://sentry.example/activate", step: "browser", tool: id };
		return new Promise((done, fail) => {
			answered = () => done(link(id));
			stopped = () => fail(new Error("You stopped the login."));
		});
	}),
	openPage: save("openPage"),
	runBackground: save("runBackground", () => { background = "runs"; }),
	setup: async () => structuredClone({
		agents: [{ command: "codex mcp add zing -- /opt/zing mcp", id: "codex", name: "Codex" }, { command: "opencode mcp add zing --global -- /opt/zing mcp", id: "opencode", name: "OpenCode" }],
		background, first: params.has("setup"), groups: params.has("setup") && !settings.projects.length ? [{ name: "Shop", places: settings.places.slice(0, 1) }] : [], progress,
		tools: setupTools.map((t) => ({ ...t, connected: linked.includes(t.id), state: linked.includes(t.id) ? (items.length ? "ready" : "reading") : "" })),
	}),
	stopConnect: save("stopConnect", () => { progress = none; stopped(); }),
	split: save("split"),
	suggestProjects: save("suggestProjects", () => { if (params.has("setup") || params.has("fail")) { settings.projects = [{ color: 0, id: 1, name: "Shop" }]; settings.suggested = ""; } }),
	tool: save("tool", (id, on) => { settings.tools.find((t) => t.id === id).on = on; }),
	tryRule: async (rule) => ({ fits: "It fits 2 items now: Ana, Rosa Lim.", rule, text: `Rule ${JSON.stringify(rule)}` }),
	undoChoice: save("undoChoice", () => {
		if (before) return void ([items, before] = [before, null]); settings.hours = calendar.hours = usual; items = items.map((it) => (it.key === "gmail:7" ? { ...it, lane: it.lane === "fyi" ? "for_you" : "fyi" } : it)); }),
	work: save("work"),
	digestOpened: run("digestOpened", () => { digest.new = false; }),
	done: run("done", (key) => `Done: ${take(key)}.`),
	focus: run("focus", (on) => { focus = on ? "11:44" : ""; }),
	later: run("later", (key, at) => {
		if (at === "2027-01-14T09:30") throw new Error("Select a time that is not over.");
		return `${take(key)} comes back at 12:44.`;
	}),
	open: run("open", (key) => { if (key === "sentry:1" && params.has("fail")) throw new Error("zing found no program that opens a browser."); }),
	seen: run("seen"),
	state: async () => ({
		checked: params.has("empty") ? "" : "1 min", date: "Monday 28 December", digest: structuredClone(digest), failing: params.has("fail") ? ["Slack"] : [], focus, items,
		later: [{ at: "", id: "soon", name: "In 2 hours", text: "" }, { at: "2027-01-14T09:00", id: "tomorrow", name: "Tomorrow", text: "Thursday, 09:00" }, { at: "2027-01-18T09:00", id: "week", name: "Next week", text: "Monday, 09:00" }], queue: items.filter((it) => it.lane !== "fyi").map((it) => it.key), stale: false, today: "2027-01-13", waiting: params.has("waits") ? ["Telegram"] : [],
	}),
	undo: run("undo", () => { items = last; return "It is back in your list."; }),
};
export const onChange = (run) => {
	globalThis.agent_change = (words) => {
		calendar.agentChange = words;
		run();
	};
	globalThis.items_change = () => {
		items = [item("sentry:9", "sentry", "Sentry", "errors", "urgent", "A new urgent error"), ...items];
		run();
	};
};
export const onShow = (show) => { globalThis.showItem = show; };
export const showWindow = (key) => calls.push("show " + key);
