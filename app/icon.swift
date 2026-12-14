// Làm icon app từ docs/logo.png: cắt lấy ô logo (bỏ nền + watermark góc), bo góc, đặt vào canvas 1024 lề 100px theo grid icon macOS.
// Dùng: swift icon.swift <logo.png> <out.png>
import AppKit

let src = NSImage(contentsOfFile: CommandLine.arguments[1])!
// Vùng ô logo trong ảnh gốc 1024x1024 (gốc toạ độ dưới-trái). ponytail: toạ độ cứng, đổi logo thì đo lại.
let tile = NSRect(x: 164, y: 164, width: 698, height: 698)

let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: 1024, pixelsHigh: 1024,
                           bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                           colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
let box = NSRect(x: 100, y: 100, width: 824, height: 824)
NSBezierPath(roundedRect: box, xRadius: 185, yRadius: 185).addClip()
src.draw(in: box, from: tile, operation: .copy, fraction: 1)
NSGraphicsContext.current?.flushGraphics()
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: CommandLine.arguments[2]))
