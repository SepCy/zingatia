// Tells when another program changed the database of Zingatia.
import { FSWatcher, statSync, watch } from "node:fs"
import { basename, dirname } from "node:path"

export interface Watcher {
  // The caller calls settle after each refresh, so a change that the refresh made does not start a new refresh.
  settle(): void
  stop(): void
}

const wait = 300

// SQLite writes a change to the -wal file first, and to the database file later.
const suffixes = ["", "-wal"]

// watchDatabase calls changed a short time after the last write. A missing folder gives a watcher that does nothing.
export function watchDatabase(path: string, changed: () => void): Watcher {
  let seen = fingerprint(path)
  let timer: NodeJS.Timeout | undefined
  const check = () => {
    const now = fingerprint(path)
    if (now !== seen) {
      seen = now
      changed()
    }
  }
  let watcher: FSWatcher | undefined
  try {
    watcher = watch(dirname(path), (_event, name) => {
      if (name === null || suffixes.some((suffix) => name === basename(path) + suffix)) {
        clearTimeout(timer)
        timer = setTimeout(check, wait)
      }
    })
    watcher.on("error", () => watcher?.close())
  } catch {
    watcher = undefined
  }
  return {
    settle: () => {
      seen = fingerprint(path)
    },
    stop: () => {
      clearTimeout(timer)
      watcher?.close()
    },
  }
}

function fingerprint(path: string): string {
  return suffixes
    .map((suffix) => {
      try {
        const stat = statSync(path + suffix)
        return `${stat.mtimeMs}:${stat.size}`
      } catch {
        return "none"
      }
    })
    .join(" ")
}
