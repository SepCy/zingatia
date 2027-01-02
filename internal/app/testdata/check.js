// Steps and checks for bin/page-test.sh. The result goes in <pre id="result">.
const wait = (ms = 60) => new Promise((done) => setTimeout(done, ms));
const problems = [];
const ok = (what, right) => right || problems.push(what);
const has = (words) => document.body.innerText.includes(words);
const click = async (id) => {
	const el = document.querySelector(`[data-id="${CSS.escape(id)}"]`);
	ok(`there is no ${id}`, el);
	el?.click();
	await wait();
	readable(id);
};
// readable finds text that is there but too small to see. See bin/webkit-test.py for a case.
const readable = (where) => {
	for (const el of document.querySelectorAll("body *")) {
		const words = [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.data.trim());
		if (words && el.getClientRects().length && parseFloat(getComputedStyle(el).fontSize) < 10) ok(`after ${where}, nobody can read "${el.textContent.trim().slice(0, 30)}"`, false);
	}
};
window.addEventListener("error", (e) => problems.push("error: " + e.message));
window.addEventListener("unhandledrejection", (e) => problems.push("rejected: " + e.reason));
document.addEventListener("securitypolicyviolation", (e) => problems.push("policy: " + e.violatedDirective));

const pull = async (from, dx, dy) => {
	const r = from.getBoundingClientRect(), x = r.left + r.width / 2, y = r.top + Math.min(12, r.height / 2);
	const fire = (el, name, cx, cy) => el.dispatchEvent(new PointerEvent(name, { bubbles: true, button: 0, cancelable: true, clientX: cx, clientY: cy }));
	fire(from, "pointerdown", x, y);
	for (const part of [0.5, 1]) fire(window, "pointermove", x + dx * part, y + dy * part);
	await wait();
	fire(window, "pointerup", x + dx, y + dy);
	await wait();
};
const get = (id) => document.querySelector(`[data-id="${CSS.escape(id)}"]`);
const last = () => calls.filter((c) => !c.startsWith("seen")).at(-1);
const columns = () => document.querySelectorAll("[data-day]").length;
const inView = (what) => {
	const r = document.querySelector(what).getBoundingClientRect(), area = document.querySelector(".calbody").getBoundingClientRect();
	return r.top >= area.top && r.bottom <= area.bottom;
};
const type = (id, words) => {
	const el = get(id);
	el.value = words;
	el.dispatchEvent(new Event("input"));
};
const key = async (el, name) => {
	el.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, key: name }));
	await wait();
};

const give = async (words, answer) => {
	const files = new DataTransfer();
	files.items.add(new File([words], "work.ics"));
	get("file").files = files.files;
	// The clock of the test browser does not wait for the disk.
	get("file").files[0].text = async () => words;
	get("file").dispatchEvent(new Event("change"));
	for (let i = 0; i < 40 && !has(answer); i++) await wait(25);
	ok(answer, has(answer));
};

const checks = {
	async reports() {
		await click("reports");
		ok("title", has("Your week in numbers") && has("Has something urgent"));
		ok("small places together", document.querySelectorAll(".heat .place").length === 8 && has("Other places"));
		ok("a square", get("cell-acme/shop 2027-01-08").getAttribute("aria-label") === "acme/shop, Friday: 7 items, Urgent");
		await click("cell-acme/shop 2027-01-08");
		ok("items of a square", has("acme/shop, Friday: 7 items") && has("2 more") && has("Not in your list now"));
		await click("cell-Sentry 2027-01-13");
		ok("today", has("Sentry, today: 1 item"));
		await click("cell-plan-sentry:1");
		ok("plan: " + last(), last() === "planItem sentry:1  0" && has("It is in your calendar."));
		ok("old", get("old-gitlab:1!4").textContent.includes("Review:") && has("2 days") && has("26 h"));
		ok("people", get("who-Rosa Lim") && get("who-Ana") && !get("who-GitLab"));
		ok("urgent", has("2 urgent items came in this week:") && has("1 from Rosa Lim") && has("1 from Sentry"));
		await click("project");
		await click("project-1");
		ok("one project", document.querySelectorAll(".heat .place").length === 1 && document.querySelectorAll(".person").length === 1);
		await click("project");
		await click("project-0");
		await click("focus-2027-01-12");
		ok("a day", has("Tuesday 12 January 2027"));
		await click("reports");
		await click("cell-Sentry 2027-01-13");
	},
	async reportsempty() {
		await click("reports");
		ok("nothing", has("Nothing came in for you in the last 7 days.") && has("Nothing urgent came in this week."));
	},
	async reportslight() {
		await click("theme");
		await click("reports");
		await click("cell-acme/shop 2027-01-08");
	},
	async file() {
		await click("calendar");
		await give("hello", "This is not a calendar file.");
		await give("BEGIN:VCALENDAR", "Your calendar has 1 meeting");
		ok("meeting", has("Call with the bank"));
		await click("undo");
		ok("undo", last() === "undoPlan");
	},
	async finding() {
		await click("inbox");
		await click("i-sentry:1");
		ok("finding", has("Claude Code added") && has("The limit in checkout.js is 30 s."));
		await click("drop-note-3");
		ok("removed: " + last(), last() === "dropNote 3 true" && has("Note removed.") && !has("Claude Code added"));
		await click("undo");
		ok("back", last() === "dropNote 3 false" && has("Claude Code added"));
	},
	async findingcard() {
		await click("calendar");
		await click("t9");
		ok("finding", document.querySelector(".card").textContent.includes("Claude Code added"));
	},
	async calendar() {
		await click("calendar");
		ok("range", has("11 to 15 January 2027") && has("Wednesday"));
		ok("24 hours", document.querySelector("[data-grid]").offsetHeight === 24 * 68);
		ok("the time now is in view", inView(".nowline"));
		ok("focus of a day", has("1.5 h focus"));
		ok("same time, half the width", Math.abs(get("t5").offsetWidth - get("t6").offsetWidth) < 2 && get("t5").offsetWidth < get("t4").offsetWidth * 0.6);
		const col = get("t7").offsetParent.getBoundingClientRect();
		await pull(get("t7"), 0, 68);
		ok("pull down one hour: " + last(), last() === "moveTask 7 2027-01-14T10:00 60");
		await pull(get("t7"), col.width, 34);
		ok("pull to the next day: " + last(), last() === "moveTask 7 2027-01-15T10:30 60");
		await pull(get("t7").querySelector(".size"), 0, 34 - 8);
		ok("longer: " + last(), last().startsWith("moveTask 7 2027-01-15T10:30 ") && Number(last().split(" ").at(-1)) > 60);
		await key(get("t7"), "ArrowUp");
		ok("arrow up: " + last(), last().startsWith("moveTask 7 2027-01-15T10:15"));
		await key(get("t7"), "ArrowLeft");
		ok("arrow left: " + last(), last().startsWith("moveTask 7 2027-01-14T10:15"));
		const before = calls.length;
		await pull(get("t3"), 0, 68);
		ok("done stays", calls.length === before);
		await pull(get("sgitlab:1!4"), 0, 68);
		ok("a pull accepts: " + last(), last() === "planItem gitlab:1!4 2027-01-14T11:00 60");
		await click("stelegram:1");
		ok("card", has("The checkout stops after I pay.") && has("Accept"));
		await click("accept");
		ok("accept: " + last(), last() === "planItem telegram:1 2027-01-13T11:30 30" && !document.querySelector(".card"));
		await click("undo");
		ok("undo the plan", last() === "undoPlan");
		await click("no-time");
		await pull(document.querySelector(".untask"), -500, 200);
		ok("pull from the panel: " + last(), last().startsWith("planItem slack:1 2027-01-1"));
		await click("plan-t8");
		ok("plan: " + last(), last() === "planTask 8");
		await click("view-day");
		ok("one day", has("Wednesday 13 January 2027") && document.querySelectorAll("[data-day]").length === 1);
		for (let i = 0; i < 3; i++) await click("forward");
		ok("each day has a page", has("Saturday 16 January 2027"));
		for (let i = 0; i < 2; i++) await click("forward");
		ok("next week", has("Monday 18 January 2027"));
		await click("back");
		ok("back to Sunday", has("Sunday 17 January 2027"));
		await click("today");
		await click("view-week");
		await click("t5");
	},
	async task() {
		await click("new-task");
		ok("free time", has("First free time: today, 13:00."));
		ok("the form is in view", inView("[data-id=task-title]"));
		type("task-title", "Write the text");
		await click("length-90");
		ok("keeps the name", get("task-title").value === "Write the text" && has("today, 15:30"));
		await click("goal-1");
		await click("add-task");
		ok("add: " + last(), last() === 'addTask {"goal":1,"meeting":false,"minutes":90,"project":1,"start":"free","title":"Write the text"}' && !document.querySelector(".card"));
		await click("new-task");
		type("task-title", "Later");
		await click("add-later");
		ok("no time: " + last(), last().includes('"start":""'));
		document.querySelector(".scroll").scrollTop = 13 * 68;
		const col = document.querySelector('[data-day="2027-01-14"]').getBoundingClientRect(), hour = 68;
		const empty = { dispatchEvent: (ev) => document.querySelector('[data-day="2027-01-14"]').dispatchEvent(ev), getBoundingClientRect: () => ({ height: 24, left: col.left, top: col.top + 15 * hour - 8, width: col.width }) };
		await pull(empty, 0, 2 * hour);
		ok("draw", has("Thursday, 15:00 to 17:00"));
		await click("meeting");
		type("task-title", "Demo");
		await key(get("task-title"), "Enter");
		ok("meeting: " + last(), last().includes('"meeting":true,"minutes":120,"project":0,"start":"2027-01-14T15:00","title":"Demo"'));
		await click("new-task");
		await click("dashboard");
		items_change();
		await wait();
		ok("a form behind another page does not stop the news", has("A new urgent error"));
		await click("calendar");
		await pull(empty, 0, 0);
		await key(get("task-title"), "Escape");
		ok("escape", !document.querySelector(".card"));
		await pull(empty, 0, 0);
	},
	async agent() {
		await click("calendar");
		ok("the change of the agent", has("Claude Code moved “Call the bank” to Thursday 14 January 2027, 09:00 to 10:00."));
		const r = get("undo-agent").getBoundingClientRect();
		ok("its button is on the screen", r.width > 0 && r.right <= innerWidth);
		await click("undo-agent");
		ok("undo: " + last(), last() === "undoPlan" && !get("undo-agent") && has("The change of the agent is gone."));
		await click("t7");
		await click("goal-1");
		ok("the undo of the user", get("undo") && !get("undo-agent"));
		agent_change("Codex finished “Call the bank”.");
		await wait();
		ok("one undo, for the last change", get("undo-agent") && !get("undo"));
		await click("dashboard");
		ok("no old undo on another page", !get("undo"));
		await click("calendar");
	},
	async hours() {
		await click("calendar");
		const off = () => [...document.querySelectorAll('[data-day="2027-01-14"] .off')].map((el) => `${el.offsetTop / 68}-${(el.offsetTop + el.offsetHeight) / 68}`).join();
		ok("darker: " + off(), off() === "0-9,17-24");
		await click("view-day");
		await click("forward");
		await click("forward");
		await click("forward");
		ok("Saturday is not a work day", document.querySelector(".off").offsetHeight === 24 * 68);
		await click("rules");
		ok("page", has("Working hours") && has("09:00") && get("work-1").getAttribute("aria-pressed") === "true");
		await click("starts-later");
		ok("start: " + last(), last() === 'hours {"days":[1,2,3,4,5],"end":1020,"start":570}' && has("09:30"));
		await click("ends-later");
		await click("work-6");
		await click("work-1");
		ok("days: " + last(), last() === 'hours {"days":[2,3,4,5,6],"end":1050,"start":570}');
		await click("calendar");
		await click("view-week");
		ok("Saturday", columns() === 6 && has("11 to 16 January 2027") && off() === "0-9.5,17.5-24");
		const area = document.querySelector(".scroll");
		area.scrollTop = 17 * 68;
		await wait();
		const top = document.querySelector('[data-day="2027-01-14"]').getBoundingClientRect(), evening = { height: 24, left: top.left, top: top.top + 19 * 68 - 8, width: top.width };
		await pull({ dispatchEvent: (ev) => document.querySelector('[data-day="2027-01-14"]').dispatchEvent(ev), getBoundingClientRect: () => evening }, 0, 68);
		ok("a task in the evening", has("Thursday, 19:00 to 20:00"));
		await click("close-card");
		await click("rules");
		await click("starts-earlier");
		await click("undo");
		ok("undo: " + last(), last() === "undoChoice" && has("09:00"));
	},
	async sunday() {
		await click("calendar");
		ok("a day with a block shows", columns() === 6 && has("Sunday") && !has("Saturday") && has("11 to 17 January 2027"));
		await click("forward");
		ok("the next week has no Sunday", columns() === 5);
		await click("reports");
		await click("focus-2027-01-12");
		ok("another day opens at the start of work", document.querySelector(".scroll").scrollTop > 7 * 68 && document.querySelector(".scroll").scrollTop <= 9 * 68);
	},
	async pulledge() {
		await click("calendar");
		const area = document.querySelector(".scroll").getBoundingClientRect(), before = document.querySelector(".scroll").scrollTop, r = get("t7").getBoundingClientRect(), x = r.left + 20;
		const fire = (el, name, y) => el.dispatchEvent(new PointerEvent(name, { bubbles: true, button: 0, cancelable: true, clientX: x, clientY: y }));
		fire(get("t7"), "pointerdown", r.top + 12);
		fire(window, "pointermove", area.bottom - 10);
		// A busy computer needs more time for the same scroll.
		for (let n = 0; n < 30 && document.querySelector(".scroll").scrollTop <= before + 60; n++) await wait(100);
		const moved = document.querySelector(".scroll").scrollTop;
		ok("the calendar scrolls at its edge", moved > before + 60);
		ok("the block follows", get("t7").classList.contains("moving") && get("t7").getBoundingClientRect().top < area.bottom && get("t7").offsetTop > 12 * 68);
		fire(window, "pointerup", 0);
		await wait(200);
		ok("it stops", Math.abs(document.querySelector(".scroll").scrollTop - moved) < 40);
	},
	async monday() {
		ok("question", has("A new week. What do you want to finish?"));
		await click("set-goals");
		ok("goals of last week", has("These goals of last week still have work.") && has("Finish the order export"));
		ok("a part for each project", [...document.querySelectorAll("dialog .aims h3")].map((el) => el.textContent).join() === "Shop,API,Not in a project");
		type("goal-name-2", "New price page");
		await click("goal-add-2");
		ok("ready for the next goal", document.activeElement === get("goal-name-2") && get("goal-name-2").value === "");
		ok("room", has("Your goals use 3 h of the 12 h that are free this week."));
		await click("goal-0-0");
		await click("goal-1-2");
		await click("save-goals");
		ok("save: " + last(), last() === 'setGoals [{"blocks":0,"id":0,"name":"Finish the order export","project":1},{"blocks":2,"id":0,"name":"New price page","project":2}] []' && !document.querySelector("dialog"));
		await click("no-goals");
		ok("not now", !has("A new week. What do you want to finish?"));
		await click("goals");
	},
	async labels() {
		const card = get("card-inbox"), foot = card.querySelector(".foot");
		ok("the text stays in its card", foot.getBoundingClientRect().left > card.getBoundingClientRect().left && foot.getBoundingClientRect().bottom < card.getBoundingClientRect().bottom);
		const label = (el) => el?.querySelector(".label-of")?.textContent ?? "";
		ok("dashboard: " + label(get("m-slack:1")), label(get("m-slack:1")) === "Shop" && label(get("m-telegram:1")) === "");
		await click("inbox");
		ok("a line of the inbox", label(get("i-gitlab:1!4")) === "Shop" && label(get("i-sentry:1")) === "");
		await click("i-gitlab:1!4");
		ok("the open item", label(document.querySelector(".who")) === "Shop");
		await click("calendar");
		ok("a block", get("t2").classList.contains("c0") && get("t2").getAttribute("aria-label").includes("Shop") && get("t2").textContent.includes("Shop") && !get("t7").classList.contains("c0"));
		await click("t7");
		await click("in-2");
		ok("change: " + last(), last() === "taskProject 7 2" && get("t7").classList.contains("c1") && get("in-2").getAttribute("aria-pressed") === "true");
		await click("close-card");
		await click("project");
		await click("project-1");
		await click("new-task");
		ok("a new task is in the selected project", get("in-1").getAttribute("aria-pressed") === "true");
		type("task-title", "Write the text");
		await click("goal-1");
		await click("in-2");
		ok("a different project has no goal of Shop", get("goal-1").getAttribute("aria-pressed") === "false" && get("task-title").value === "Write the text");
		await click("in-1");
		await click("add-task");
		ok("add: " + last(), last().includes('"goal":0') && last().includes('"project":1'));
		await click("project");
		await click("project-0");
		await click("no-time");
		ok("no time yet", label(get("plan-sslack:1").closest(".untask")) === "Shop");
		await click("no-time");
		await click("t2");
	},
	async move() {
		const label = () => get("move")?.textContent ?? "", pressed = () => document.querySelector(".moves .chip[aria-pressed=true]")?.textContent;
		ok("dashboard: " + label(), label() === "Add to a project");
		await click("move");
		ok("an error", has("All of shop") && has("Only this item") && pressed() === "Not in a project" && get("move-all").getAttribute("aria-checked") === "true");
		await click("inbox");
		await click("i-gitlab:1!4");
		ok("closed for another item: " + label(), label() === "Shop" && !document.querySelector(".moves"));
		await click("move");
		ok("open", pressed() === "Shop" && has("All of acme/shop"));
		await key(document.body, "Escape");
		ok("Escape", !document.querySelector(".moves"));
		await click("move");
		await click("move-one");
		ok("the focus stays", document.activeElement === get("move-one") || document.activeElement === document.body);
		await click("move-2");
		ok("only one: " + last(), last() === "moveItem gitlab:1!4 2 true" && label() === "API" && has("Saved.") && !document.querySelector(".moves"));
		await click("move");
		ok("its own project", get("move-one").getAttribute("aria-checked") === "true");
		await click("undo");
		ok("undo: " + last(), last() === "undoChoice" && label() === "Shop");
		await key(document.body, "Escape");
		await click("i-mail:1");
		await click("move");
		ok("mail", has("All mail from this sender") && has("Only this mail"));
		await click("move-1");
		ok("all mail: " + last(), last() === "moveItem mail:1 1 false" && label() === "Shop");
		await click("i-slack:1");
		await click("move");
		ok("a chat has no question", !get("move-one") && get("move-0"));
		await click("move-0");
		ok("chat: " + last(), last() === "moveItem slack:1 0 false" && label() === "Add to a project");
		await click("calendar");
		await click("sgitlab:1!4");
		await click("move");
		const box = document.querySelector(".card").getBoundingClientRect();
		ok("the panel fits in the card", [...document.querySelectorAll(".card .cardtop *, .moves *")].every((el) => el.getBoundingClientRect().right <= box.right + 1));
		const covers = (a, b) => a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1;
		const button = get("move").getBoundingClientRect(), words = document.createRange();
		ok("the button covers no text", [...document.querySelectorAll(".card p, .card h2, .card .cardtop span")].every((el) => (words.selectNodeContents(el), !covers(words.getBoundingClientRect(), button))));
		await click("move-2");
		ok("card: " + last(), last() === "moveItem gitlab:1!4 2 false" && label() === "API" && document.querySelector(".card"));
		await click("t7");
		ok("a task has chips and no button", !get("move") && get("in-2"));
		await click("sgitlab:1!4");
		await click("move");
	},
	async nomove() {
		await click("inbox");
		ok("no projects, no button", document.querySelector(".who") && !get("move"));
	},
	async past() {
		await click("calendar");
		const col = (day) => document.querySelector(`[data-day="${day}"]`);
		const press = async (day, hour) => {
			const el = col(day), r = el.getBoundingClientRect();
			const at = { bubbles: true, button: 0, clientX: r.right - 6, clientY: r.top + hour * 68 };
			el.dispatchEvent(new PointerEvent("pointerdown", at));
			window.dispatchEvent(new PointerEvent("pointerup", at));
			await wait();
		};
		await press("2027-01-12", 20.2);
		ok("no new task yesterday", !get("task-title"));
		await press("2027-01-13", 10.2);
		ok("no new task this morning", !get("task-title"));
		await press("2027-01-13", 11.1);
		ok("a new task now", get("task-title") && has("Wednesday, 11:00 to 12:00"));
		await click("close-card");
		ok("the past looks different", col("2027-01-12").querySelector(".past").offsetHeight === 24 * 68 && Math.abs(col("2027-01-13").querySelector(".past").offsetHeight - 680 / 60 * 68) < 2 && !col("2027-01-14").querySelector(".past"));
	},
	async goals() {
		await click("calendar");
		await click("goals");
		type("goal-name-1", "Faster checkout");
		await key(get("goal-name-1"), "Enter");
		type("goal-name-2", "Not added yet");
		type("goal-name-0", "Not added too");
		ok("two goals in one project", document.querySelector('.aims[aria-label="Shop"]').querySelectorAll(".entry").length === 2);
		ok("a goal of a project that is gone", document.querySelector('.aims[aria-label="Not in a project"]').textContent.includes("Clean the desk"));
		await click("save-goals");
		const [saved, seen] = JSON.parse(`[${last().slice(9).replace("] [", "],[")}]`);
		ok("the goals that the window had: " + seen, seen.join() === "1,2,3");
		ok("save: " + last(), saved.map((g) => `${g.name} ${g.project}`).join() === "Finish the order export 1,New price page 0,Clean the desk 0,Faster checkout 1,Not added yet 2,Not added too 0");
		await click("goals");
		await click("goal-projects");
		ok("the window with the projects", document.querySelector("dialog:last-of-type").getAttribute("aria-label") === "Your projects");
		await click("ready");
		ok("back to the goals", document.querySelectorAll("dialog").length === 1 && get("goal-name-1"));
	},
	async goalsfirst() {
		await click("calendar");
		await click("goals");
		ok("offers the groups", has("Do your goals belong to projects?") && has("Zingatia found some groups from the names: Shop, Api."));
		type("goal-name-0", "Write the text");
		await click("goal-suggest");
		ok("groups: " + last(), last() === "suggestProjects" && get("goal-name-1") && !get("goal-suggest"));
		ok("keeps the text", get("goal-name-0").value === "Write the text");
	},
	async dashboard() {
		ok("date", has("Monday 28 December"));
		ok("summary", has("You have 2 urgent items and 2 tasks left today."));
		ok("tasks", has("1 of 3") && has("7.5 h"));
		ok("goals", has("1 of 4 tasks done") && has("No tasks yet"));
		ok("square icons", [...document.querySelectorAll(".stat .tile")].every((el) => el.offsetHeight === 40 && el.offsetWidth === 40));
		ok("your day", document.querySelectorAll(".still").length === 4 && has("Free: 1.5 h"));
		await click("day-do-t5");
		ok("done in the day", last() === "doneTask 5" && has("2 of 3"));
		await click("undo");
		ok("undo opens the task and its item", last() === "notDone 5" && has("1 of 3"));
		ok("the subject of a mail", get("m-mail:1").textContent.includes("Invoice for December"));
		ok("a goal without its project", has("Clean the desk") && has("Not in a project"));
		ok("first item", document.querySelector(".now h2").textContent === "Payments time out again");
		ok("next item", has("Next: Answer Rosa Lim"));
		await click("done");
		ok("done", calls.includes("done sentry:1") && document.querySelector(".now h2").textContent === "Answer Rosa Lim");
		await click("undo");
		ok("undo", document.querySelector(".now h2").textContent === "Payments time out again");
		await click("open");
		ok("open stays", has("You opened this.") && calls.includes("open sentry:1"));
	},
	async light() {
		await click("theme");
		ok("light", document.documentElement.dataset.theme === "light" && localStorage.getItem("theme") === "light");
		ok("white page", getComputedStyle(document.body).backgroundColor === "rgb(244, 247, 252)");
	},
	async inbox() {
		// An item is seen only in a window with the focus, and a window of a test can be without it.
		document.hasFocus = () => true;
		await click("inbox");
		ok("people first", document.querySelector(".line b").textContent === "Rosa Lim");
		ok("seen one time", calls.filter((c) => c === "seen telegram:1").length === 1);
		document.hasFocus = () => false;
		await click("i-gitlab:1!4");
		ok("not seen in the tray", !calls.includes("seen gitlab:1!4"));
		delete document.hasFocus;
		document.hasFocus = () => true;
		window.dispatchEvent(new Event("focus"));
		ok("seen when the window comes back", calls.includes("seen gitlab:1!4"));
		await click("i-slack:1");
		await click("plan");
		ok("plan from the inbox", last().startsWith("planItem slack:1"));
		ok("text is text", has("<b>bold</b>") && document.title === "Zingatia");
		await click("lane-fyi");
		ok("information", document.querySelectorAll(".line").length === 40);
		await click("lane-all");
		await click("tool-gitlab");
		ok("one tool", document.querySelectorAll(".line").length === 1);
		ok("facts", has("Pipeline: failed"));
		showItem("github:3");
		await wait();
		ok("show from the tray", has("Release 3") && document.querySelector(".line[aria-pressed=true] b").textContent === "Release 3");
	},
	async quiet() {
		await click("inbox");
		await click("i-telegram:1");
		ok("a chat has no button", !get("quiet"));
		await click("i-gmail:7");
		await click("quiet");
		ok("quiet: " + last(), last() === 'person {"name":"Rides <no-reply@rides.example>","source":"gmail"} fyi' && !get("i-gmail:7") && has("Rides is quiet from now on."));
		await click("undo");
		ok("undo", last() === "undoChoice" && get("i-gmail:7"));
		await click("i-gmail:7");
		await click("quiet");
		await click("lane-fyi");
		await click("i-gmail:7");
		ok("no second button", !get("quiet"));
		await click("show-sender");
		ok("show: " + last(), last().endsWith(" for_you") && has("Rides comes to your list from now on."));
		await click("lane-all");
		await click("i-gmail:7");
	},
	async quiettray() {
		ok("the subject is the task", document.querySelector(".now h2").textContent === "Your ride report" && has("Payment 12.50, cash"));
		await click("quiet");
		ok("next: " + document.querySelector(".now h2").textContent, document.querySelector(".now h2").textContent !== "Your ride report" && has("Rides is quiet from now on."));
		await click("undo");
		ok("undo: " + last(), last() === "undoChoice" && has("Your ride report"));
	},
	async group() {
		await click("inbox");
		ok("who wrote the last message", get("i-telegram:9").textContent.includes("Nils: The seeds are here."));
		await click("i-telegram:9");
		const topics = [...document.querySelectorAll(".topic")].map((el) => el.textContent).join();
		ok("topics: " + topics, topics === "General,Garden plans");
		const last = document.querySelector(".bubble.mention");
		ok("header", last.querySelector(".by").textContent === "Nils12:19");
		ok("paragraphs and points", last.querySelectorAll("p").length === 3 && last.querySelectorAll("li").length === 3 && last.textContent.includes("1.<b>First</b>"));
	},
	async actions() {
		await click("inbox");
		await click("done");
		ok("goes to the next", document.querySelector(".line[aria-pressed=true] b").textContent === "Ana");
		await click("later");
		ok("nothing yet", !calls.some((c) => c.startsWith("later")) && has("Tomorrow") && has("Thursday, 09:00"));
		await click("later-tomorrow");
		ok("later", has("comes back at 12:44") && calls.includes("later slack:1 tomorrow") && !get("later-tomorrow"));
		await click("focus");
		ok("focus", has("The focus ends at 11:44.") && has("Stop focus"));
		await click("focus");
		ok("no focus", has("Focus for 1 h"));
		document.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, key: "ArrowDown" }));
		await wait();
		ok("arrow", document.querySelector(".line[aria-pressed=true]").dataset.id === "i-gitlab:1!4");
	},
	async later() {
		await click("inbox");
		await click("later");
		items_change();
		await wait();
		ok("stays open when news comes", get("later-week"));
		await click("later-choose");
		ok("starts with tomorrow", get("on-2027-01-14").getAttribute("aria-pressed") === "true" && has("January 2027") && has("09:00"));
		ok("not in the past", get("on-2027-01-12").disabled && !get("on-2027-01-13").disabled && get("month-back").disabled);
		await click("until-later");
		await click("later-set");
		ok("error: " + last(), last() === "later telegram:1 2027-01-14T09:30" && has("Select a time that is not over.") && get("later-set"));
		await click("month-next");
		ok("next month", has("February 2027") && !get("month-back").disabled);
		await click("on-2027-02-03");
		await click("later-set");
		ok("chosen: " + last(), last() === "later telegram:1 2027-02-03T09:30" && !get("later-set"));
		await click("later");
		await key(document.body, "Escape");
		ok("escape", !get("later-week"));
		await click("later");
		await click("later-choose");
	},
	async latertray() {
		await click("later");
		await click("later-choose");
		await click("on-2027-01-20");
		get("later-set").scrollIntoView();
		await click("later-set");
		ok("tray: " + last(), last() === "later sentry:1 2027-01-20T09:00" && has("comes back"));
		await click("later");
		await click("later-choose");
	},
	async search() {
		const input = document.querySelector("input");
		input.focus();
		input.value = "release 3";
		input.dispatchEvent(new Event("input"));
		await wait();
		ok("search", document.querySelectorAll(".line").length === 11 && document.activeElement === input);
		input.value = "zzz";
		input.dispatchEvent(new Event("input"));
		await wait();
		ok("no match", has("Nothing matches"));
	},
	async fail() {
		ok("failed tool", has("Slack: Run zing doctor in a terminal."));
		await click("open");
		ok("error text", has("zing found no program that opens a browser."));
	},
	async waits() {
		const line = document.querySelector(".checked");
		ok("a tool that waits is no error: " + line.textContent, line.textContent === "Telegram asks Zingatia to wait" && !line.classList.contains("hot"));
	},
	async empty() {
		ok("no items", has("Zingatia has no items yet. To connect a tool, open Rules."));
	},
	async rules() {
		await click("rules");
		ok("title", has("You decide who can interrupt you") && has("One list, at 12:00, 17:00."));
		await click("p-slack-Ana-urgent");
		ok("level", calls.includes('person {"name":"Ana","source":"slack"} urgent') && has("Ana: At once."));
		ok("pressed", document.querySelector('[data-id="p-slack-Ana-urgent"]').getAttribute("aria-pressed") === "true");
		await click("undo");
		ok("undo a choice", calls.includes("undoChoice") && !calls.includes("undo"));
		await click("b-push");
		ok("break", calls.includes("break push true"));
		await click("undo");
		ok("undo a break", calls.includes("break push false"));
		await click("b-digest");
		await click("undo");
		ok("undo keeps the times", calls.includes("break digest false") && calls.includes("digestAt 12:00 true") && last() === "digestAt 17:00 true");
		await click("t-gitlab");
		ok("tool", calls.includes("tool gitlab false"));
		await click("age-7d");
		ok("age", calls.includes("age 7d"));
		await click("agents-write");
		ok("agents", last() === "agentsWrite true" && has("Your agent gets this in its next session."));
		await click("at-login");
		ok("at login", last() === "atLogin true" && get("at-login").getAttribute("aria-checked") === "true");
		await click("undo");
		ok("not at login", last() === "atLogin false");
		await click("d-09:00");
		ok("digest", calls.includes("digestAt 09:00 true"));
		await click("drop-9");
		ok("removed", has("Rule removed.") && has("You have none."));
	},
	async rulesfile() {
		await click("rules");
		ok("file", has("/home/ana/.local/share/zingatia/rules.yaml") && !document.querySelector('[data-id^="w-"]'));
	},
	async rule() {
		await click("rules");
		await click("new-rule");
		ok("window", document.querySelector("dialog[open]"));
		await click("what-person 5");
		await click("source-telegram");
		await click("project-1");
		await click("level-urgent");
		ok("preview", has('"person":5') && has("It fits 2 items now"));
		await click("save-rule");
		ok("saved", calls.some((c) => c.startsWith("saveRule") && c.includes('"priority":"urgent"') && c.includes('"source":"telegram"') && c.includes('"project":1')) && !document.querySelector("dialog"));
		await click("change-9");
		ok("change", document.querySelector('[data-id="what-error"]').getAttribute("aria-pressed") === "true" && has("Change the rule"));
	},
	async switcher() {
		await click("project");
		const rows = [...document.querySelectorAll(".drop [data-id^=project-]")];
		ok("each row has a name: " + rows.map((el) => el.innerText.split("\n")[0]), rows.map((el) => el.innerText.split("\n")[0].trim()).join() === "All projects,Shop,API");
		ok("the count is below the name", rows.every((el) => {
			const name = el.querySelector(".label-of, b").getBoundingClientRect(), count = el.querySelector(".grow > .quiet").getBoundingClientRect();
			return name.height > 0 && count.top >= name.bottom - 1;
		}));
	},
	async longwindow() {
		const box = () => document.querySelector("dialog"), seen = (id) => {
			const r = get(id).getBoundingClientRect(), top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
			return r.top >= 0 && r.bottom <= innerHeight && get(id).contains(top);
		};
		const open = async () => {
			await click("project");
			await click("set-projects");
		};
		await open();
		ok("the window scrolls", box().scrollHeight > box().clientHeight + 200);
		ok("the buttons are in view at the start", seen("ready") && seen("close-window"));
		ok("the focus is in the text field", document.activeElement === get("project-name"));
		box().scrollTop = 400;
		await wait();
		ok("the buttons are in view after a scroll", seen("ready") && seen("close-window"));
		await click("close-window");
		ok("the cross closes it", !box());
		await open();
		await key(get("project-name"), "Escape");
		ok("escape closes it", !box());
		await open();
		box().dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, clientX: 5, clientY: 5 }));
		await wait();
		ok("a click next to it closes it", !box());
		await click("calendar");
		await click("goals");
		box().dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, clientX: 5, clientY: 5 }));
		await wait();
		ok("a click next to the goals does not lose them", box());
		await click("goal-projects");
		await key(get("project-name"), "Escape");
		ok("escape closes only the window on top", document.querySelectorAll("dialog").length === 1);
		await click("cancel");
		await open();
		box().scrollTop = 300;
	},
	async projects() {
		await click("project");
		ok("list", has("All projects") && has("Set up projects"));
		await click("project-1");
		ok("only this project", document.querySelector(".now h2").textContent === "Answer Ana" && document.querySelector(".menu .count").textContent === "2");
		showItem("sentry:1");
		await wait();
		ok("shows an item of another project", document.querySelector(".line[aria-pressed=true] b").textContent === "Payments time out again");
		await click("project");
		await click("set-projects");
		await click("put-sentry-api-1");
		ok("put", calls.includes('put {"name":"api","source":"sentry"} 1'));
		await click("add-project");
		ok("error", has("Give the project a name with 1 to 60 letters."));
		const input = document.querySelector("dialog input");
		input.value = "Website";
		input.dispatchEvent(new Event("input"));
		await click("add-project");
		ok("added", calls.includes("addProject Website") && document.querySelector('[aria-label="Website"]') && document.querySelector("dialog input").value === "");
	},
	async suggest() {
		await click("project");
		await click("set-projects");
		ok("groups", has("Zingatia found some groups from the names: Shop, Api."));
		await click("suggest");
		ok("suggest", calls.includes("suggestProjects"));
	},
	async names() {
		await click("rules");
		await click("p-telegram-Rosa Lim-names");
		await click("join-slack-Ana");
		ok("join", calls.includes('join {"name":"Rosa Lim","source":"telegram"} {"name":"Ana","source":"slack"}'));
		await click("ready");
		ok("closed", !document.querySelector("dialog"));
		await click("inbox");
		await click("client");
		ok("client", calls.includes('client {"name":"Rosa Lim","source":"telegram"} true') && document.querySelector(".tag"));
		await click("sender-fyi");
		ok("level in the inbox", calls.includes('person {"name":"Rosa Lim","source":"telegram"} fyi'));
	},
	async digest() {
		document.hasFocus = () => true;
		ok("the line counts the items that are left", get("digest").textContent.includes("Digest, 12:00: 3 new for information"));
		ok("it is no work", get("inbox").querySelector(".count").textContent === "5" && !calls.some((c) => c.startsWith("digestOpened")));
		await click("digest");
		const names = [...document.querySelectorAll(".line b")].map((b) => b.textContent);
		ok("the digest comes first: " + names.slice(0, 4), names.slice(0, 4).join() === "Release 30,Release 7,Nils,Release 0" && names.length === 41 && has("New in the digest, 12:00"));
		ok("opened one time", calls.filter((c) => c === "digestOpened 2027-01-13T12:00:04Z").length === 1);
		if (innerWidth < 760) {
			await click("i-github:7");
			ok("one item", !has("New in the digest, 12:00") && has("Release 7"));
			await click("to-list");
			ok("back to the list", has("New in the digest, 12:00"));
			await key(document.body, "ArrowUp");
		}
		await key(document.body, "ArrowDown");
		await key(document.body, "ArrowDown");
		ok("the keys follow the list", document.querySelector(".line[aria-pressed=true] b").textContent === "Nils");
		await click("dashboard");
		await wait();
		ok("the line is gone", !get("digest"));
		showItem("digest");
		await wait();
		ok("the notification opens it", get("lane-fyi").getAttribute("aria-pressed") === "true" && has("New in the digest, 12:00"));
		document.querySelector(".rows").scrollTo(0, 900);
		showItem("digest");
		await wait();
		ok("back to the top", document.querySelector(".rows").scrollTop === 0);
	},
	async digeststart() {
		await wait(200);
		ok("the app starts with the digest", has("New in the digest, 12:00") && get("lane-fyi").getAttribute("aria-pressed") === "true");
	},
	async idle() {
		ok("says that nothing runs", has("Zingatia does not run in the background"));
		await click("background");
		ok("starts it", calls.includes("runBackground") && !has("Zingatia does not run in the background"));
	},
	async calempty() {
		await click("calendar");
		await click("no-time");
		ok("nothing to plan", has("All your work has a time."));
	},
	async setup() {
		ok("welcome", has("Only the things that need you.") && has("Example") && document.querySelector(".shell").hidden);
		await click("setup-start");
		await click("setup-back");
		ok("back to the welcome page", get("setup-start") && !get("setup-home"));
		await click("setup-start");
		ok("no tool, no way on", get("setup-next").disabled);
		await click("tool-sentry");
		ok("code", has("ABCD-1234") && has("https://sentry.example/activate"));
		await click("setup-stop");
		ok("stopped", has("You stopped the login.") && last() === "stopConnect");
		await click("setup-other");
		await click("tool-telegram");
		ok("warning", has("Telegram has no read-only access."));
		type("field-TELEGRAM_APP_ID", "7");
		await click("setup-page");
		ok("page: " + last(), last() === 'openPage telegram {"TELEGRAM_APP_ID":"7"}' && get("field-TELEGRAM_APP_ID").value === "7");
		ok("secret", get("field-TELEGRAM_APP_HASH").type === "password");
		await click("setup-connect");
		type("ask-phone", "12");
		await click("setup-answer");
		ok("again", has("Start the number with +"));
		type("ask-phone", "+255712345678");
		await click("setup-answer");
		type("ask-code", "123");
		await click("setup-answer");
		ok("telegram connected", has("1 tool connected.") && !get("setup-next").disabled);
		ok("nothing read yet", has("Zingatia must run in the background"));
		await click("background");
		ok("reading", has("Zingatia reads your tools now.") && !get("background"));
		await click("tool-gitlab");
		await wait(1400);
		ok("two tools", has("2 tools connected.") && has("Payments time out again"));
		await click("setup-next");
		ok("groups", has("Are these your projects?") && has("acme/shop") && has("Not in a project"));
		await click("setup-next");
		ok("saved the groups", calls.includes("suggestProjects") && has("Who can interrupt you?"));
		await click("s-slack-Ana-urgent");
		ok("level", calls.includes('person {"name":"Ana","source":"slack"} urgent'));
		await click("s-errors-for_you");
		ok("errors", calls.includes("work regressed on production for_you"));
		await click("setup-next");
		ok("ready", has("2 things need you now."));
		ok("asks first", has("Start Zingatia when you log in?") && get("setup-login").getAttribute("aria-checked") === "false" && !calls.some((c) => c.startsWith("atLogin")));
		ok("the question comes before the button", get("setup-login").getBoundingClientRect().bottom < get("setup-finish").getBoundingClientRect().top - 8);
		await click("setup-login");
		ok("yes", last() === "atLogin true" && get("setup-login").getAttribute("aria-checked") === "true");
		await click("setup-agents");
		ok("the command comes first", has("codex mcp add zing -- /opt/zing mcp") && !calls.some((c) => c.startsWith("addToAgent")));
		await click("agent-opencode");
		await click("agent-add");
		ok("agent", calls.includes("addToAgent opencode") && has("Start a new session there"));
		await click("setup-finish");
		ok("dashboard", !document.querySelector(".setup") && !document.querySelector(".shell").hidden && has("Tasks today"));
	},
	async setuptools() {
		await click("rules");
		await click("login-gitlab");
		ok("log in again", has("Connect GitLab") && get("setup-connect").textContent === "Log in again");
		await click("setup-token");
		type("field-GITLAB_TOKEN", "bad");
		await click("setup-connect");
		ok("error", has("401 Unauthorized") && get("field-GITLAB_TOKEN").value === "bad");
		type("field-GITLAB_TOKEN", "");
		await click("setup-connect");
		ok("an empty form is no browser login: " + last(), last() === 'connect gitlab {"GITLAB_URL":"","GITLAB_TOKEN":""}');
		await click("login-gitlab");
		await click("setup-other");
		await click("setup-ready");
		ok("back on the rules", has("You decide who can interrupt you"));
	},
	async setuphome() {
		await click("setup-start");
		await click("tool-sentry");
		ok("a login waits", has("ABCD-1234"));
		await click("setup-home");
		ok("the login stops", calls.includes("stopConnect"));
		ok("home", !document.querySelector(".setup") && !document.querySelector(".shell").hidden);
	},
	async setuprules() {
		await click("rules");
		await click("login-gitlab");
		ok("the way back has a name", get("setup-home").textContent === "Back to Rules");
		await click("setup-other");
		await click("setup-back");
		ok("back on the rules", !document.querySelector(".setup") && has("You decide who can interrupt you"));
	},
	async setupwelcome() {
		ok("the button is near the text", get("setup-start").getBoundingClientRect().bottom < innerHeight * 0.75);
	},
	async setupshot() {
		if (new URLSearchParams(location.search).has("light")) document.documentElement.dataset.theme = "light";
		const [n, tool] = new URLSearchParams(location.search).get("at").split("-");
		await click("setup-start");
		if (n === "0") return;
		if (n !== "1") {
			await click("tool-gitlab");
			await click("background");
			await click("tool-gitlab");
			await click("setup-connect");
			await wait(1400);
		}
		if (tool) await click("tool-" + tool);
		for (let i = 1; i < Number(n); i++) await click("setup-next");
		if (n === "4") await click("setup-agents");
	},
	async tray() {
		ok("three more", document.querySelectorAll(".row").length === 3 && has("1 more can wait"));
		await click("n-telegram:1");
		await click("window");
		ok("window", calls.includes("show telegram:1") && calls.includes("show "));
		await click("done");
		ok("next", document.querySelector(".now h2").textContent === "Answer Rosa Lim");
	},
};
// On a busy computer, the styles can come after this module.
if (document.readyState !== "complete") await new Promise((done) => addEventListener("load", done));
await wait(150);
readable("the start");
await checks[new URLSearchParams(location.search).get("check")]();
const wide = document.documentElement.scrollWidth - document.documentElement.clientWidth;
ok(`${wide} px too wide`, wide <= 0);
// These parts scroll or cut their content, so the page itself does not get wider.
for (const el of document.querySelectorAll(".setup, .setup li, .setup .entry, .setup .bundle, .reports .panel, .reports .entry, .heat")) {
	const box = el.closest(".yours, .left, .setup, .panel").getBoundingClientRect();
	ok(`${el.className || el.tagName} is too wide`, el.scrollWidth <= el.clientWidth + 1 && el.getBoundingClientRect().right <= box.right + 1);
}
const result = document.createElement("pre");
result.id = "result";
result.hidden = true;
result.textContent = problems.join("; ") || "ok";
document.body.append(result);
