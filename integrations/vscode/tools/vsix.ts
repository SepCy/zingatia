// Makes the install file of the extension. A .vsix file is a zip archive with two files of its own and the folder extension/.
// This tool uses only Node, so the package needs no network and no new package.
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs"
import { extname, join, relative, sep } from "node:path"
import { crc32, deflateRawSync } from "node:zlib"

export interface File {
  data: Buffer
  name: string
}

interface Manifest {
  categories: string[]
  description: string
  displayName: string
  engines: { vscode: string }
  extensionKind: string[]
  icon: string
  keywords: string[]
  name: string
  publisher: string
  repository: { url: string }
  version: string
}

// The type that [Content_Types].xml gives for each kind of file in the archive.
const contentTypes: Record<string, string> = {
  ".css": "text/css",
  ".js": "application/javascript",
  ".json": "application/json",
  ".md": "text/markdown",
  ".png": "image/png",
  ".svg": "image/svg+xml",
  ".txt": "text/plain",
  ".vsixmanifest": "text/xml",
}

// A fixed date, so the same source always gives the same file: 1 January 2027, 00:00.
const dosDate = ((2027 - 1980) << 9) | (1 << 5) | 1
const dosTime = 0

// The name is always UTF-8.
const utf8Flag = 0x0800

if (require.main === module) {
  main(process.argv.slice(2))
}

function main(args: string[]): void {
  if (args.length !== 3) {
    console.error("Use: node out/tools/vsix.js <extension folder> <folder with LICENSE and NOTICE> <output folder>")
    process.exit(1)
  }
  const [folder, legal, out] = args
  const manifest: Manifest = JSON.parse(readFileSync(join(folder, "package.json"), "utf8"))
  const path = join(out, `${manifest.name}-${manifest.version}.vsix`)
  mkdirSync(out, { recursive: true })
  writeFileSync(path, zip(vsixFiles(folder, legal)))
  console.log(`The install file is ${path}.`)
}

// vsixFiles gives the files of the archive, with the two files that the editor reads first.
export function vsixFiles(folder: string, legal: string): File[] {
  const read = (...parts: string[]) => readFileSync(join(...parts))
  const manifest: Manifest = JSON.parse(read(folder, "package.json").toString("utf8"))
  const extension: File[] = [
    { data: read(legal, "LICENSE"), name: "extension/LICENSE.txt" },
    { data: read(legal, "NOTICE"), name: "extension/NOTICE.txt" },
    { data: read(folder, "README.md"), name: "extension/README.md" },
    ...tree(folder, "media"),
    ...tree(folder, join("out", "src")).filter((file) => file.name.endsWith(".js")),
    { data: read(folder, "package.json"), name: "extension/package.json" },
  ]
  for (const file of extension) {
    if (!contentTypes[extname(file.name)]) {
      throw new Error(`The archive has no content type for ${file.name}.`)
    }
  }
  return [
    { data: Buffer.from(vsixManifest(manifest)), name: "extension.vsixmanifest" },
    { data: Buffer.from(contentTypesXml()), name: "[Content_Types].xml" },
    ...extension,
  ]
}

// zip writes the archive: each file with a header, then the list of all files, then the end record.
export function zip(files: File[]): Buffer {
  const parts: Buffer[] = []
  const list: Buffer[] = []
  let offset = 0
  for (const file of files) {
    const name = Buffer.from(file.name, "utf8")
    const packed = deflateRawSync(file.data, { level: 9 })
    const fields = Buffer.alloc(26)
    fields.writeUInt16LE(20, 0)
    fields.writeUInt16LE(utf8Flag, 2)
    fields.writeUInt16LE(8, 4)
    fields.writeUInt16LE(dosTime, 6)
    fields.writeUInt16LE(dosDate, 8)
    fields.writeUInt32LE(crc32(file.data), 10)
    fields.writeUInt32LE(packed.length, 14)
    fields.writeUInt32LE(file.data.length, 18)
    fields.writeUInt16LE(name.length, 22)
    const local = Buffer.concat([signature(0x04034b50), fields, name, packed])
    // After the shared fields: comment length, disk number, two attribute fields, and the place of the file.
    const entry = Buffer.alloc(14)
    entry.writeUInt32LE(offset, 10)
    list.push(signature(0x02014b50), Buffer.from([20, 0]), fields, entry, name)
    parts.push(local)
    offset += local.length
  }
  const listSize = list.reduce((sum, part) => sum + part.length, 0)
  const end = Buffer.alloc(18)
  end.writeUInt16LE(files.length, 4)
  end.writeUInt16LE(files.length, 6)
  end.writeUInt32LE(listSize, 8)
  end.writeUInt32LE(offset, 12)
  return Buffer.concat([...parts, ...list, signature(0x06054b50), end])
}

function tree(folder: string, sub: string): File[] {
  return readdirSync(join(folder, sub), { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))
    .sort()
    // relative gives the path in the folder for each form of the folder name. join changes "./media" to "media",
    // so a cut after the length of the folder name loses letters when the folder is ".".
    .map((path) => ({ data: readFileSync(path), name: "extension/" + relative(folder, path).split(sep).join("/") }))
}

function vsixManifest(m: Manifest): string {
  const property = (id: string, value: string) => `      <Property Id="Microsoft.VisualStudio.${id}" Value="${xml(value)}" />`
  const source = m.repository.url.replace(/\.git$/, "")
  return `<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011" xmlns:d="http://schemas.microsoft.com/developer/vsx-schema-design/2011">
  <Metadata>
    <Identity Language="en-US" Id="${xml(m.name)}" Version="${xml(m.version)}" Publisher="${xml(m.publisher)}" />
    <DisplayName>${xml(m.displayName)}</DisplayName>
    <Description xml:space="preserve">${xml(m.description)}</Description>
    <Tags>${xml(m.keywords.join(","))}</Tags>
    <Categories>${xml(m.categories.join(","))}</Categories>
    <GalleryFlags>Public</GalleryFlags>
    <Properties>
${property("Code.Engine", m.engines.vscode)}
${property("Code.ExtensionDependencies", "")}
${property("Code.ExtensionPack", "")}
${property("Code.ExtensionKind", m.extensionKind.join(","))}
${property("Code.LocalizedLanguages", "")}
${property("Services.Links.Source", source)}
${property("Services.Links.Getstarted", source)}
${property("Services.Links.GitHub", source)}
${property("Services.GitHubFlavoredMarkdown", "true")}
    </Properties>
    <License>extension/LICENSE.txt</License>
    <Icon>extension/${xml(m.icon)}</Icon>
  </Metadata>
  <Installation>
    <InstallationTarget Id="Microsoft.VisualStudio.Code" />
  </Installation>
  <Dependencies />
  <Assets>
    <Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" />
    <Asset Type="Microsoft.VisualStudio.Services.Content.Details" Path="extension/README.md" Addressable="true" />
    <Asset Type="Microsoft.VisualStudio.Services.Content.License" Path="extension/LICENSE.txt" Addressable="true" />
    <Asset Type="Microsoft.VisualStudio.Services.Icons.Default" Path="extension/${xml(m.icon)}" Addressable="true" />
  </Assets>
</PackageManifest>
`
}

function contentTypesXml(): string {
  const defaults = Object.entries(contentTypes).map(([extension, type]) => `  <Default Extension="${extension}" ContentType="${type}" />`)
  return `<?xml version="1.0" encoding="utf-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
${defaults.join("\n")}
</Types>
`
}

function xml(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;")
}

function signature(value: number): Buffer {
  const bytes = Buffer.alloc(4)
  bytes.writeUInt32LE(value)
  return bytes
}
