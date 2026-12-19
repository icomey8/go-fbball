// render.swift draws one solid rounded tile per lineup slot, the badges the
// My Roster page shows in terminals with Kitty graphics.
//
//	swift badges/render.swift <outdir> <aspect>
//
// aspect is the tile's width over its height. A badge fills 3 cells by 1
// row, so for 14x32 px cells it is 3*14/32 = 1.3125.
import AppKit

func hex(_ rgb: Int) -> NSColor {
  NSColor(srgbRed: CGFloat((rgb >> 16) & 0xFF) / 255, green: CGFloat((rgb >> 8) & 0xFF) / 255,
          blue: CGFloat(rgb & 0xFF) / 255, alpha: 1)
}

let out = CommandLine.arguments[1]
let aspect = Double(CommandLine.arguments[2])!
let guard_ = hex(0x5C9EFF), forward = hex(0x73D98C)
let slots: [(String, NSColor)] = [
  ("PG", guard_), ("SG", guard_), ("G", guard_),
  ("SF", forward), ("PF", forward), ("F", forward),
  ("C", hex(0xC78CFF)), ("UT", hex(0x59D9E6)), ("BE", hex(0x9E9E9E)), ("IR", hex(0xFF6B6B)),
]

let h = 96, w = Int((Double(h) * aspect).rounded())
for (slot, color) in slots {
  let rep = NSBitmapImageRep(
    bitmapDataPlanes: nil, pixelsWide: w, pixelsHigh: h, bitsPerSample: 8, samplesPerPixel: 4,
    hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
  NSGraphicsContext.saveGraphicsState()
  NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
  // Inset the tile so badges on neighboring rows don't touch.
  let tile = NSRect(x: 3, y: 9, width: Double(w) - 6, height: Double(h) - 18)
  color.setFill()
  NSBezierPath(roundedRect: tile, xRadius: tile.height * 0.4, yRadius: tile.height * 0.4).fill()
  let font = NSFont.systemFont(ofSize: tile.height * 0.66, weight: .heavy)
  let text = NSAttributedString(
    string: slot, attributes: [.font: font, .foregroundColor: NSColor(white: 0.08, alpha: 1)])
  let size = text.size()
  text.draw(at: NSPoint(x: tile.midX - size.width / 2, y: tile.midY - size.height / 2 + 0.5))
  NSGraphicsContext.restoreGraphicsState()
  try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "\(out)/\(slot).png"))
}
