// Tests the security rules that a reader can check in the text of the files.
import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { join } from "node:path"
import { test } from "node:test"
import { newNonce, panelHtml } from "../src/html"
import { row } from "../src/zing"

const root = join(__dirname, "..", "..")
const sources = readdirSync(join(root, "src")).map((name) => join("src", name))
const read = (name: string) => readFileSync(join(root, name), "utf8")

test("the page has a strict policy with a nonce", () => {
  const nonce = newNonce()
  const html = panelHtml({ cspSource: "vscode-resource:", nonce, scriptUri: "vscode-resource:/panel.js", styleUri: "vscode-resource:/panel.css" })
  assert.match(nonce, /^[0-9a-f]{32}$/)
  assert.notEqual(nonce, newNonce())
  assert.ok(html.includes(`content="default-src 'none'; img-src vscode-resource:; script-src 'nonce-${nonce}'; style-src vscode-resource:"`))
  assert.ok(html.includes(`<script nonce="${nonce}" src="vscode-resource:/panel.js"></script>`))
  assert.equal(html.match(/<script/g)?.length, 1)
  assert.doesNotMatch(html, /unsafe-inline|unsafe-eval|style=|onclick/)
})

test("the page script adds text with textContent only", () => {
  const script = read("media/panel.js")
  assert.match(script, /textContent/)
  assert.doesNotMatch(script, /innerHTML|outerHTML|insertAdjacentHTML|document\.write|createContextualFragment|DOMParser|eval\(|Function\(|\.href|\.src\b/)
})

test("each logo of the style file is a file of the extension, and no logo file can run a script", () => {
  const style = read("media/panel.css")
  const files = readdirSync(join(root, "media", "logos")).sort()
  const used = [...style.matchAll(/url\(([^)]*)\)/g)].map((url) => url[1])
  assert.deepEqual([...new Set(used)].sort(), files.map((name) => `logos/${name}`))
  for (const name of files) {
    assert.doesNotMatch(read(join("media", "logos", name)), /<script|javascript:|https?:\/\/(?!www\.w3\.org\/)|\son[a-z]+=|<foreignObject/i, name)
  }
  assert.match(style, /body\.vscode-light \.logo-github, body\.vscode-high-contrast-light \.logo-github \{ background-image: url\(logos\/github-dark\.svg\)/)
  assert.match(style, /body\.vscode-light \.logo-sentry, body\.vscode-high-contrast-light \.logo-sentry \{ background-image: url\(logos\/sentry-dark\.svg\)/)
})

test("each logo name of the rows has a class in the style file", () => {
  const style = read("media/panel.css")
  for (const source of ["github", "gitlab", "gmail", "jmap", "outlook", "sentry", "slack", "telegram"]) {
    const logo = row({ age: "", author: "", body: "", container: "", isNew: false, key: "k", priority: "fyi", source, title: "", url: "" }).logo
    assert.ok(style.includes(`.logo-${logo} { background-image: url(logos/`), source)
  }
})

test("only extension.ts uses the editor", () => {
  for (const name of sources.filter((name) => name !== join("src", "extension.ts"))) {
    assert.doesNotMatch(read(name), /from "vscode"|require\("vscode"\)/, name)
  }
})

test("no file starts a shell or uses the network", () => {
  for (const name of [...sources, "media/panel.js"]) {
    assert.doesNotMatch(read(name), /shell:|\bexec\(|execSync|spawn\(|fetch\(|XMLHttpRequest|WebSocket|node:https?"|node:net"|node:dgram"|sendBeacon/, name)
  }
  assert.match(read("src/run.ts"), /execFile\(path, args,/)
})

test("the extension has no packages at run time, and the path setting is for the computer only", () => {
  const manifest = JSON.parse(read("package.json"))
  assert.equal(manifest.dependencies, undefined)
  for (const version of Object.values<string>(manifest.devDependencies)) {
    assert.match(version, /^\d+\.\d+\.\d+$/)
  }
  // A folder that the owner opens must not choose the program that the extension starts.
  assert.equal(manifest.contributes.configuration.properties["zingatia.path"].scope, "machine")
})
