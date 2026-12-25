import AppKit
import ApplicationServices
import CoreGraphics
import Foundation
import ImageIO
import Vision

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

struct Line: Codable {
    var text: String
    var confidence: Double
    var box: Frame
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

func displays() -> [Frame] {
    var count: UInt32 = 0
    var ids = [CGDirectDisplayID](repeating: 0, count: 16)
    guard CGGetActiveDisplayList(16, &ids, &count) == .success else {
        fail("the window server returned no display list")
    }
    return ids.prefix(Int(count)).map { id in
        let bounds = CGDisplayBounds(id)
        return Frame(x: Double(bounds.minX), y: Double(bounds.minY), w: Double(bounds.width), h: Double(bounds.height))
    }
}

func topmost(at point: CGPoint?) -> Int {
    guard let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] else {
        fail("the window server returned no window list")
    }
    for info in list {
        let found = window(from: info)
        let alpha = (info[kCGWindowAlpha as String] as? Double) ?? 1
        if alpha <= 0 || found.layer < 0 {
            continue
        }
        if let point = point {
            let area = CGRect(x: found.frame.x, y: found.frame.y, width: found.frame.w, height: found.frame.h)
            if found.layer < 20 && area.contains(point) {
                return found.pid
            }
        } else if found.layer == 0 {
            return found.pid
        }
    }
    return 0
}

func front(id: Int, at point: CGPoint?) {
    trusted()
    if CGDisplayIsAsleep(CGMainDisplayID()) != 0 {
        fail("the display is asleep, and no window takes input while it is; wake the display and run again")
    }
    let target = window(id: id)
    let app = application(target.pid)
    AXUIElementSetAttributeValue(app, kAXFrontmostAttribute as CFString, kCFBooleanTrue)
    NSRunningApplication(processIdentifier: pid_t(target.pid))?.activate()
    if let list = attribute(app, kAXWindowsAttribute) as? [AXUIElement] {
        for candidate in list {
            let found = frame(of: candidate)
            if abs(found.x - target.frame.x) <= 1 && abs(found.y - target.frame.y) <= 1 && abs(found.w - target.frame.w) <= 1 && abs(found.h - target.frame.h) <= 1 {
                AXUIElementPerformAction(candidate, kAXRaiseAction as CFString)
                break
            }
        }
    }
    for _ in 0..<40 {
        usleep(50000)
        if topmost(at: point) == target.pid {
            return
        }
    }
    fail("\(target.app) did not come to the front, so no event was sent: another window is over the point or holds the focus")
}

func post(_ event: CGEvent?, flags: UInt64) {
    guard let event = event else {
        fail("could not create the input event")
    }
    event.flags = CGEventFlags(rawValue: flags)
    event.post(tap: .cghidEventTap)
}

func modifierCodes(_ flags: UInt64) -> [(CGKeyCode, UInt64)] {
    let all: [(CGKeyCode, UInt64)] = [(59, 0x40000), (58, 0x80000), (56, 0x20000), (55, 0x100000)]
    return all.filter { flags & $0.1 != 0 }
}

func keys(id: Int, pid: Int, code: Int, flags: UInt64, text: String, hold: Int, times: Int, forward: Bool) -> Acted {
    if forward {
        front(id: id, at: nil)
    } else {
        trusted()
    }
    signal(SIGINT, SIG_IGN)
    signal(SIGTERM, SIG_IGN)
    let units = Array(text.utf16)
    let alone = code >= 54 && code <= 62
    let modifiers = alone ? [] : modifierCodes(flags)
    func send(_ key: CGKeyCode, _ down: Bool, _ held: UInt64, _ characters: [UniChar]) {
        guard let event = CGEvent(keyboardEventSource: nil, virtualKey: key, keyDown: down) else {
            fail("could not create the key event")
        }
        event.flags = CGEventFlags(rawValue: held)
        if !characters.isEmpty {
            event.keyboardSetUnicodeString(stringLength: characters.count, unicodeString: characters)
        }
        if forward {
            event.post(tap: .cghidEventTap)
        } else {
            event.postToPid(pid_t(pid))
        }
        usleep(8000)
    }
    for round in 0..<max(1, times) {
        if round > 0 {
            usleep(60000)
        }
        var held: UInt64 = 0
        for modifier in modifiers {
            held |= modifier.1
            send(modifier.0, true, held, [])
        }
        send(CGKeyCode(code), true, flags, units)
        usleep(useconds_t(max(30, hold) * 1000))
        send(CGKeyCode(code), false, alone ? 0 : flags, units)
        for modifier in modifiers.reversed() {
            held &= ~modifier.1
            send(modifier.0, false, held, [])
        }
    }
    return Acted(via: "event", x: 0, y: 0)
}

func pointer(id: Int, action: String, from: CGPoint, to: CGPoint, button: String, clicks: Int, hold: Int, steps: Int, flags: UInt64) -> Acted {
    let target = window(id: id)
    func screen(_ point: CGPoint) -> CGPoint {
        if point.x < 0 || point.y < 0 || Double(point.x) >= target.frame.w || Double(point.y) >= target.frame.h {
            fail("the point \(point.x),\(point.y) is outside the window of \(target.frame.w) x \(target.frame.h) points")
        }
        return CGPoint(x: target.frame.x + Double(point.x), y: target.frame.y + Double(point.y))
    }
    let start = screen(from)
    let end = action == "drag" ? screen(to) : start
    front(id: id, at: start)
    signal(SIGINT, SIG_IGN)
    signal(SIGTERM, SIG_IGN)
    let kinds: [String: (CGMouseButton, CGEventType, CGEventType, CGEventType)] = [
        "left": (.left, .leftMouseDown, .leftMouseUp, .leftMouseDragged),
        "right": (.right, .rightMouseDown, .rightMouseUp, .rightMouseDragged),
        "middle": (.center, .otherMouseDown, .otherMouseUp, .otherMouseDragged),
    ]
    let kind = kinds[button] ?? kinds["left"]!
    var last = CGEvent(source: nil)?.location ?? start
    func send(_ type: CGEventType, _ point: CGPoint, state: Int = 0) {
        let event = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: point, mouseButton: kind.0)
        event?.setIntegerValueField(.mouseEventDeltaX, value: Int64((point.x - last.x).rounded()))
        event?.setIntegerValueField(.mouseEventDeltaY, value: Int64((point.y - last.y).rounded()))
        if state > 0 {
            event?.setIntegerValueField(.mouseEventClickState, value: Int64(state))
        }
        last = point
        post(event, flags: flags)
        usleep(16000)
    }
    func travel(_ type: CGEventType, _ begin: CGPoint, _ finish: CGPoint) {
        for step in 1...max(1, steps) {
            let part = Double(step) / Double(max(1, steps))
            send(type, CGPoint(x: begin.x + (finish.x - begin.x) * part, y: begin.y + (finish.y - begin.y) * part))
        }
    }
    switch action {
    case "move":
        travel(.mouseMoved, last, start)
    case "click":
        send(.mouseMoved, start)
        for count in 1...max(1, clicks) {
            send(kind.1, start, state: count)
            usleep(useconds_t(max(30, hold) * 1000))
            send(kind.2, start, state: count)
        }
    case "drag":
        send(.mouseMoved, start)
        send(kind.1, start, state: 1)
        usleep(useconds_t(max(50, hold) * 1000))
        travel(kind.3, start, end)
        send(kind.2, end, state: 1)
    case "scroll":
        send(.mouseMoved, start)
        post(CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 2, wheel1: Int32(-to.y), wheel2: Int32(-to.x), wheel3: 0), flags: flags)
    default:
        fail("no mouse action \(action)")
    }
    usleep(30000)
    return Acted(via: "event", x: Double(end.x), y: Double(end.y))
}

func recognise(path: String, needle: String) -> [Line] {
    guard let source = CGImageSourceCreateWithURL(URL(fileURLWithPath: path) as CFURL, nil), let image = CGImageSourceCreateImageAtIndex(source, 0, nil) else {
        fail("no readable picture at \(path)")
    }
    let request = VNRecognizeTextRequest()
    request.recognitionLevel = .accurate
    request.usesLanguageCorrection = false
    do {
        try VNImageRequestHandler(cgImage: image, options: [:]).perform([request])
    } catch {
        fail("the Vision framework did not read the picture: \(error.localizedDescription)")
    }
    let width = Double(image.width)
    let height = Double(image.height)
    var lines: [Line] = []
    for observation in request.results ?? [] {
        guard let candidate = observation.topCandidates(1).first else { continue }
        var bounds = observation.boundingBox
        if !needle.isEmpty {
            guard let range = candidate.string.range(of: needle, options: .caseInsensitive) else { continue }
            if let part = try? candidate.boundingBox(for: range) {
                bounds = part.boundingBox
            }
        }
        lines.append(Line(
            text: candidate.string,
            confidence: Double(candidate.confidence),
            box: Frame(x: Double(bounds.minX) * width, y: (1 - Double(bounds.maxY)) * height, w: Double(bounds.width) * width, h: Double(bounds.height) * height)))
    }
    return lines.sorted { ($0.box.y, $0.box.x) < ($1.box.y, $1.box.x) }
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
case "displays":
    emit(displays())
case "focus" where arguments.count == 2:
    front(id: Int(arguments[1]) ?? 0, at: nil)
    emit(Acted(via: "raise", x: 0, y: 0))
case "keys" where arguments.count == 9:
    emit(keys(id: Int(arguments[1]) ?? 0, pid: Int(arguments[2]) ?? 0, code: Int(arguments[3]) ?? 0, flags: UInt64(arguments[4]) ?? 0, text: arguments[5], hold: Int(arguments[6]) ?? 0, times: Int(arguments[7]) ?? 1, forward: arguments[8] == "front"))
case "mouse" where arguments.count == 12:
    let numbers = arguments[3...6].map { Double($0) ?? 0 }
    emit(pointer(id: Int(arguments[1]) ?? 0, action: arguments[2], from: CGPoint(x: numbers[0], y: numbers[1]), to: CGPoint(x: numbers[2], y: numbers[3]), button: arguments[7], clicks: Int(arguments[8]) ?? 1, hold: Int(arguments[9]) ?? 0, steps: Int(arguments[10]) ?? 1, flags: UInt64(arguments[11]) ?? 0))
case "ocr" where arguments.count == 3:
    emit(recognise(path: arguments[1], needle: arguments[2]))
default:
    fail("usage: access | motion | windows | displays | tree <window> <depth> | click <window> <path> | type <pid> <text> | press <pid> <keycode> <flags> <text> | menu <pid> <menu> <item> | focus <window> | keys <window> <pid> <keycode> <flags> <text> <hold> <times> <front|background> | mouse <window> <action> <x> <y> <x2> <y2> <button> <clicks> <hold> <steps> <flags> | ocr <png> <needle>")
}
