// Shows the Zingatia counts below the prompt of OpenCode, and tells the new items once when the agent stops.
// Both texts are only on the screen: the model does not get them.
import { execFile } from "node:child_process"
import { realpathSync } from "node:fs"
import { readFile, stat } from "node:fs/promises"
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"
import { Plugin } from "@opencode/plugin/tui"
import { createSignal } from "solid-js"

const apricot = "#d99a5b"
const readEvery = 5_000
// zingd writes status.txt often. An older file means that zingd stopped, and the counts are old.
const staleAfter = 120_000
const toastFor = 10_000

// OpenCode can load this file through a link, and the scripts are next to the real file.
const integrations = dirname(dirname(realpathSync(fileURLToPath(import.meta.url))))

export default Plugin.define({
  id: "zingatia",
  setup(context) {
    const [counts, setCounts] = createSignal({ text: "", urgent: false })
    let shown
    const folder = run("zing-data.sh").then((out) => out.trim())
    const read = async () => setCounts(await readCounts(folder))
    const tell = async (event) => {
      const id = event.data.sessionID
      // Other windows and helper agents send their events here too.
      if (id !== shown || context.data.session.get(id)?.parentID) return
      const message = await newItems()
      if (message) context.ui.toast.show({ title: "Zingatia", message, variant: "info", duration: toastFor })
    }
    const timer = setInterval(read, readEvery)
    read()
    const stops = [
      () => clearInterval(timer),
      context.data.on("session.execution.failed", tell),
      context.data.on("session.execution.succeeded", tell),
      context.ui.slot({
        append: "prompt.footer.status",
        render: (props) => {
          const text = () => {
            shown = props.sessionID
            return counts().text
          }
          return (
            <text flexShrink={0} wrapMode="none" fg={counts().urgent ? apricot : context.theme.text.muted}>
              {text()}
            </text>
          )
        },
      }),
    ]
    return () => stops.forEach((stop) => stop?.())
  },
})

async function readCounts(folder) {
  try {
    const file = join(await folder, "status.txt")
    if (Date.now() - (await stat(file)).mtimeMs > staleAfter) return { text: "zing off", urgent: false }
    const [urgent, mine] = (await readFile(file, "utf8")).match(/\d+/g).map(Number)
    return { text: `zing ${urgent ? `${urgent} urgent · ` : ""}${mine} for you`, urgent: urgent > 0 }
  } catch {
    return { text: "zing off", urgent: false }
  }
}

// zing-break.sh shares its list with Claude Code and zing watch, so each item is told one time.
async function newItems() {
  try {
    const out = await run("claude-code/zing-break.sh", { ZING_PLAIN: "1" })
    return out ? JSON.parse(out).systemMessage.replace(/^zing: /, "") : ""
  } catch {
    return ""
  }
}

function run(script, env = {}) {
  return new Promise((resolve, reject) => {
    const options = { env: { ...process.env, ...env }, timeout: 5_000 }
    const child = execFile("sh", [join(integrations, script)], options, (err, out) => (err ? reject(err) : resolve(out)))
    // A script can stop before it reads this text. Without a handler, that error stops OpenCode.
    child.stdin.on("error", () => {})
    child.stdin.end("{}")
  })
}
