// The page of the side panel. It has no item text: panel.js adds that text with textContent.
import { randomBytes } from "node:crypto"

export interface Page {
  cspSource: string
  nonce: string
  scriptUri: string
  styleUri: string
}

export function newNonce(): string {
  return randomBytes(16).toString("hex")
}

// The policy stops every script without the nonce and every network request. Pictures come from the extension only.
export function panelHtml(page: Page): string {
  const policy = `default-src 'none'; img-src ${page.cspSource}; script-src 'nonce-${page.nonce}'; style-src ${page.cspSource}`
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${policy}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="${page.styleUri}">
<title>Zingatia</title>
</head>
<body>
<div id="list" class="list"></div>
<div id="note" class="note" role="status" hidden><span id="noteText"></span><button type="button" id="undo" hidden>Undo</button></div>
<script nonce="${page.nonce}" src="${page.scriptUri}"></script>
</body>
</html>`
}
