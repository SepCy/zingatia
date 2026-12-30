"""Runs the checks of the page in WebKitGTK, the engine of the desktop app on Linux. bin/page-test.sh starts it.

Usage: python3 bin/webkit-test.py <folder with the page> < lines of name|page|width,height
"""

import sys

import gi

gi.require_version("Gtk", "4.0")
gi.require_version("WebKit", "6.0")
from gi.repository import GLib, Gtk, WebKit

AT_ONCE = 8
SECONDS = 30
# The checks add this element at the end.
RESULT = "document.getElementById('result')?.textContent ?? ''"


def main():
    root = sys.argv[1]
    waiting = [line.strip().split("|") for line in sys.stdin if line.strip()]
    order = [name for name, _, _ in waiting]
    results = {}
    loop = GLib.MainLoop()

    def start():
        if waiting:
            name, page, size = waiting.pop(0)
            run(f"file://{root}/{page}", size, lambda text: finish(name, text))

    def finish(name, text):
        results[name] = text
        if len(results) == len(order):
            loop.quit()
        start()

    Gtk.init()
    # On some desktops, the font has no size. WebKitGTK then gives the text of a button the size 0, if the page sets none.
    Gtk.Settings.get_default().set_property("gtk-font-name", "Sans")
    for _ in range(AT_ONCE):
        start()
    loop.run()
    for name in order:
        print(f"{name:<10} {results[name]}")
    return any(text != "ok" for text in results.values())


def run(uri, size, done):
    width, height = map(int, size.split(","))
    settings = WebKit.Settings(allow_file_access_from_file_urls=True, allow_universal_access_from_file_urls=True)
    features = WebKit.Settings.get_all_features()
    for i in range(features.get_length()):
        # Nobody looks at these windows, and WebKit makes the timers of a hidden page slow.
        if features.get(i).get_identifier() in ("DOMTimersThrottling", "HiddenPageDOMTimerThrottling"):
            settings.set_feature_enabled(features.get(i), False)
    view = WebKit.WebView(network_session=WebKit.NetworkSession.new_ephemeral(), settings=settings)
    window = Gtk.Window(child=view, decorated=False, default_height=height, default_width=width)
    end = GLib.get_monotonic_time() + SECONDS * 1_000_000

    def ask():
        view.evaluate_javascript(RESULT, -1, None, None, None, answer)
        return False

    def answer(_, task):
        try:
            text = view.evaluate_javascript_finish(task).to_string()
        except GLib.Error as err:
            text = f"error: {err.message}"
        if not text and GLib.get_monotonic_time() < end:
            GLib.timeout_add(100, ask)
            return
        window.destroy()
        done(text or "no result")

    view.load_uri(uri)
    window.present()
    GLib.timeout_add(300, ask)


sys.exit(main())
