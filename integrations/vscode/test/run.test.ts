import assert from "node:assert/strict"
import { mkdtempSync, readFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { beforeEach, test } from "node:test"
import { Missing, load, pageState, which, zing } from "../src/run"
import { actionArgs } from "../src/zing"

// The compiled test is in out/test, and the false program stays in test.
const falseZing = join(__dirname, "..", "..", "test", "false-zing.sh")
const absent = "/nowhere/zing"
const root = mkdtempSync(join(tmpdir(), "zing-"))
const log = join(root, "log")

process.on("exit", () => rmSync(root, { force: true, recursive: true }))

beforeEach(() => {
  rmSync(log, { force: true })
  delete process.env.ZING_COUNT
  delete process.env.ZING_FAIL
  delete process.env.ZING_OLD
  process.env.ZING_JSON = join(__dirname, "..", "..", "test", "items.json")
  process.env.ZING_LOG = log
})

function calls(): string[] {
  return readFileSync(log, "utf8").trimEnd().split("\n")
}

test("load reads the count and the rows with two commands", async () => {
  process.env.ZING_COUNT = "⚑1 ●2 ○1"
  const state = await load([falseZing])
  assert.equal(state.kind, "items")
  if (state.kind !== "items") {
    return
  }
  assert.deepEqual(state.counts, { forYou: 2, fyi: 1, urgent: 1 })
  assert.deepEqual(state.items.map((item) => item.key), ["sentry:SHOP-2AF", "slack:D042", "github:77"])
  assert.equal(state.hidden, 1)
  assert.equal(state.full, true)
  assert.deepEqual(calls(), ["[count]", "[--json][--all][--owner]"])
})

test("load uses the list for agents when zing is too old for --owner", async () => {
  process.env.ZING_OLD = "1"
  const state = await load([falseZing])
  assert.equal(state.kind === "items" && !state.full && state.items.length, 3)
  assert.deepEqual(calls(), ["[count]", "[--json][--all][--owner]", "[--json][--all]"])
})

test("load uses the second path when the first is absent", async () => {
  const state = await load([absent, falseZing])
  assert.equal(state.kind, "items")
})

test("load tells when no zing program exists", async () => {
  assert.deepEqual(await load([absent, "/nowhere/else/zing"]), { kind: "missing", tried: [absent, "/nowhere/else/zing"] })
})

test("load gives the error text of zing", async () => {
  process.env.ZING_FAIL = "the settings file has an error in line 3."
  assert.deepEqual(await load([falseZing]), { kind: "error", message: "zing: the settings file has an error in line 3." })
})

test("load gives an error when zing count has a different form", async () => {
  process.env.ZING_COUNT = "3 items"
  const state = await load([falseZing])
  assert.equal(state.kind, "error")
})

test("pageState gives the page texts only", async () => {
  const page = pageState(await load([falseZing]))
  assert.equal(page.kind, "items")
  if (page.kind !== "items") {
    return
  }
  assert.deepEqual(page.items.map((item) => item.canOpen), [true, false, false])
  assert.equal(page.items[0].title, "TypeError: <b>order.total</b> is undefined")
  assert.equal(JSON.stringify(page).includes("sentry.example"), false)
  const missing = pageState({ kind: "missing", tried: ["zing"] })
  assert.equal(missing.kind === "missing" && missing.commands.includes("sh install.sh"), true)
})

test("zing gives each argument whole, without a shell", async () => {
  const key = "x; touch " + join(root, "made") + " $(id) `id` 'a' \"b\" *"
  const answer = await zing([falseZing], actionArgs("done", key))
  assert.equal(answer, `zing marked ${key} as done.\n`)
  await zing([falseZing], actionArgs("later", key))
  await zing([falseZing], actionArgs("open", "gitlab:214"))
  await zing([falseZing], actionArgs("undo", ""))
  assert.deepEqual(calls(), [`[done][${key}]`, `[snooze][${key}][2h]`, "[open][gitlab:214]", "[undo]"])
  assert.throws(() => readFileSync(join(root, "made")), /ENOENT/)
})

test("zing fails with Missing when no program exists", async () => {
  await assert.rejects(zing([absent], ["count"]), Missing)
})

test("which gives the first program that exists", async () => {
  assert.equal(await which([absent, falseZing]), falseZing)
  await assert.rejects(which([absent]), Missing)
})
