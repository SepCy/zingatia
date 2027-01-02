// The logic that needs no editor: what zing prints, which program to start, and which arguments it gets.
import { isAbsolute, join } from "node:path"

export type Action = "done" | "explain" | "later" | "open" | "undo"

export type Priority = "for_you" | "fyi" | "urgent"

export interface Counts {
  forYou: number
  fyi: number
  urgent: number
}

export interface Item {
  age: string
  author: string
  body: string
  container: string
  isNew: boolean
  key: string
  priority: Priority
  source: string
  title: string
  url: string
}

// A Row is what the page gets of an item: the texts to show, and no link.
export interface Row {
  body: string
  // The start of the body. It is the same as the body when the body is short.
  bodyStart: string
  canOpen: boolean
  isNew: boolean
  key: string
  // The name of a logo in media/panel.css, or an empty text for a source without a logo.
  logo: string
  meta: string
  priority: Priority
  title: string
}

export const installCommands = [
  "curl -fsSLO https://github.com/sepcy/zingatia/releases/latest/download/install.sh",
  "sh install.sh",
  "zing init",
].join("\n")

export const installGuide = "https://github.com/sepcy/zingatia/blob/main/docs/install.md"

// zing snooze gets this time for the button Later.
export const laterFor = "2h"

const bodyLimit = 4000

const cutSign = "…"

// The selected item shows this much of the body before the button Show all.
const previewLength = 200
const previewLines = 5

// The names that zing explain gives to the rules that come with Zingatia, and to the last of them.
const catchAll = '"everything else"'
const defaultRules = "the default rules"

const laneWords: Record<string, string> = {
  for_you: "for you",
  fyi: "for information only",
  urgent: "urgent",
}

// The sources with a logo in media/logos. The page uses the name as a CSS class, so it never comes from an item.
const logos: Record<string, string> = {
  github: "github",
  gitlab: "gitlab",
  gmail: "mail",
  jmap: "fastmail",
  outlook: "outlook",
  sentry: "sentry",
  slack: "slack",
  telegram: "telegram",
}

const noRule = "No rule makes this urgent or for you."

const priorities: Priority[] = ["urgent", "for_you", "fyi"]

const sourceNames: Record<string, string> = {
  github: "GitHub",
  gitlab: "GitLab",
  gmail: "Gmail",
  jmap: "Mail",
  outlook: "Outlook",
  reminder: "Reminder",
  sentry: "Sentry",
  slack: "Slack",
  telegram: "Telegram",
}

export function actionArgs(action: Action, key: string): string[] {
  switch (action) {
    case "done":
      return ["done", key]
    case "explain":
      return ["explain", key]
    case "later":
      return ["snooze", key, laterFor]
    case "open":
      return ["open", key]
    case "undo":
      return ["undo"]
  }
}

// The setting wins. Without it, zing on the PATH comes first, then the folder that install.sh uses.
export function candidates(setting: string, home: string): string[] {
  const path = setting.trim()
  if (path === "") {
    return ["zing", join(home, ".local", "bin", "zing")]
  }
  if (path === "~" || path.startsWith("~/")) {
    return [join(home, path.slice(1))]
  }
  return [path]
}

// The same rules as config.DBPath in Go. The extension does not read the settings file, because it holds tokens.
export function databasePath(env: Record<string, string | undefined>, home: string): string {
  if (env.ZINGATIA_DB) {
    return env.ZINGATIA_DB
  }
  const data = env.XDG_DATA_HOME
  if (data && isAbsolute(data)) {
    return join(data, "zingatia", "zingatia.db")
  }
  return join(home, ".local", "share", "zingatia", "zingatia.db")
}

// zing --json leaves out the items that the owner hides from programs, but zing count has them.
export function hiddenCount(counts: Counts, items: Item[]): number {
  return Math.max(0, counts.urgent + counts.forYou + counts.fyi - items.length)
}

export function isHttps(url: string): boolean {
  if (!url.startsWith("https://")) {
    return false
  }
  try {
    const parsed = new URL(url)
    return parsed.protocol === "https:" && parsed.hostname !== ""
  } catch {
    return false
  }
}

export function meta(item: Item): string {
  const parts = [sourceNames[item.source] ?? item.source, item.author, item.container, item.age]
  return parts.filter((part, at) => part !== "" && parts.indexOf(part) === at).join(" · ")
}

export function parseCount(text: string): Counts {
  const found = text.match(/^⚑(\d+) ●(\d+) ○(\d+)\s*$/)
  if (!found) {
    throw new Error("The extension cannot read the answer of zing count. Install a newer version of the extension.")
  }
  return { forYou: Number(found[2]), fyi: Number(found[3]), urgent: Number(found[1]) }
}

export function parseItems(text: string): Item[] {
  let rows: unknown
  try {
    rows = JSON.parse(text)
  } catch {
    rows = null
  }
  if (!Array.isArray(rows)) {
    throw new Error("The extension cannot read the answer of zing --json. Install a newer version of the extension.")
  }
  return rows.map(toItem).filter((item) => item.key !== "")
}

// reason makes short sentences for a person from the last lines of zing explain.
export function reason(explained: string): string {
  const lines = explained.split("\n")
  // Other people write the title and the fields, so the reason starts after the last of these lines.
  const start = Math.max(lines.indexOf("The rules read these fields:"), lines.map((line) => line.startsWith("  ")).lastIndexOf(true))
  return lines
    .slice(start + 1)
    .map(plain)
    .filter((sentence) => sentence !== "")
    .join(" ")
}

// preview cuts a long body at the end of a word, and adds a sign that text follows.
export function preview(body: string): string {
  let start = body.split("\n").slice(0, previewLines).join("\n")
  if (start.length > previewLength) {
    start = start.slice(0, previewLength)
    const space = start.lastIndexOf(" ")
    start = space > previewLength / 2 ? start.slice(0, space) : start
  }
  return start === body ? body : start.trimEnd() + cutSign
}

export function row(item: Item): Row {
  return {
    body: item.body,
    bodyStart: preview(item.body),
    canOpen: isHttps(item.url),
    isNew: item.isNew,
    key: item.key,
    logo: Object.hasOwn(logos, item.source) ? logos[item.source] : "",
    meta: meta(item),
    priority: item.priority,
    title: item.title,
  }
}

export function statusText(counts: Counts): string {
  const need = counts.urgent + counts.forYou
  return need === 1 ? "1 needs you" : `${need} need you`
}

export function statusTooltip(counts: Counts): string {
  return `${counts.urgent} urgent, ${counts.forYou} for you. Click to open the list.`
}

function plain(line: string): string {
  const rule = line.match(/^The rule (".*") \((.*), line \d+\) gives the priority (\w+)\.$/)
  if (rule && rule[2] !== defaultRules) {
    return `Your rule ${rule[1]} makes this ${lane(rule[3])}.`
  }
  if (rule) {
    return rule[1] === catchAll ? noRule : `The default rule ${rule[1]} makes this ${lane(rule[3])}.`
  }
  const choice = line.match(/^The choice (".*") in the desktop app gives the priority (\w+)\.$/)
  if (choice) {
    return `Your choice ${choice[1]} in the desktop app makes this ${lane(choice[2])}.`
  }
  const none = line.match(/^No rule in .* matches, so the priority is (\w+)\.$/)
  if (none) {
    return none[1] === "fyi" ? noRule : `No rule matches, so this is ${lane(none[1])}.`
  }
  if (line.startsWith("The stored priority is ")) {
    return "Zingatia did not apply this yet. Run zing sync in a terminal."
  }
  return line === "A reminder is always for you." ? line : ""
}

function lane(priority: string): string {
  return laneWords[priority] ?? priority
}

// Every field is text from other people, so a wrong type becomes an empty text and never an object.
function toItem(row: unknown): Item {
  const fields = typeof row === "object" && row !== null ? (row as Record<string, unknown>) : {}
  const text = (name: string) => (typeof fields[name] === "string" ? (fields[name] as string) : "")
  const priority = priorities.find((p) => p === fields.priority) ?? "fyi"
  return {
    age: text("age"),
    author: text("author"),
    body: limit(text("body_untrusted")),
    container: text("container"),
    isNew: fields.new === true,
    key: text("key"),
    priority,
    source: text("source"),
    title: text("title"),
    url: text("url"),
  }
}

function limit(body: string): string {
  return body.length > bodyLimit ? body.slice(0, bodyLimit) + cutSign : body
}
