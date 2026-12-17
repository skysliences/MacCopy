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
    credits.append(NSAttributedString(string: "\n\nBased on Maccy · MIT License\nMac is a trademark of Apple Inc.",
                                      attributes: [.foregroundColor: NSColor.secondaryLabelColor]))
    credits.setAlignment(.center, range: NSRange(location: 0, length: credits.length))
    NSApp.activate()
    NSApp.orderFrontStandardAboutPanel(options: [.credits: credits, .applicationIcon: MacCopyBrand.icon])
  }
}

// The system icon cache may still contain artwork from a previous development
// build with the same bundle ID. Always use this build's asset in our UI.
enum MacCopyBrand {
  static let icon: NSImage = {
    if let url = Bundle.main.url(forResource: "AppIcon", withExtension: "icns"),
       let image = NSImage(contentsOf: url) {
      return image
    }
    return NSApp.applicationIconImage
  }()
}
