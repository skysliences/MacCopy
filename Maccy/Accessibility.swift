import AppKit

struct Accessibility {
  // Only check after a user explicitly chooses to paste into another app.
  static func canPaste() -> Bool {
    #if DEBUG
    guard !AppDelegate.isTesting, !History.isRunningUnitTests else { return false }
    #endif
    guard !AXIsProcessTrusted() else { return true }
    let alert = NSAlert()
    alert.messageText = NSLocalizedString("PasteTitle", tableName: "Privacy", comment: "")
    alert.informativeText = NSLocalizedString("PasteDetail", tableName: "Privacy", comment: "")
    alert.addButton(withTitle: NSLocalizedString("KeepCopy", tableName: "Privacy", comment: ""))
    alert.addButton(withTitle: NSLocalizedString("SystemSettings", tableName: "Privacy", comment: ""))
    if alert.runModal() == .alertSecondButtonReturn,
       let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility") {
      NSWorkspace.shared.open(url)
    }
    return false
  }
}
