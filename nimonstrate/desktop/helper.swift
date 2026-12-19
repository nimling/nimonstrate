import AppKit
import ApplicationServices
import CoreGraphics
import Foundation

struct Frame: Codable {
    var x: Double
    var y: Double
    var w: Double
    var h: Double
}

struct Window: Codable {
    var id: Int
    var pid: Int
    var app: String
    var title: String
    var layer: Int
    var frame: Frame
}

struct Element: Codable {
    var role: String
    var subrole: String
    var identifier: String
    var title: String
    var value: String
    var frame: Frame
    var enabled: Bool
    var focused: Bool
    var actions: [String]
    var children: [Element]
}

struct Access: Codable {
    var accessibility: Bool
    var screen: Bool
}

struct Acted: Codable {
    var via: String
    var x: Double
    var y: Double
}

struct Motion: Codable {
    var reduce: Bool
}

struct Failure: Codable {
    var error: String
    var permission: String
}

func emit<T: Encodable>(_ value: T) -> Never {
    let data = try! JSONEncoder().encode(value)
    FileHandle.standardOutput.write(data)
    exit(0)
}

func fail(_ message: String, permission: String = "") -> Never {
    let data = try! JSONEncoder().encode(Failure(error: message, permission: permission))
    FileHandle.standardOutput.write(data)
    exit(1)
}

func frame(of bounds: [String: Any]) -> Frame {
    Frame(
        x: (bounds["X"] as? Double) ?? 0,
        y: (bounds["Y"] as? Double) ?? 0,
        w: (bounds["Width"] as? Double) ?? 0,
        h: (bounds["Height"] as? Double) ?? 0)
}

func window(from info: [String: Any]) -> Window {
    Window(
        id: (info[kCGWindowNumber as String] as? Int) ?? 0,
        pid: (info[kCGWindowOwnerPID as String] as? Int) ?? 0,
        app: (info[kCGWindowOwnerName as String] as? String) ?? "",
        title: (info[kCGWindowName as String] as? String) ?? "",
        layer: (info[kCGWindowLayer as String] as? Int) ?? 0,
        frame: frame(of: (info[kCGWindowBounds as String] as? [String: Any]) ?? [:]))
}

func windows() -> [Window] {
    guard let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] else {
        fail("the window server returned no window list")
    }
    return list.map(window(from:))
}

func window(id: Int) -> Window {
    guard let list = CGWindowListCopyWindowInfo([.optionIncludingWindow], CGWindowID(id)) as? [[String: Any]], let info = list.first else {
        fail("no window with id \(id)")
    }
    return window(from: info)
}

func trusted() {
    if !AXIsProcessTrusted() {
        fail("Accessibility permission is missing", permission: "accessibility")
    }
}

func attribute(_ element: AXUIElement, _ name: String) -> AnyObject? {
    var value: AnyObject?
    let status = AXUIElementCopyAttributeValue(element, name as CFString, &value)
    if status == .apiDisabled {
        fail("Accessibility permission is missing", permission: "accessibility")
    }
    return status == .success ? value : nil
}

func text(_ value: AnyObject?) -> String {
    if let string = value as? String {
        return string
    }
    if let number = value as? NSNumber {
        return number.stringValue
    }
    return ""
}

func frame(of element: AXUIElement) -> Frame {
    var point = CGPoint.zero
    var size = CGSize.zero
    if let position = attribute(element, kAXPositionAttribute), CFGetTypeID(position) == AXValueGetTypeID() {
        AXValueGetValue(position as! AXValue, .cgPoint, &point)
    }
    if let extent = attribute(element, kAXSizeAttribute), CFGetTypeID(extent) == AXValueGetTypeID() {
        AXValueGetValue(extent as! AXValue, .cgSize, &size)
    }
    guard point.x.isFinite, point.y.isFinite, size.width.isFinite, size.height.isFinite else { return Frame(x: 0, y: 0, w: 0, h: 0) }
    return Frame(x: Double(point.x), y: Double(point.y), w: Double(size.width), h: Double(size.height))
}

func children(of element: AXUIElement) -> [AXUIElement] {
    (attribute(element, kAXChildrenAttribute) as? [AXUIElement]) ?? []
}

func actions(of element: AXUIElement) -> [String] {
    var names: CFArray?
    guard AXUIElementCopyActionNames(element, &names) == .success, let list = names as? [String] else {
        return []
    }
    return list
}

func read(_ element: AXUIElement, depth: Int) -> Element {
    var title = text(attribute(element, kAXTitleAttribute))
    if title.isEmpty {
        title = text(attribute(element, kAXDescriptionAttribute))
    }
    let below = depth == 1 ? [] : children(of: element).map { read($0, depth: depth - 1) }
    return Element(
        role: text(attribute(element, kAXRoleAttribute)),
        subrole: text(attribute(element, kAXSubroleAttribute)),
        identifier: text(attribute(element, "AXIdentifier")),
        title: title,
        value: text(attribute(element, kAXValueAttribute)),
        frame: frame(of: element),
        enabled: (attribute(element, kAXEnabledAttribute) as? Bool) ?? true,
        focused: (attribute(element, kAXFocusedAttribute) as? Bool) ?? false,
        actions: actions(of: element),
        children: below)
}

func application(_ pid: Int) -> AXUIElement {
    let app = AXUIElementCreateApplication(pid_t(pid))
    AXUIElementSetMessagingTimeout(app, 5)
    return app
}

func accessibilityWindow(id: Int) -> AXUIElement {
    trusted()
    let target = window(id: id)
    let app = application(target.pid)
    var value: AnyObject?
    let status = AXUIElementCopyAttributeValue(app, kAXWindowsAttribute as CFString, &value)
    guard status == .success, let list = value as? [AXUIElement] else {
        fail("\(target.app) did not answer the accessibility request for its windows (AXError \(status.rawValue))")
    }
    for candidate in list {
        let found = frame(of: candidate)
        if abs(found.x - target.frame.x) <= 1 && abs(found.y - target.frame.y) <= 1 && abs(found.w - target.frame.w) <= 1 && abs(found.h - target.frame.h) <= 1 {
            return candidate
        }
    }
    if CGDisplayIsAsleep(CGMainDisplayID()) != 0 {
        fail("the display is asleep, and \(target.app) answers no accessibility window while it is; wake the display and run again")
    }
    fail("\(target.app) reports no accessibility window at the frame of window \(id)")
}

func element(in root: AXUIElement, path: String) -> AXUIElement {
    var current = root
    for step in path.split(separator: ".") {
        let below = children(of: current)
        guard let index = Int(step), index >= 0, index < below.count else {
            fail("the tree changed: no element at \(path)")
        }
        current = below[index]
    }
    return current
}

func mouse(_ type: CGEventType, at point: CGPoint) {
    guard let event = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: point, mouseButton: .left) else {
        fail("could not create the mouse event")
    }
    event.post(tap: .cghidEventTap)
}

func click(id: Int, path: String) -> Acted {
    let found = element(in: accessibilityWindow(id: id), path: path)
    let box = frame(of: found)
    let centre = CGPoint(x: box.x + box.w / 2, y: box.y + box.h / 2)
    if actions(of: found).contains(kAXPressAction as String) {
        let status = AXUIElementPerformAction(found, kAXPressAction as CFString)
        if status != .success {
            fail("the press action failed (AXError \(status.rawValue))")
        }
        return Acted(via: "press", x: Double(centre.x), y: Double(centre.y))
    }
    mouse(.leftMouseDown, at: centre)
    mouse(.leftMouseUp, at: centre)
    return Acted(via: "event", x: Double(centre.x), y: Double(centre.y))
}

func type(pid: Int, text: String) -> Acted {
    trusted()
    for character in text {
        let units = Array(String(character).utf16)
        for down in [true, false] {
            guard let event = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: down) else {
                fail("could not create the key event")
            }
            event.keyboardSetUnicodeString(stringLength: units.count, unicodeString: units)
            event.postToPid(pid_t(pid))
        }
        usleep(4000)
    }
    return Acted(via: "event", x: 0, y: 0)
}

func press(pid: Int, code: Int, flags: UInt64, text: String) -> Acted {
    trusted()
    let units = Array(text.utf16)
    for down in [true, false] {
        guard let event = CGEvent(keyboardEventSource: nil, virtualKey: CGKeyCode(code), keyDown: down) else {
            fail("could not create the key event")
        }
        event.flags = CGEventFlags(rawValue: flags)
        if !units.isEmpty {
            event.keyboardSetUnicodeString(stringLength: units.count, unicodeString: units)
        }
        event.postToPid(pid_t(pid))
        usleep(30000)
    }
    return Acted(via: "event", x: 0, y: 0)
}

func menu(pid: Int, menu: String, item: String) -> Acted {
    trusted()
    let app = application(pid)
    guard let bar = attribute(app, kAXMenuBarAttribute) else {
        fail("the app reports no menu bar")
    }
    guard let top = children(of: bar as! AXUIElement).first(where: { text(attribute($0, kAXTitleAttribute)) == menu }) else {
        fail("no menu named \(menu)")
    }
    let entries = children(of: top).flatMap { children(of: $0) }
    guard let entry = entries.first(where: { text(attribute($0, kAXTitleAttribute)) == item }) else {
        fail("no item named \(item) in the menu \(menu)")
    }
    let status = AXUIElementPerformAction(entry, kAXPressAction as CFString)
    if status != .success {
        fail("the menu item did not press (AXError \(status.rawValue))")
    }
    return Acted(via: "press", x: 0, y: 0)
}

let arguments = Array(CommandLine.arguments.dropFirst())

switch arguments.first ?? "" {
case "access":
    emit(Access(accessibility: AXIsProcessTrusted(), screen: CGPreflightScreenCaptureAccess()))
case "motion":
    emit(Motion(reduce: NSWorkspace.shared.accessibilityDisplayShouldReduceMotion))
case "windows":
    emit(windows())
case "tree" where arguments.count == 3:
    emit(read(accessibilityWindow(id: Int(arguments[1]) ?? 0), depth: Int(arguments[2]) ?? 0))
case "click" where arguments.count == 3:
    emit(click(id: Int(arguments[1]) ?? 0, path: arguments[2]))
case "type" where arguments.count == 3:
    emit(type(pid: Int(arguments[1]) ?? 0, text: arguments[2]))
case "press" where arguments.count == 5:
    emit(press(pid: Int(arguments[1]) ?? 0, code: Int(arguments[2]) ?? 0, flags: UInt64(arguments[3]) ?? 0, text: arguments[4]))
case "menu" where arguments.count == 4:
    emit(menu(pid: Int(arguments[1]) ?? 0, menu: arguments[2], item: arguments[3]))
default:
    fail("usage: access | motion | windows | tree <window> <depth> | click <window> <path> | type <pid> <text> | press <pid> <keycode> <flags> <text> | menu <pid> <menu> <item>")
}
