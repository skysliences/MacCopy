// Run from the repository root with xcrun swift scripts/render-icon.swift.
// The same original shapes drive Icon Composer, legacy .icns and the support site.
import AppKit

let root = URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
let composer = "Maccy/AppIcon.icon/"
let assets = "Maccy/Assets.xcassets/"
let pages = [
  ("3 - Layer", "#71EDFF", "M299 156 H596 Q686 156 686 246 V612 Q686 702 596 702 H299 Q209 702 209 612 V246 Q209 156 299 156 Z"),
  ("2 - Layer", "#FFFFFF", "M434 285 H673 L829 441 V761 Q829 854 736 854 H434 Q341 854 341 761 V378 Q341 285 434 285 Z"),
  ("1 - Layer", "#AFCAFF", "M673 285 L829 441 H743 Q673 441 673 371 Z"),
  ("0 - Layer", "#424CD9", "M426 707 V498 C426 464 467 451 487 477 L585 603 L683 477 C703 451 744 464 744 498 V707 A34 34 0 0 1 676 707 V597 L612 680 Q585 714 558 680 L494 597 V707 A34 34 0 0 1 426 707 Z")
]
func write(_ text: String, to path: String) throws {
  try text.write(to: root.appending(path: path), atomically: true, encoding: .utf8)
}
func svg(_ shapes: String) -> String {
  """
  <svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
    \(shapes)
  </svg>

  """
}
for (name, color, path) in pages {
  try write(svg("<path fill=\"\(color)\" d=\"\(path)\"/>"), to: composer + "Assets/" + name + ".svg")
}
// Monochrome glyph uses a distinct pair of open sheets and an M cutout.
let status = """
<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 18 18">
  <path d="M2.4 12.2V3.9Q2.4 1.9 4.4 1.9H12" fill="none" stroke="black" stroke-width="1.65" stroke-linecap="round"/>
  <path fill="black" fill-rule="evenodd" d="M7.3 4.45H13.9Q16.4 4.45 16.4 6.95V14Q16.4 16.5 13.9 16.5H7.3Q4.8 16.5 4.8 14V6.95Q4.8 4.45 7.3 4.45Z M6.9 13.15V7.75Q6.9 6.45 8.27 7.04L10.6 10.1L12.93 7.04Q14.3 6.45 14.3 7.75V13.15A.8.8 0 0 1 12.7 13.15V10.05L11.2 12.04Q10.6 12.69 10 12.04L8.5 10.05V13.15A.8.8 0 0 1 6.9 13.15Z"/>
</svg>

"""
try write(status, to: assets + "StatusBarMenuImage.imageset/MochiClip.svg")

func render(size: Int) throws -> Data {
  let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8,
                             samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
                             bytesPerRow: 0, bitsPerPixel: 0)!
  let context = NSGraphicsContext(bitmapImageRep: rep)!
  NSGraphicsContext.saveGraphicsState()
  defer { NSGraphicsContext.restoreGraphicsState() }
  NSGraphicsContext.current = context
  let scale = CGFloat(size) / 1024
  context.cgContext.scaleBy(x: scale, y: scale)
  context.imageInterpolation = .high
  let tile = NSBezierPath(roundedRect: .init(x: 100, y: 100, width: 824, height: 824), xRadius: 186, yRadius: 186)
  func shadow(_ blur: CGFloat, _ dy: CGFloat, _ alpha: CGFloat) {
    context.cgContext.setShadow(offset: CGSize(width: 0, height: dy * scale), blur: blur * scale,
                                color: NSColor(srgbRed: 0.045, green: 0.027, blue: 0.33, alpha: alpha).cgColor)
  }
  shadow(22, -14, 0.28)
  NSColor.systemIndigo.setFill()
  tile.fill()
  shadow(0, 0, 0)
  NSGradient(colors: [
    NSColor(srgbRed: 0.32, green: 0.63, blue: 1, alpha: 1),
    NSColor(srgbRed: 0.29, green: 0.34, blue: 0.96, alpha: 1),
    NSColor(srgbRed: 0.23, green: 0.09, blue: 0.67, alpha: 1)
  ])!.draw(in: tile, angle: -54)
  NSColor.white.withAlphaComponent(0.3).setStroke()
  tile.lineWidth = 3
  tile.stroke()
  for (index, page) in pages.enumerated() {
    let data = try Data(contentsOf: root.appending(path: composer + "Assets/" + page.0 + ".svg"))
    guard let layer = NSImage(data: data) else { throw CocoaError(.fileReadCorruptFile) }
    if index < 2 { shadow(22, -10, 0.26) } else { shadow(0, 0, 0) }
    layer.draw(in: NSRect(x: 100, y: 100, width: 824, height: 824))
  }
  return rep.representation(using: .png, properties: [:])!
}
let catalog = assets + "AppIcon.appiconset/"
let info = try JSONSerialization.jsonObject(with: Data(contentsOf: root.appending(path: catalog + "Contents.json"))) as! [String: Any]
for image in info["images"] as! [[String: String]] {
  let size = Int(image["size"]!.split(separator: "x")[0])! * (image["scale"] == "2x" ? 2 : 1)
  let png = try render(size: size)
  try png.write(to: root.appending(path: catalog + image["filename"]!))
  if size == 512 { try png.write(to: root.appending(path: "docs/icon.png")) }
}
