// Helps bin/mac-test.sh. "<x> <y>" clicks there, and "windows" prints the windows of zing-app.
import ApplicationServices
import Foundation

let args = CommandLine.arguments.dropFirst()
if args.first == "windows" {
	let all = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] ?? []
	for window in all where window[kCGWindowOwnerName as String] as? String == "Zingatia" || window[kCGWindowOwnerName as String] as? String == "zing-app" {
		guard let bounds = window[kCGWindowBounds as String] as? NSDictionary, let box = CGRect(dictionaryRepresentation: bounds) else { continue }
		let shown = window[kCGWindowIsOnscreen as String] as? Bool ?? false
		print("\(Int(box.width.rounded(.up)))x\(Int(box.height.rounded(.up))) \(shown ? box.minY < 100 ? "top" : "low" : "hidden") at \(Int(box.minX)),\(Int(box.minY)) level \(window[kCGWindowLayer as String] ?? "?")")
	}
	print("can click: \(AXIsProcessTrusted())")
	exit(0)
}
let numbers = args.compactMap(Double.init)
guard numbers.count == 2 else { exit(1) }
let point = CGPoint(x: numbers[0], y: max(numbers[1], 15))
// In a full screen, the menu bar is above the screen, and it comes only when the mouse is at the top.
for (type, wait) in [(CGEventType.mouseMoved, 1_500_000), (.leftMouseDown, 100_000), (.leftMouseUp, 100_000)] as [(CGEventType, UInt32)] {
	let at = type == .mouseMoved ? CGPoint(x: point.x, y: 0) : point
	CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: at, mouseButton: .left)?.post(tap: .cghidEventTap)
	usleep(wait)
}
