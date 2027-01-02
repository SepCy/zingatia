import assert from "node:assert/strict"
import { appendFileSync, mkdtempSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { test } from "node:test"
import { setTimeout as sleep } from "node:timers/promises"
import { watchDatabase } from "../src/watch"

// Longer than the wait of the watcher.
const pause = 700

function folder(): { database: string; root: string } {
  const root = mkdtempSync(join(tmpdir(), "zing-watch-"))
  const database = join(root, "zingatia.db")
  writeFileSync(database, "one")
  return { database, root }
}

test("a write to the database or its -wal file tells the caller one time", async () => {
  const { database, root } = folder()
  let told = 0
  const watcher = watchDatabase(database, () => told++)
  try {
    appendFileSync(database + "-wal", "a")
    appendFileSync(database + "-wal", "b")
    await sleep(pause)
    assert.equal(told, 1)
    appendFileSync(database, "two")
    await sleep(pause)
    assert.equal(told, 2)
  } finally {
    watcher.stop()
    rmSync(root, { recursive: true })
  }
})

test("other files and a settled write do not tell the caller", async () => {
  const { database, root } = folder()
  let told = 0
  const watcher = watchDatabase(database, () => told++)
  try {
    writeFileSync(join(root, "status.txt"), "x")
    appendFileSync(database + "-shm", "x")
    await sleep(pause)
    assert.equal(told, 0)
    appendFileSync(database + "-wal", "the refresh of the extension")
    watcher.settle()
    await sleep(pause)
    assert.equal(told, 0)
  } finally {
    watcher.stop()
    rmSync(root, { recursive: true })
  }
})

test("a stopped watcher and a missing folder are quiet", async () => {
  const { database, root } = folder()
  let told = 0
  const watcher = watchDatabase(database, () => told++)
  appendFileSync(database, "x")
  watcher.stop()
  const none = watchDatabase("/nowhere/zingatia.db", () => told++)
  none.settle()
  none.stop()
  await sleep(pause)
  rmSync(root, { recursive: true })
  assert.equal(told, 0)
})
