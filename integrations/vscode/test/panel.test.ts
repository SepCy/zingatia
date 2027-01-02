// Runs media/panel.js with a small false page, because the tests cannot start a real editor.
import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { join } from "node:path"
import { test } from "node:test"
import { runInNewContext } from "node:vm"
import { PageState, pageState } from "../src/run"
import { parseItems, preview } from "../src/zing"

const folder = join(__dirname, "..", "..")
const script = readFileSync(join(folder, "media", "panel.js"), "utf8")
const items = parseItems(readFileSync(join(folder, "test", "items.json"), "utf8"))
const list: PageState = pageState({ counts: { forYou: 1, fyi: 1, urgent: 1 }, full: true, hidden: 0, items, kind: "items" })

class Element {
  attributes: Record<string, string> = {}
  children: Element[] = []
  className = ""
  disabled = false
  hidden = false
  listeners: Record<string, () => void> = {}
  textContent = ""
  title = ""
  type = ""

  constructor(readonly tag: string) {}

  addEventListener(name: string, run: () => void): void {
    this.listeners[name] = run
  }

  append(...children: Element[]): void {
    this.children.push(...children)
  }

  click(): void {
    this.listeners.click()
  }

  replaceChildren(...children: Element[]): void {
    this.children = children
  }

  setAttribute(name: string, value: string): void {
    this.attributes[name] = value
  }
}

interface Page {
  ids: Record<string, Element>
  key(key: string): void
  receive(message: unknown): void
  sent: { key?: string; type: string }[]
}

function start(saved?: unknown): Page {
  const ids: Record<string, Element> = { list: new Element("div"), note: new Element("div"), noteText: new Element("span"), undo: new Element("button") }
  const handlers: Record<string, (event: unknown) => void> = {}
  const sent: Page["sent"] = []
  runInNewContext(script, {
    acquireVsCodeApi: () => ({ getState: () => saved, postMessage: (message: Page["sent"][0]) => sent.push({ ...message }), setState: () => undefined }),
    addEventListener: (name: string, run: (event: unknown) => void) => (handlers[name] = run),
    clearTimeout: () => undefined,
    document: { createElement: (tag: string) => new Element(tag), getElementById: (id: string) => ids[id] },
    setTimeout: () => 0,
  })
  return { ids, key: (key) => handlers.keydown({ key }), receive: (data) => handlers.message({ data }), sent }
}

function all(element: Element): Element[] {
  return [element, ...element.children.flatMap(all)]
}

function texts(element: Element): string[] {
  return all(element)
    .map((e) => e.textContent)
    .filter((text) => text !== "")
}

function find(element: Element, text: string): Element {
  const found = all(element).find((e) => e.textContent === text)
  assert.ok(found, `the page has no element with the text ${text}`)
  return found
}

test("the page asks for the state when it starts", () => {
  assert.deepEqual(start().sent, [{ key: undefined, type: "ready" }])
})

test("the list shows the lanes, and the text of other people stays text", () => {
  const page = start()
  page.receive({ state: list, type: "state" })
  assert.deepEqual(texts(page.ids.list), [
    "▾", "Urgent", "1",
    "TypeError: <b>order.total</b> is undefined", "Sentry · bakery-shop · 4m",
    "▾", "For you", "1",
    "Private message", "Slack · 2h",
    "▸", "For information", "1",
  ])
  assert.ok(all(page.ids.list).every((e) => ["b", "button", "div", "small", "span"].includes(e.tag)))
  const logos = all(page.ids.list).filter((e) => e.className.startsWith("logo"))
  assert.deepEqual(logos.map((e) => e.className), ["logo logo-sentry", "logo logo-slack"])
  assert.ok(logos.every((e) => e.attributes["aria-hidden"] === "true" && e.textContent === ""))
})

test("a selected item shows its text, its reason and the three buttons", () => {
  const page = start()
  page.receive({ state: list, type: "state" })
  all(page.ids.list).find((e) => e.className === "head")?.click()
  assert.deepEqual(page.sent.at(-1), { key: "sentry:SHOP-2AF", type: "explain" })
  page.receive({ key: "sentry:SHOP-2AF", text: 'Your rule "errors" makes this urgent.', type: "reason" })
  const shown = texts(page.ids.list)
  assert.ok(shown.includes("<img src=x onerror=alert(1)> order.total is undefined"))
  assert.ok(shown.includes('Your rule "errors" makes this urgent.'))
  assert.equal(find(page.ids.list, "Open").disabled, false)
  find(page.ids.list, "Later").click()
  assert.deepEqual(page.sent.at(-1), { key: "sentry:SHOP-2AF", type: "later" })
})

test("the keys o, d and l act on the selected item only", () => {
  const page = start()
  page.receive({ state: list, type: "state" })
  page.key("d")
  assert.equal(page.sent.length, 1)
  all(page.ids.list).filter((e) => e.className === "head")[1].click()
  assert.equal(find(page.ids.list, "Open").disabled, true)
  page.key("o")
  assert.deepEqual(page.sent.at(-1), { key: "slack:D042", type: "explain" })
  page.key("d")
  assert.deepEqual(page.sent.at(-1), { key: "slack:D042", type: "done" })
  page.key("d")
  assert.equal(page.sent.filter((message) => message.type === "done").length, 1)
})

test("the page tells when nothing waits, and how many items are hidden", () => {
  const page = start()
  page.receive({ state: { full: true, hidden: 0, items: [], kind: "items" }, type: "state" })
  assert.deepEqual(texts(page.ids.list), ["Nothing needs you now.", "Zingatia tells you when something comes."])
  page.receive({ state: { full: false, hidden: 2, items: list.kind === "items" ? list.items.slice(2) : [], kind: "items" }, type: "state" })
  assert.deepEqual(texts(page.ids.list), [
    "Nothing needs you now.", "The items for information wait for the digest.",
    "▸", "For information", "1",
    "This version of zing hides the text of mail and chats. Install a newer version of Zingatia to see it.",
    "2 more items are hidden from programs. Run zing in a terminal to see them.",
  ])
})

function many(count: number, priority: string) {
  return Array.from({ length: count }, (_, n) => ({ body: "", bodyStart: "", canOpen: false, isNew: false, key: `${priority}:${n}`, logo: "", meta: "", priority, title: `${priority} ${n}` }))
}

function rows(page: Page): number {
  return all(page.ids.list).filter((e) => e.className === "head").length
}

test("the lane for information starts closed, also after a saved state that opened it", () => {
  const page = start({ open: { for_you: false, fyi: true, urgent: false }, picked: "" })
  page.receive({ state: { full: true, hidden: 0, items: [...many(2, "for_you"), ...many(612, "fyi")], kind: "items" }, type: "state" })
  assert.deepEqual(texts(page.ids.list), ["▾", "For you", "2", "for_you 0", "for_you 1", "▸", "For information", "612"])
})

test("a lane shows 50 rows, and a button shows 50 more", () => {
  const page = start()
  page.receive({ state: { full: true, hidden: 0, items: [...many(50, "urgent"), ...many(120, "for_you")], kind: "items" }, type: "state" })
  assert.equal(rows(page), 100)
  assert.ok(texts(page.ids.list).includes("120"))
  assert.equal(all(page.ids.list).filter((e) => e.textContent === "Show 50 more").length, 1)
  find(page.ids.list, "Show 50 more").click()
  assert.equal(rows(page), 150)
  find(page.ids.list, "Show 50 more").click()
  assert.equal(rows(page), 170)
  assert.equal(all(page.ids.list).some((e) => e.textContent === "Show 50 more"), false)
})

test("the page shows the install commands when zing is absent", () => {
  const page = start()
  page.receive({ state: pageState({ kind: "missing", tried: ["zing", "/home/ana/.local/bin/zing"] }), type: "state" })
  const shown = texts(page.ids.list)
  assert.equal(shown[0], "Zingatia is not on this computer.")
  assert.ok(shown.some((text) => text.includes("sh install.sh")))
  assert.ok(shown.includes("The extension looked for: zing, /home/ana/.local/bin/zing"))
  find(page.ids.list, "Copy the commands").click()
  find(page.ids.list, "Set the path of zing").click()
  find(page.ids.list, "Read the install guide").click()
  assert.deepEqual(page.sent.slice(1).map((message) => message.type), ["copy", "setPath", "guide"])
})

test("the page shows an error of zing and a note with Undo", () => {
  const page = start()
  page.receive({ state: { kind: "error", message: "zing: the settings file has an error." }, type: "state" })
  assert.deepEqual(texts(page.ids.list), ["Zingatia has a problem.", "zing: the settings file has an error."])
  page.receive({ text: "Zingatia marked the item as done.", type: "note", undo: true })
  assert.equal(page.ids.noteText.textContent, "Zingatia marked the item as done.")
  assert.equal(page.ids.note.hidden, false)
  assert.equal(page.ids.undo.hidden, false)
  page.ids.undo.click()
  assert.deepEqual(page.sent.at(-1), { key: undefined, type: "undo" })
  assert.equal(page.ids.note.hidden, true)
})

test("a long text shows its start with Show all, and the full text with Show less", () => {
  const long = "<i>Hello</i> Ana. " + "The invoice export has a wrong total. ".repeat(9) + "Thanks."
  const rows = [
    { body: long, bodyStart: preview(long), canOpen: false, isNew: false, key: "mail:1", meta: "", priority: "urgent", title: "Long" },
    { body: "A short text.", bodyStart: "A short text.", canOpen: false, isNew: false, key: "mail:2", meta: "", priority: "urgent", title: "Short" },
  ]
  const page = start()
  const shownBody = () => all(page.ids.list).find((e) => e.className.startsWith("body"))
  page.receive({ state: { full: true, hidden: 0, items: rows, kind: "items" }, type: "state" })
  const heads = () => all(page.ids.list).filter((e) => e.className === "head")
  heads()[0].click()
  assert.equal(shownBody()?.textContent, preview(long))
  assert.ok(preview(long).endsWith("…") && preview(long).length < long.length)
  assert.equal(shownBody()?.className, "body")
  assert.equal(find(page.ids.list, "Show all").attributes["aria-expanded"], "false")
  find(page.ids.list, "Show all").click()
  assert.equal(shownBody()?.textContent, long)
  assert.equal(shownBody()?.className, "body full")
  assert.equal(shownBody()?.tag, "p")
  assert.equal(find(page.ids.list, "Show less").attributes["aria-expanded"], "true")
  find(page.ids.list, "Show less").click()
  assert.equal(shownBody()?.textContent, preview(long))
  heads()[1].click()
  assert.equal(shownBody()?.textContent, "A short text.")
  assert.equal(all(page.ids.list).some((e) => e.textContent === "Show all" || e.textContent === "Show less"), false)
})
