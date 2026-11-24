import AppKit
import SwiftUI

/// Theme: giao diện sáng cố định.
enum Theme {
    static let bg = Color(red: 0.965, green: 0.969, blue: 0.976)
    static let card = Color.white
    static let border = Color(red: 0.902, green: 0.910, blue: 0.922)
    static let track = Color(red: 0.933, green: 0.941, blue: 0.953)
    static let text = Color(red: 0.122, green: 0.137, blue: 0.157)
    static let muted = Color(red: 0.420, green: 0.447, blue: 0.502)
    static let ok = Color(red: 0.133, green: 0.639, blue: 0.408)
    static let warn = Color(red: 0.918, green: 0.596, blue: 0.106)
    static let bad = Color(red: 0.863, green: 0.243, blue: 0.231)

    static func accent(_ provider: String) -> Color {
        switch provider {
        case "claude": Color(red: 0.851, green: 0.467, blue: 0.341)
        case "gpt": Color(red: 0.063, green: 0.639, blue: 0.498)
        case "agy": Color(red: 0.259, green: 0.522, blue: 0.957)
        case "muse": Color(red: 0.486, green: 0.227, blue: 0.929)
        default: muted
        }
    }

    static func level(_ used: Double) -> Color { used >= 80 ? bad : used >= 50 ? warn : ok }
}

/// menuBarImage: icon + % vẽ thành ảnh template (label chữ của MenuBarExtra không hiện ổn định).
func menuBarImage(_ text: String) -> NSImage {
    let font = NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
    let attrs: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: NSColor.black]
    let str = NSAttributedString(string: text, attributes: attrs)
    let symbol = NSImage(systemSymbolName: "gauge.medium", accessibilityDescription: "quota")?
        .withSymbolConfiguration(.init(pointSize: 13, weight: .semibold))
    let iconW = symbol?.size.width ?? 0
    let size = NSSize(width: ceil(iconW + 4 + str.size().width), height: 18)
    let img = NSImage(size: size, flipped: false) { _ in
        if let symbol {
            symbol.draw(in: NSRect(x: 0, y: (18 - symbol.size.height) / 2, width: symbol.size.width, height: symbol.size.height))
        }
        str.draw(at: NSPoint(x: iconW + 4, y: (18 - str.size().height) / 2))
        return true
    }
    img.isTemplate = true
    return img
}
