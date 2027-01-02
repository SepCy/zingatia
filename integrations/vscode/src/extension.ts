// The part that talks to the editor: the status bar item, the side panel and the commands.
import { homedir } from "node:os"
import * as vscode from "vscode"
import { newNonce, panelHtml } from "./html"
import { State, load, pageState, which, zing } from "./run"
import { Watcher, watchDatabase } from "./watch"
import {
  Action,
  actionArgs,
  candidates,
  databasePath,
  installCommands,
  installGuide,
  isHttps,
  reason,
  statusText,
  statusTooltip,
} from "./zing"

const refreshEvery = 60_000
const viewId = "zingatia.list"

// The fixed texts for the results. They never hold a key or a title, because other people write those.
const notes: Record<"done" | "later" | "open", string> = {
  done: "Zingatia marked the item as done.",
  later: "The item comes back in 2 hours.",
  open: "Zingatia opened the item in your browser.",
}

export function activate(context: vscode.ExtensionContext): void {
  const panel = new Panel(context.extensionUri)
  context.subscriptions.push(
    panel,
    vscode.commands.registerCommand("zingatia.open", () => vscode.commands.executeCommand(`${viewId}.focus`)),
    vscode.commands.registerCommand("zingatia.refresh", () => panel.refresh()),
    vscode.commands.registerCommand("zingatia.terminal", () => panel.terminal()),
    vscode.commands.registerCommand("zingatia.undo", () => panel.undo()),
    vscode.window.registerWebviewViewProvider(viewId, panel),
    vscode.workspace.onDidChangeConfiguration((change) => {
      if (change.affectsConfiguration("zingatia.path")) {
        panel.refresh()
      }
    }),
  )
  panel.refresh()
}

export function deactivate(): void {}

class Panel implements vscode.WebviewViewProvider {
  private readonly bar = vscode.window.createStatusBarItem("zingatia.status", vscode.StatusBarAlignment.Left, 100)
  // One zing program runs at a time, so a refresh never reads the list in the middle of an action.
  private queue: Promise<void> = Promise.resolve()
  private state: State = { kind: "missing", tried: [] }
  private readonly timer: NodeJS.Timeout
  private view: vscode.WebviewView | undefined
  private readonly watcher: Watcher

  constructor(private readonly extensionUri: vscode.Uri) {
    this.bar.command = "zingatia.open"
    this.bar.name = "Zingatia"
    this.bar.text = "$(inbox) Zingatia"
    this.bar.show()
    this.timer = setInterval(() => this.refresh(), refreshEvery)
    this.watcher = watchDatabase(databasePath(process.env, homedir()), () => this.refresh())
  }

  dispose(): void {
    clearInterval(this.timer)
    this.watcher.stop()
    this.bar.dispose()
  }

  refresh(): Promise<void> {
    return this.enqueue(async () => {
      this.state = await load(this.paths())
      this.watcher.settle()
      this.show()
    })
  }

  resolveWebviewView(view: vscode.WebviewView): void {
    const media = vscode.Uri.joinPath(this.extensionUri, "media")
    this.view = view
    view.webview.options = { enableScripts: true, localResourceRoots: [media] }
    view.webview.html = panelHtml({
      cspSource: view.webview.cspSource,
      nonce: newNonce(),
      scriptUri: view.webview.asWebviewUri(vscode.Uri.joinPath(media, "panel.js")).toString(),
      styleUri: view.webview.asWebviewUri(vscode.Uri.joinPath(media, "panel.css")).toString(),
    })
    view.webview.onDidReceiveMessage((message) => this.receive(message))
    view.onDidDispose(() => {
      this.view = undefined
    })
    this.show()
  }

  async terminal(): Promise<void> {
    try {
      vscode.window.createTerminal({ name: "Zingatia", shellPath: await which(this.paths()) }).show()
    } catch (err) {
      this.note(text(err), false)
    }
  }

  undo(): Promise<void> {
    return this.run("undo", "")
  }

  private enqueue(job: () => Promise<void>): Promise<void> {
    this.queue = this.queue.then(job).catch((err) => this.note(text(err), false))
    return this.queue
  }

  private paths(): string[] {
    return candidates(vscode.workspace.getConfiguration("zingatia").get<string>("path", ""), homedir())
  }

  private show(): void {
    this.showBar()
    void this.view?.webview.postMessage({ state: pageState(this.state), type: "state" })
    if (!this.view) {
      return
    }
    const need = this.state.kind === "items" ? this.state.counts.urgent + this.state.counts.forYou : 0
    this.view.badge = need > 0 && this.state.kind === "items" ? { tooltip: statusText(this.state.counts), value: need } : undefined
  }

  private showBar(): void {
    const state = this.state
    this.bar.backgroundColor = undefined
    switch (state.kind) {
      case "error":
        this.bar.text = "$(warning) Zingatia: error"
        this.bar.tooltip = "Click to see the error."
        break
      case "items":
        this.bar.text = `$(inbox) ${statusText(state.counts)}`
        this.bar.tooltip = statusTooltip(state.counts)
        if (state.counts.urgent > 0) {
          this.bar.backgroundColor = new vscode.ThemeColor("statusBarItem.warningBackground")
        }
        break
      case "missing":
        this.bar.text = "$(warning) Zingatia: not found"
        this.bar.tooltip = "Click to see how to install Zingatia."
        break
    }
    this.bar.show()
  }

  // The page can send any message, so each one names a known type and a key of the list.
  private receive(message: { key?: unknown; type?: unknown }): void {
    const key = typeof message.key === "string" ? message.key : ""
    switch (message.type) {
      case "copy":
        void vscode.env.clipboard.writeText(installCommands).then(() => this.note("The commands are on your clipboard.", false))
        break
      case "done":
      case "later":
      case "open":
        void this.act(message.type, key)
        break
      case "explain":
        void this.explain(key)
        break
      case "guide":
        void vscode.env.openExternal(vscode.Uri.parse(installGuide, true))
        break
      case "ready":
        this.show()
        break
      case "setPath":
        void vscode.commands.executeCommand("workbench.action.openSettings", "zingatia.path")
        break
      case "undo":
        void this.undo()
        break
    }
  }

  private act(action: "done" | "later" | "open", key: string): Promise<void> {
    const item = this.find(key)
    if (!item) {
      return Promise.resolve()
    }
    if (action === "open" && !isHttps(item.url)) {
      this.note("Zingatia opens only links that start with https://.", false)
      return Promise.resolve()
    }
    return this.run(action, key)
  }

  private find(key: string) {
    return this.state.kind === "items" ? this.state.items.find((item) => item.key === key) : undefined
  }

  private run(action: Exclude<Action, "explain">, key: string): Promise<void> {
    this.enqueue(async () => {
      const answer = await zing(this.paths(), actionArgs(action, key))
      if (action === "undo") {
        this.note(answer.startsWith("zing has no action") ? "Zingatia has no action to undo." : "Zingatia reversed the last action.", false)
      } else {
        this.note(notes[action], action !== "open")
      }
    })
    return this.refresh()
  }

  // zing explain also marks the item as seen, and the owner sees it at this moment.
  private explain(key: string): Promise<void> {
    if (!this.find(key)) {
      return Promise.resolve()
    }
    return this.enqueue(async () => {
      const answer = await zing(this.paths(), actionArgs("explain", key))
      void this.view?.webview.postMessage({ key, text: reason(answer), type: "reason" })
    })
  }

  private note(message: string, undo: boolean): void {
    void this.view?.webview.postMessage({ text: message, type: "note", undo })
  }
}

function text(err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}
