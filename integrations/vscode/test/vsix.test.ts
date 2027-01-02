// Opens the install file as an editor does: it reads the list at the end, then each file.
import assert from "node:assert/strict"
import { execFileSync } from "node:child_process"
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { test } from "node:test"
import { crc32, inflateRawSync } from "node:zlib"
import { vsixFiles, zip } from "../tools/vsix"

const folder = join(__dirname, "..", "..")
const legal = mkdtempSync(join(tmpdir(), "zing-legal-"))
writeFileSync(join(legal, "LICENSE"), "Apache License\nVersion 2.0, January 2004\n")
writeFileSync(join(legal, "NOTICE"), "Zingatia\n")
process.on("exit", () => rmSync(legal, { force: true, recursive: true }))

const manifest = JSON.parse(readFileSync(join(folder, "package.json"), "utf8"))

// package.sh starts the tool in the folder of the extension with the folder name ".". The tests make the file in the
// same way, because the first version lost letters of each folder name only with this name.
execFileSync(process.execPath, [join("out", "tools", "vsix.js"), ".", legal, legal], { cwd: folder })
const archive = readFileSync(join(legal, `zingatia-${manifest.version}.vsix`))

// The files that the install file must have, from the folder itself: each name with its path on the disk.
function wanted(): Map<string, string> {
  const paths = new Map<string, string>([
    ["extension/LICENSE.txt", join(legal, "LICENSE")],
    ["extension/NOTICE.txt", join(legal, "NOTICE")],
    ["extension/README.md", join(folder, "README.md")],
    ["extension/package.json", join(folder, "package.json")],
  ])
  for (const sub of ["media", "media/logos"]) {
    for (const entry of readdirSync(join(folder, sub), { withFileTypes: true })) {
      if (entry.isFile()) {
        paths.set(`extension/${sub}/${entry.name}`, join(folder, sub, entry.name))
      }
    }
  }
  for (const name of readdirSync(join(folder, "out", "src"))) {
    if (name.endsWith(".js")) {
      paths.set(`extension/out/src/${name}`, join(folder, "out", "src", name))
    }
  }
  return paths
}

test("each entry has the path and the bytes of its file in the folder", () => {
  const files = unzip(archive)
  const paths = wanted()
  const own = ["[Content_Types].xml", "extension.vsixmanifest"]
  assert.deepEqual([...files.keys()].filter((name) => !own.includes(name)).sort(), [...paths.keys()].sort())
  for (const [name, path] of paths) {
    assert.deepEqual(files.get(name), readFileSync(path), name)
  }
  assert.ok(paths.size >= 20)
})

test("the install file has each file that package.json and the manifest name", () => {
  const files = unzip(archive)
  const named = [
    manifest.main.replace(/^\.\//, ""),
    manifest.icon,
    manifest.contributes.viewsContainers.activitybar[0].icon,
    "media/panel.css",
    "media/panel.js",
  ]
  for (const path of named) {
    assert.equal(files.has(`extension/${path}`), true, path)
  }
  const text = files.get("extension.vsixmanifest")?.toString() ?? ""
  const inManifest = [...text.matchAll(/Path="([^"]+)"/g), ...text.matchAll(/<(?:Icon|License)>([^<]+)</g)].map((found) => found[1])
  assert.equal(inManifest.length, 6)
  for (const path of inManifest) {
    assert.equal(files.has(path), true, path)
  }
})

test("the tool gives the same names for each form of the folder name", () => {
  const names = (name: string) => vsixFiles(name, legal).map((file) => file.name)
  const before = process.cwd()
  process.chdir(folder)
  try {
    assert.deepEqual(names("."), names(folder))
    assert.deepEqual(names("./"), names(folder))
    assert.deepEqual(names(folder + "/"), names(folder))
    assert.deepEqual(names("../" + folder.split("/").pop()), names(folder))
  } finally {
    process.chdir(before)
  }
})

function unzip(data: Buffer): Map<string, Buffer> {
  const end = data.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]))
  assert.equal(end, data.length - 22, "the end record is the last part of the file")
  const count = data.readUInt16LE(end + 10)
  const files = new Map<string, Buffer>()
  let at = data.readUInt32LE(end + 16)
  for (let n = 0; n < count; n++) {
    assert.equal(data.readUInt32LE(at), 0x02014b50)
    const packedSize = data.readUInt32LE(at + 20)
    const nameSize = data.readUInt16LE(at + 28)
    const local = data.readUInt32LE(at + 42)
    const name = data.toString("utf8", at + 46, at + 46 + nameSize)
    assert.equal(data.readUInt32LE(local), 0x04034b50)
    assert.equal(data.toString("utf8", local + 30, local + 30 + nameSize), name)
    const start = local + 30 + nameSize + data.readUInt16LE(local + 28)
    const content = inflateRawSync(data.subarray(start, start + packedSize))
    assert.equal(content.length, data.readUInt32LE(at + 24), name)
    assert.equal(crc32(content), data.readUInt32LE(at + 16), name)
    files.set(name, content)
    at += 46 + nameSize + data.readUInt16LE(at + 30) + data.readUInt16LE(at + 32)
  }
  assert.equal(at, end)
  return files
}

test("the install file has the files of the extension and no other file", () => {
  const names = [...unzip(archive).keys()]
  const logos = readdirSync(join(folder, "media", "logos")).sort().map((name) => `extension/media/logos/${name}`)
  assert.deepEqual(names, [
    "extension.vsixmanifest",
    "[Content_Types].xml",
    "extension/LICENSE.txt",
    "extension/NOTICE.txt",
    "extension/README.md",
    "extension/media/icon.png",
    ...logos,
    "extension/media/panel.css",
    "extension/media/panel.js",
    "extension/media/zingatia.svg",
    "extension/out/src/extension.js",
    "extension/out/src/html.js",
    "extension/out/src/run.js",
    "extension/out/src/watch.js",
    "extension/out/src/zing.js",
    "extension/package.json",
  ])
  assert.equal(logos.length, 10)
})

test("the files in the install file are the files of the folder", () => {
  const files = unzip(archive)
  assert.deepEqual(files.get("extension/package.json"), readFileSync(join(folder, "package.json")))
  assert.deepEqual(files.get("extension/out/src/extension.js"), readFileSync(join(folder, "out", "src", "extension.js")))
  assert.deepEqual(files.get("extension/media/logos/slack.svg"), readFileSync(join(folder, "media", "logos", "slack.svg")))
  assert.match(files.get("extension/LICENSE.txt")?.toString() ?? "", /^Apache License/)
  assert.equal(files.has(`extension/${manifest.main.replace("./", "")}`), true)
  // A store needs a PNG of 128 px or more. The width and the height are at bytes 16 and 20 of a PNG file.
  const icon = files.get(`extension/${manifest.icon}`) ?? Buffer.alloc(24)
  assert.equal(icon.toString("latin1", 1, 4), "PNG")
  assert.ok(icon.readUInt32BE(16) >= 128 && icon.readUInt32BE(16) === icon.readUInt32BE(20))
  assert.equal(files.has(`extension/${manifest.contributes.viewsContainers.activitybar[0].icon}`), true)
})

test("the manifest of the install file agrees with package.json", () => {
  const files = unzip(archive)
  const text = files.get("extension.vsixmanifest")?.toString() ?? ""
  assert.ok(text.includes(`<Identity Language="en-US" Id="zingatia" Version="${manifest.version}" Publisher="${manifest.publisher}" />`))
  assert.ok(text.includes(`<DisplayName>${manifest.displayName}</DisplayName>`))
  assert.ok(text.includes(`Id="Microsoft.VisualStudio.Code.Engine" Value="${manifest.engines.vscode}"`))
  assert.ok(text.includes('Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="ui,workspace"'))
  assert.ok(text.includes('<InstallationTarget Id="Microsoft.VisualStudio.Code" />'))
  assert.ok(text.includes("<Icon>extension/media/icon.png</Icon>"))
  assert.ok(text.includes('<Asset Type="Microsoft.VisualStudio.Services.Icons.Default" Path="extension/media/icon.png" Addressable="true" />'))
  for (const path of text.matchAll(/Path="([^"]+)"/g)) {
    assert.equal(files.has(path[1]), true, path[1])
  }
  const types = files.get("[Content_Types].xml")?.toString() ?? ""
  for (const name of files.keys()) {
    if (name !== "[Content_Types].xml") {
      assert.ok(types.includes(`Extension="${name.slice(name.lastIndexOf("."))}"`), name)
    }
  }
})

test("package.json has the fields that a store needs", () => {
  assert.equal(manifest.version, "0.3.0")
  assert.equal(manifest.license, "Apache-2.0")
  for (const field of ["categories", "description", "displayName", "icon", "keywords", "publisher", "repository"]) {
    assert.ok(manifest[field] && Object.keys(manifest[field]).length > 0, field)
  }
  assert.ok(manifest.description.split(" ").length <= 20)
})

test("the same source gives the same install file, and the unzip program reads each entry", () => {
  assert.deepEqual(zip(vsixFiles(folder, legal)), archive)
  const path = join(legal, `zingatia-${manifest.version}.vsix`)
  const listed = execFileSync("unzip", ["-l", path]).toString()
  for (const [name, file] of wanted()) {
    assert.ok(listed.includes(name), name)
    assert.deepEqual(execFileSync("unzip", ["-p", path, name]), readFileSync(file), name)
  }
  assert.match(listed, /\[Content_Types\]\.xml/)
})
