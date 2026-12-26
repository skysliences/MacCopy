import Cocoa

class About {
  @objc
  func openAbout(_ sender: NSMenuItem?) {
    let credits = NSMutableAttributedString()
    let links = [
      ("GitHub", "https://github.com/skysliences/MacCopy"),
      (NSLocalizedString("Support", tableName: "Privacy", comment: ""), "mailto:skykyrens@gmail.com"),
      (NSLocalizedString("Policy", tableName: "Privacy", comment: ""), PrivacyLinks.policyURL?.absoluteString)
    ]
    for (label, address) in links {
      guard let address else { continue }
      if credits.length > 0 { credits.append(NSAttributedString(string: "    ")) }
      credits.append(NSAttributedString(string: label, attributes: [.link: address]))
    }
    let attribution = NSLocalizedString("Based on Maccy · MIT License", comment: "Open-source attribution")
    credits.append(NSAttributedString(string: "\n\n" + attribution,
                                      attributes: [.foregroundColor: NSColor.secondaryLabelColor]))
    credits.setAlignment(.center, range: NSRange(location: 0, length: credits.length))
    NSApp.activate()
    NSApp.orderFrontStandardAboutPanel(options: [
      .applicationName: MochiClipBrand.displayName, .applicationIcon: MochiClipBrand.icon, .credits: credits
    ])
  }
}

enum MochiClipBrand {
  static let displayName = Bundle.main.object(forInfoDictionaryKey: "CFBundleDisplayName") as? String ?? "MochiClip"

  // Avoid stale artwork cached for a previous build with the same bundle ID.
  static let icon: NSImage = {
    if let url = Bundle.main.url(forResource: "AppIcon", withExtension: "icns"),
       let image = NSImage(contentsOf: url) {
      return image
    }
    return NSApp.applicationIconImage
  }()
}
