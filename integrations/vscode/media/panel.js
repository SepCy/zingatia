// Draws the list in the side panel. Other people write the text of an item, so this file adds text
// only with textContent. The test fails when this file uses HTML from a string.
(function () {
	const vscode = acquireVsCodeApi()
	const lanes = [
		{ id: "urgent", name: "Urgent" },
		{ id: "for_you", name: "For you" },
		{ id: "fyi", name: "For information" },
	]
	const noteFor = 8000
	const pageSize = 50
	// The lanes start in this state each time the page loads. A long lane for information must not push the others away.
	const open = { for_you: true, fyi: false, urgent: true }
	const fullBody = {}
	const reasons = {}
	const shown = { for_you: pageSize, fyi: pageSize, urgent: pageSize }
	let picked = (vscode.getState() || {}).picked || ""
	let state = null
	let timer = 0

	addEventListener("message", (event) => receive(event.data))
	addEventListener("keydown", onKey)
	byId("undo").addEventListener("click", () => {
		byId("note").hidden = true
		send("undo")
	})
	send("ready")

	function receive(message) {
		switch (message.type) {
			case "note":
				note(message.text, message.undo)
				break
			case "reason":
				reasons[message.key] = message.text
				draw()
				break
			case "state":
				state = message.state
				draw()
				break
		}
	}

	function onKey(event) {
		const actions = { d: "done", l: "later", o: "open" }
		const item = pickedItem()
		if (!item || event.ctrlKey || event.metaKey || event.altKey || !actions[event.key]) {
			return
		}
		act(actions[event.key], item)
	}

	function draw() {
		const list = byId("list")
		list.replaceChildren()
		if (!state) {
			return
		}
		switch (state.kind) {
			case "error":
				list.append(blank("Zingatia has a problem.", state.message))
				break
			case "items":
				drawItems(list)
				break
			case "missing":
				list.append(missing())
				break
		}
	}

	function drawItems(list) {
		const need = state.items.filter((item) => item.priority !== "fyi")
		if (need.length === 0) {
			const rest = state.items.length > 0
			list.append(blank("Nothing needs you now.", rest ? "The items for information wait for the digest." : "Zingatia tells you when something comes."))
		}
		for (const lane of lanes) {
			const rows = state.items.filter((item) => item.priority === lane.id)
			if (rows.length > 0) {
				list.append(laneHead(lane, rows.length), ...(open[lane.id] ? lanePage(lane, rows) : []))
			}
		}
		if (!state.full) {
			list.append(el("p", "foot", "This version of zing hides the text of mail and chats. Install a newer version of Zingatia to see it."))
		}
		if (state.hidden > 0) {
			list.append(el("p", "foot", state.hidden === 1 ? "1 more item is hidden from programs. Run zing in a terminal to see it." : state.hidden + " more items are hidden from programs. Run zing in a terminal to see them."))
		}
	}

	function laneHead(lane, count) {
		const head = el("button", "lane " + lane.id)
		head.type = "button"
		head.setAttribute("aria-expanded", String(open[lane.id]))
		head.append(el("span", "arrow", open[lane.id] ? "▾" : "▸"), el("span", "", lane.name), el("span", "n", String(count)))
		head.addEventListener("click", () => {
			open[lane.id] = !open[lane.id]
			draw()
		})
		return head
	}

	function lanePage(lane, rows) {
		const page = rows.slice(0, shown[lane.id]).map(row)
		if (rows.length > shown[lane.id]) {
			const more = el("button", "show-more", "Show " + pageSize + " more")
			more.type = "button"
			more.addEventListener("click", () => {
				shown[lane.id] += pageSize
				draw()
			})
			page.push(more)
		}
		return page
	}

	function row(item) {
		const selected = item.key === picked
		const box = el("div", "item " + item.priority + (selected ? " sel" : ""))
		const head = el("button", "head")
		head.type = "button"
		head.setAttribute("aria-expanded", String(selected))
		const dot = el("span", item.isNew ? "dot" : "")
		if (item.isNew) {
			dot.title = "New"
		}
		// The logo is a picture of the CSS file. The text below the title has the name of the source for a screen reader.
		const logo = el("span", item.logo ? "logo logo-" + item.logo : "logo")
		logo.setAttribute("aria-hidden", "true")
		head.append(logo, el("b", "", item.title), dot, el("small", "", item.meta))
		head.addEventListener("click", () => pick(selected ? "" : item.key))
		box.append(head)
		if (selected) {
			box.append(more(item))
		}
		return box
	}

	function pick(key) {
		picked = key
		save()
		if (key && reasons[key] === undefined) {
			send("explain", key)
		}
		draw()
	}

	function more(item) {
		const box = el("div", "more")
		if (item.body) {
			box.append(...body(item))
		}
		if (reasons[item.key]) {
			box.append(el("p", "why", reasons[item.key]))
		}
		const acts = el("div", "acts")
		const openButton = button("Open", "o", "main-act", () => act("open", item))
		if (!item.canOpen) {
			openButton.disabled = true
			openButton.title = "This item has no link that the extension can open."
		}
		acts.append(openButton, button("Done", "d", "", () => act("done", item)), button("Later", "l", "", () => act("later", item)))
		box.append(acts)
		return box
	}

	function body(item) {
		if (item.bodyStart === item.body) {
			return [el("p", "body", item.body)]
		}
		const full = fullBody[item.key] === true
		const toggle = el("button", "link toggle", full ? "Show less" : "Show all")
		toggle.type = "button"
		toggle.setAttribute("aria-expanded", String(full))
		toggle.addEventListener("click", () => {
			fullBody[item.key] = !full
			draw()
		})
		return [el("p", full ? "body full" : "body", full ? item.body : item.bodyStart), toggle]
	}

	function act(action, item) {
		if (action === "open" && !item.canOpen) {
			return
		}
		if (action !== "open") {
			picked = ""
			save()
		}
		send(action, item.key)
	}

	function missing() {
		const box = blank("Zingatia is not on this computer.", "The extension shows the list of the zing program. Install it in a terminal:")
		const acts = el("div", "acts")
		const guide = el("button", "link", "Read the install guide")
		guide.type = "button"
		guide.addEventListener("click", () => send("guide"))
		acts.append(button("Copy the commands", "", "main-act", () => send("copy")), button("Set the path of zing", "", "", () => send("setPath")))
		box.append(el("pre", "", state.commands), acts, guide)
		if (state.tried.length > 0) {
			box.append(el("p", "foot", "The extension looked for: " + state.tried.join(", ")))
		}
		return box
	}

	function blank(title, text) {
		const box = el("div", "blank")
		box.append(el("h2", "", title), el("p", "", text))
		return box
	}

	function button(name, key, cls, run) {
		const b = el("button", cls, name)
		b.type = "button"
		if (key) {
			b.append(el("kbd", "", key))
		}
		b.addEventListener("click", run)
		return b
	}

	function note(text, undo) {
		clearTimeout(timer)
		byId("noteText").textContent = text
		byId("undo").hidden = !undo
		byId("note").hidden = false
		timer = setTimeout(() => {
			byId("note").hidden = true
		}, noteFor)
	}

	function pickedItem() {
		return state && state.kind === "items" ? state.items.find((item) => item.key === picked) : undefined
	}

	function save() {
		vscode.setState({ picked })
	}

	function send(type, key) {
		vscode.postMessage({ key, type })
	}

	function byId(id) {
		return document.getElementById(id)
	}

	function el(tag, cls, text) {
		const e = document.createElement(tag)
		if (cls) {
			e.className = cls
		}
		if (text != null) {
			e.textContent = text
		}
		return e
	}
})()
