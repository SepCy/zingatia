// Starts the zing program and reads what it prints. No shell is between the extension and zing.
import { execFile } from "node:child_process"
import { Counts, Item, Row, hiddenCount, installCommands, parseCount, parseItems, row } from "./zing"

export type State =
  | { counts: Counts; full: boolean; hidden: number; items: Item[]; kind: "items" }
  | { kind: "error"; message: string }
  | { kind: "missing"; tried: string[] }

// PageState is the part of a state that the page of the panel needs.
export type PageState =
  | { commands: string; kind: "missing"; tried: string[] }
  | { full: boolean; hidden: number; items: Row[]; kind: "items" }
  | { kind: "error"; message: string }

export class Missing extends Error {
  constructor(readonly tried: string[]) {
    super("The extension found no zing program.")
  }
}

// A zing before --owner answers with this text. The extension then uses the list for agents.
const oldZing = "zing --json does not know"

const maxOutput = 16 * 1024 * 1024
const timeout = 20_000

// load never throws: each problem is a state that the panel can show.
export async function load(paths: string[]): Promise<State> {
  try {
    const counts = parseCount(await zing(paths, ["count"]))
    const list = await readList(paths)
    const items = parseItems(list.output)
    return { counts, full: list.full, hidden: hiddenCount(counts, items), items, kind: "items" }
  } catch (err) {
    if (err instanceof Missing) {
      return { kind: "missing", tried: err.tried }
    }
    return { kind: "error", message: err instanceof Error ? err.message : String(err) }
  }
}

export function pageState(state: State): PageState {
  switch (state.kind) {
    case "error":
      return state
    case "items":
      return { full: state.full, hidden: state.hidden, items: state.items.map(row), kind: "items" }
    case "missing":
      return { commands: installCommands, kind: "missing", tried: state.tried }
  }
}

// which gives the first program of paths that exists.
export async function which(paths: string[]): Promise<string> {
  for (const path of paths) {
    if ((await start(path, ["--version"])).found) {
      return path
    }
  }
  throw new Missing(paths)
}

// zing starts the first program of paths that exists, and gives its standard output.
export async function zing(paths: string[], args: string[]): Promise<string> {
  for (const path of paths) {
    const result = await start(path, args)
    if (result.found) {
      return result.output
    }
  }
  throw new Missing(paths)
}

// --owner gives the full text of mail and chats, because the panel shows the list to the owner and not to an agent.
async function readList(paths: string[]): Promise<{ full: boolean; output: string }> {
  try {
    return { full: true, output: await zing(paths, ["--json", "--all", "--owner"]) }
  } catch (err) {
    if (err instanceof Error && err.message.includes(oldZing)) {
      return { full: false, output: await zing(paths, ["--json", "--all"]) }
    }
    throw err
  }
}

function start(path: string, args: string[]): Promise<{ found: boolean; output: string }> {
  return new Promise((resolve, reject) => {
    execFile(path, args, { maxBuffer: maxOutput, timeout, windowsHide: true }, (err, stdout, stderr) => {
      if (!err) {
        resolve({ found: true, output: stdout })
      } else if ((err as NodeJS.ErrnoException).code === "ENOENT") {
        resolve({ found: false, output: "" })
      } else {
        reject(new Error(stderr.trim() || `The extension cannot start ${path}: ${err.message}`))
      }
    })
  })
}
