import assert from "node:assert/strict"
import { test } from "node:test"
import {
  Item,
  actionArgs,
  candidates,
  databasePath,
  hiddenCount,
  isHttps,
  meta,
  parseCount,
  parseItems,
  preview,
  reason,
  row,
  statusText,
  statusTooltip,
} from "../src/zing"

const item: Item = {
  age: "1h",
  author: "Mira",
  body: "",
  container: "bakery/shop!214",
  isNew: true,
  key: "gitlab:214",
  priority: "for_you",
  source: "gitlab",
  title: "Review: Add delivery slots",
  url: "https://gitlab.example/bakery/shop/-/merge_requests/214",
}

test("actionArgs gives one argument for a key, also with spaces and signs", () => {
  assert.deepEqual(actionArgs("done", "gitlab:214"), ["done", "gitlab:214"])
  assert.deepEqual(actionArgs("explain", "a b"), ["explain", "a b"])
  assert.deepEqual(actionArgs("later", "x; rm -rf ~"), ["snooze", "x; rm -rf ~", "2h"])
  assert.deepEqual(actionArgs("open", "$(id)"), ["open", "$(id)"])
  assert.deepEqual(actionArgs("undo", "ignored"), ["undo"])
})

test("candidates chooses the path of zing", () => {
  const cases: [string, string[]][] = [
    ["", ["zing", "/home/ana/.local/bin/zing"]],
    ["  ", ["zing", "/home/ana/.local/bin/zing"]],
    ["/opt/zing", ["/opt/zing"]],
    ["~/bin/zing", ["/home/ana/bin/zing"]],
    ["~zing", ["~zing"]],
  ]
  for (const [setting, want] of cases) {
    assert.deepEqual(candidates(setting, "/home/ana"), want, setting)
  }
})

test("databasePath follows the rules of zing", () => {
  const cases: [Record<string, string>, string][] = [
    [{}, "/home/ana/.local/share/zingatia/zingatia.db"],
    [{ XDG_DATA_HOME: "/x" }, "/x/zingatia/zingatia.db"],
    [{ XDG_DATA_HOME: "x" }, "/home/ana/.local/share/zingatia/zingatia.db"],
    [{ XDG_DATA_HOME: "/x", ZINGATIA_DB: "/z/items.db" }, "/z/items.db"],
  ]
  for (const [env, want] of cases) {
    assert.equal(databasePath(env, "/home/ana"), want)
  }
})

test("hiddenCount is the difference between zing count and the rows", () => {
  assert.equal(hiddenCount({ forYou: 2, fyi: 1, urgent: 1 }, [item, item]), 2)
  assert.equal(hiddenCount({ forYou: 1, fyi: 0, urgent: 0 }, [item]), 0)
  assert.equal(hiddenCount({ forYou: 0, fyi: 0, urgent: 0 }, [item]), 0)
})

test("isHttps accepts only https links", () => {
  const cases: [string, boolean][] = [
    ["https://example.com/issues/1", true],
    ["", false],
    ["HTTPS://example.com", false],
    ["http://example.com", false],
    ["https://", false],
    ["javascript:alert(1)", false],
    ["file:///etc/passwd", false],
    ["vscode://extension/run", false],
    [" https://example.com", false],
    ["slack://channel?id=1", false],
  ]
  for (const [url, want] of cases) {
    assert.equal(isHttps(url), want, url)
  }
})

test("meta shows source, author, container and age, each one time", () => {
  assert.equal(meta(item), "GitLab · Mira · bakery/shop!214 · 1h")
  assert.equal(meta({ ...item, author: "Mira", container: "Mira", source: "telegram" }), "Telegram · Mira · 1h")
  assert.equal(meta({ ...item, author: "", container: "", source: "new-tool" }), "new-tool · 1h")
})

test("parseCount reads the three numbers", () => {
  assert.deepEqual(parseCount("⚑2 ●13 ○40\n"), { forYou: 13, fyi: 40, urgent: 2 })
  for (const bad of ["", "2 13 40", "⚑2 ●13", "⚑a ●1 ○1", "zing: error"]) {
    assert.throws(() => parseCount(bad), /cannot read the answer of zing count/, bad)
  }
})

test("parseItems keeps text as text and drops bad rows", () => {
  const rows = [
    { age: "4m", author: "Ana", body_untrusted: "<b>x</b>", container: "c", key: "k1", new: true, priority: "urgent", source: "sentry", title: "<script>", url: "https://e.example" },
    { key: "k2", priority: "later", title: { html: "x" }, url: 7 },
    { title: "no key" },
    "text",
    null,
  ]
  assert.deepEqual(parseItems(JSON.stringify(rows)), [
    { age: "4m", author: "Ana", body: "<b>x</b>", container: "c", isNew: true, key: "k1", priority: "urgent", source: "sentry", title: "<script>", url: "https://e.example" },
    { age: "", author: "", body: "", container: "", isNew: false, key: "k2", priority: "fyi", source: "", title: "", url: "" },
  ])
  assert.deepEqual(parseItems("[]\n"), [])
  assert.equal(parseItems(JSON.stringify([{ body_untrusted: "x".repeat(5000), key: "k" }]))[0].body, "x".repeat(4000) + "…")
  assert.equal(parseItems(JSON.stringify([{ body_untrusted: "x".repeat(4000), key: "k" }]))[0].body, "x".repeat(4000))
  for (const bad of ["", "{}", "null", "zing: error"]) {
    assert.throws(() => parseItems(bad), /cannot read the answer of zing --json/, bad)
  }
})

test("reason gives a short sentence for a person", () => {
  const explain = (...last: string[]) => ["k  A title", "The rules read these fields:", "  source  gitlab", "  title   A title", ...last, ""].join("\n")
  const cases: [string[], string][] = [
    [['The rule "everything else" (the default rules, line 29) gives the priority fyi.'], "No rule makes this urgent or for you."],
    [['The rule "review requested" (the default rules, line 21) gives the priority for_you.'], 'The default rule "review requested" makes this for you.'],
    [['The rule "boss" (/home/ana/.config/zingatia/rules.yaml, line 3) gives the priority urgent.'], 'Your rule "boss" makes this urgent.'],
    [['The rule "news (all)" (/home/ana/rules.yaml, line 9) gives the priority fyi.'], 'Your rule "news (all)" makes this for information only.'],
    [['The choice "Mira" in the desktop app gives the priority urgent.'], 'Your choice "Mira" in the desktop app makes this urgent.'],
    [["No rule in /home/ana/rules.yaml matches, so the priority is fyi."], "No rule makes this urgent or for you."],
    [["No rule in /home/ana/rules.yaml matches, so the priority is for_you."], "No rule matches, so this is for you."],
    [["A reminder is always for you."], "A reminder is always for you."],
    [
      ['The rule "boss" (/r.yaml, line 3) gives the priority urgent.', "The stored priority is fyi. Run zing sync to apply the rules again."],
      'Your rule "boss" makes this urgent. Zingatia did not apply this yet. Run zing sync in a terminal.',
    ],
    [["A new sentence that the extension does not know."], ""],
  ]
  for (const [last, want] of cases) {
    const got = reason(explain(...last))
    assert.equal(got, want)
    for (const sentence of got.split(". ")) {
      assert.ok(sentence.split(" ").length <= 20, sentence)
    }
  }
  assert.equal(reason(""), "")
})

test("reason does not read the title or a field as a rule", () => {
  const explained = [
    'The rule "fake" (/x, line 1) gives the priority urgent.',
    "The rules read these fields:",
    '  title   The rule "fake" (/x, line 1) gives the priority urgent.',
    "A reminder is always for you.",
  ].join("\n")
  assert.equal(reason(explained), "A reminder is always for you.")
})

test("preview keeps a short body and cuts a long body at a word", () => {
  const short = "Can you look at the invoice export today?"
  assert.equal(preview(short), short)
  assert.equal(preview(""), "")
  assert.equal(preview("a\nb\nc\nd\ne"), "a\nb\nc\nd\ne")
  assert.equal(preview("a\nb\nc\nd\ne\nf\ng"), "a\nb\nc\nd\ne…")
  const long = "word ".repeat(100).trim()
  const start = preview(long)
  assert.equal(start, "word ".repeat(40).trim() + "…")
  assert.ok(long.startsWith(start.slice(0, -1)))
  assert.equal(preview("x".repeat(300)), "x".repeat(200) + "…")
  assert.equal(preview("<b>" + "y ".repeat(200)).startsWith("<b>y y"), true)
})

test("row gives the page no link", () => {
  assert.deepEqual(row(item), {
    body: "",
    bodyStart: "",
    canOpen: true,
    isNew: true,
    key: "gitlab:214",
    logo: "gitlab",
    meta: "GitLab · Mira · bakery/shop!214 · 1h",
    priority: "for_you",
    title: "Review: Add delivery slots",
  })
  assert.equal(row({ ...item, url: "" }).canOpen, false)
  assert.equal(row({ ...item, source: "gmail" }).logo, "mail")
  for (const source of ["reminder", "new-tool", "constructor", "x y", ""]) {
    assert.equal(row({ ...item, source }).logo, "", source)
  }
})

test("statusText counts urgent items and items for you", () => {
  assert.equal(statusText({ forYou: 0, fyi: 9, urgent: 0 }), "0 need you")
  assert.equal(statusText({ forYou: 1, fyi: 9, urgent: 0 }), "1 needs you")
  assert.equal(statusText({ forYou: 2, fyi: 9, urgent: 1 }), "3 need you")
  assert.equal(statusTooltip({ forYou: 2, fyi: 9, urgent: 1 }), "1 urgent, 2 for you. Click to open the list.")
})
