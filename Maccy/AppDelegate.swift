import Defaults
import KeyboardShortcuts
import SwiftUI

class AppDelegate: NSObject, NSApplicationDelegate {
  #if DEBUG
  nonisolated static let isTesting = CommandLine.arguments.contains("enable-testing")
  #else
  nonisolated static let isTesting = false
  #endif
  private var welcomeWindow: NSWindow?
  private var quittingForSyncChange = false
  var panel: FloatingPanel<ContentView>!

  @objc
  private lazy var statusItem: NSStatusItem = {
    let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    statusItem.behavior = .removalAllowed
    statusItem.button?.action = #selector(performStatusItemClick)
    statusItem.button?.image = Defaults[.menuIcon].image
    statusItem.button?.imagePosition = .imageLeft
    statusItem.button?.target = self
    return statusItem
  }()

  // Base accessibility label for the status item; kept separate from the optional
  // dynamic `title` (recent copy text) so VoiceOver always announces something
  // meaningful even when that preference is off or the app is disabled.
  private func updateStatusItemAccessibilityLabel() {
    var accessibilityLabel = NSLocalizedString("status_item_accessibility_label", comment: "")
    if isStatusItemDisabled {
      accessibilityLabel += " — \(NSLocalizedString("status_item_disabled_accessibility_suffix", comment: ""))"
    }
    statusItem.button?.setAccessibilityLabel(accessibilityLabel)
  }

  private var isStatusItemDisabled: Bool {
    !Defaults[.captureConsent] || Defaults[.ignoreEvents] || Defaults[.enabledPasteboardTypes].isEmpty
  }

  private var statusItemVisibilityObserver: NSKeyValueObservation?

  func applicationDidFinishLaunching(_ notification: Notification) {
    #if DEBUG
    if Self.isTesting || History.isRunningUnitTests {
      UserDefaults.standard.removePersistentDomain(forName: Defaults.Keys.testingSuiteName)
      Defaults[.captureConsent] = true
      Defaults[.cloudSyncConsent] = false
      Defaults[.privacySetupComplete] = true
    }
    #endif
    guard Defaults[.privacySetupComplete] else {
      presentWelcome()
      return
    }
    startApplication()
  }

  private func presentWelcome() {
    let welcome = PrivacyWelcome { [weak self] capture, cloud in
      guard let self, welcomeWindow != nil else { return }
      Defaults[.captureConsent] = capture
      #if !MACCOPY_LOCAL
      Defaults[.cloudSyncConsent] = cloud
      #endif
      Defaults[.privacySetupComplete] = true
      welcomeWindow?.close()
      welcomeWindow = nil
      startApplication()
      panel.open(height: AppState.shared.popup.minimumHeight, at: .center)
    }
    let window = NSWindow(contentViewController: NSHostingController(rootView: welcome))
    window.title = MochiClipBrand.displayName
    window.styleMask = [.titled, .fullSizeContentView]
    window.isMovableByWindowBackground = true
    window.titleVisibility = .hidden
    window.titlebarAppearsTransparent = true
    window.isReleasedWhenClosed = false
    window.center()
    welcomeWindow = window
    NSApp.activate()
    window.makeKeyAndOrderFront(nil)
  }

  private func startApplication() { // swiftlint:disable:this function_body_length
    guard panel == nil else { return }
    // Bridge FloatingPanel via AppDelegate.
    AppState.shared.appDelegate = self

    #if MACCOPY_LOCAL
    UpdateChecker.shared.start()
    #endif

    Clipboard.shared.onNewCopy { History.shared.add($0) }
    Clipboard.shared.start()

    Task {
      for await _ in Defaults.updates(.clipboardCheckInterval, initial: false) {
        Clipboard.shared.restart()
      }
    }

    statusItemVisibilityObserver = observe(\.statusItem.isVisible, options: .new) { _, change in
      if let newValue = change.newValue, Defaults[.showInStatusBar] != newValue {
        Defaults[.showInStatusBar] = newValue
      }
    }

    Task {
      for await value in Defaults.updates(.showInStatusBar) {
        statusItem.isVisible = value
      }
    }

    Task {
      for await value in Defaults.updates(.menuIcon, initial: false) {
        statusItem.button?.image = value.image
      }
    }

    synchronizeMenuIconText()
    Task {
      for await value in Defaults.updates(.showRecentCopyInMenuBar) {
        if value {
          statusItem.button?.title = AppState.shared.menuIconText
        } else {
          statusItem.button?.title = ""
        }
      }
    }

    updateStatusItemAccessibilityLabel()

    Task {
      for await _ in Defaults.updates(.ignoreEvents) {
        statusItem.button?.appearsDisabled = isStatusItemDisabled
        updateStatusItemAccessibilityLabel()
      }
    }

    Task {
      for await _ in Defaults.updates(.enabledPasteboardTypes) {
        statusItem.button?.appearsDisabled = isStatusItemDisabled
        updateStatusItemAccessibilityLabel()
      }
    }

    Task {
      for await _ in Defaults.updates(.captureConsent) {
        statusItem.button?.appearsDisabled = isStatusItemDisabled
        updateStatusItemAccessibilityLabel()
      }
    }

    migrateUserDefaults()
    disableUnusedGlobalHotkeys()
    if Storage.shared.cloudEnabled {
      NSApplication.shared.registerForRemoteNotifications()
    }

    let minimumWidth = AppState.shared.preview.minimumContentWidth
    if Defaults[.windowSize].width < minimumWidth { Defaults[.windowSize].width = minimumWidth }
    panel = FloatingPanel(
      contentRect: NSRect(origin: .zero, size: Defaults[.windowSize]),
      identifier: Bundle.main.bundleIdentifier ?? "io.github.skysliences.maccopy",
      statusBarButton: statusItem.button,
      onClose: { AppState.shared.popup.reset() }
    ) {
      ContentView()
    }
  }

  func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
    if let welcomeWindow {
      welcomeWindow.makeKeyAndOrderFront(nil)
    } else if let panel {
      panel.toggle(height: AppState.shared.popup.height)
    }
    return true
  }

  #if !MACCOPY_LOCAL
  func applySyncChange(enabled: Bool) {
    Clipboard.shared.stop()
    Defaults[.cloudSyncConsent] = enabled
    quittingForSyncChange = true
    NSApp.terminate(nil)
  }
  #endif

  func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
    guard panel != nil, !quittingForSyncChange, Defaults[.clearOnQuit] else { return .terminateNow }
    let history = AppState.shared.history
    history.clear()
    // A queued index deletion must finish before the process exits.
    Task {
      await history.finishIndexWrites()
      sender.reply(toApplicationShouldTerminate: true)
    }
    return .terminateLater
  }

  private func ensureMigration(key: String, _ action: () -> Void) {
    if Defaults[.migrations][key] != true {
      action()
      Defaults[.migrations][key] = true
    }
  }

  @MainActor
  private func migrateUserDefaults() {
    ensureMigration(key: "2024-07-01-version-2") {
      // Start 2.x from scratch.
      Defaults.reset(.migrations)

      // Inverse hide* configuration keys.
      Defaults[.showFooter] = !UserDefaults.standard.bool(forKey: "hideFooter")
      Defaults[.showSearch] = !UserDefaults.standard.bool(forKey: "hideSearch")
      Defaults[.showTitle] = !UserDefaults.standard.bool(forKey: "hideTitle")
      UserDefaults.standard.removeObject(forKey: "hideFooter")
      UserDefaults.standard.removeObject(forKey: "hideSearch")
      UserDefaults.standard.removeObject(forKey: "hideTitle")
    }

    ensureMigration(key: "2025-07-04-add-jpeg-heic") {
      var types = Defaults[.enabledPasteboardTypes]
      if !types.isDisjoint(with: StorageType.images.types) {
        types.formUnion(StorageType.images.types)
      }
      Defaults[.enabledPasteboardTypes] = types
    }

    ensureMigration(key: "2026-08-12-cleanup-orphaned-history-item-contents") {
      _ = try? Storage.shared.cleanupOrphanedContents()
    }

    ensureMigration(key: "2026-08-31-sanitize-history-item-titles") {
      _ = try? Storage.shared.sanitizeTitles()
    }

    ensureMigration(key: "2026-09-15-remove-unpersistable-contents") {
      _ = try? Storage.shared.removeUnpersistableContents()
    }

    // The following defaults are not used in Maccy 2.x
    // and should be removed in 3.x.
    // - LaunchAtLogin__hasMigrated
    // - avoidTakingFocus
    // - saratovSeparator
    // - maxMenuItemLength
    // - maxMenuItems
  }

  @objc
  private func performStatusItemClick() {
    let modifierFlags = (NSApp.currentEvent?.modifierFlags ?? [])
      .union(NSEvent.modifierFlags)
      .intersection(.deviceIndependentFlagsMask)

    if modifierFlags.contains(.option) {
      guard Defaults[.captureConsent] else {
        AppState.shared.openPreferences(privacy: true)
        return
      }
      if modifierFlags.contains(.shift) {
        if !Defaults[.ignoreEvents] { Defaults[.ignoreOnlyNextEvent] = true }
      } else {
        Defaults[.ignoreOnlyNextEvent] = false
        Defaults[.ignoreEvents].toggle()
      }

      return
    }

    panel.toggle(height: AppState.shared.popup.height, at: .statusItem)
  }

  private func synchronizeMenuIconText() {
    _ = withObservationTracking {
      AppState.shared.menuIconText
    } onChange: {
      DispatchQueue.main.async {
        if Defaults[.showRecentCopyInMenuBar] {
          self.statusItem.button?.title = AppState.shared.menuIconText
        }
        self.synchronizeMenuIconText()
      }
    }
  }

  private func disableUnusedGlobalHotkeys() {
    let names: [KeyboardShortcuts.Name] = [.delete, .pin, .togglePreview]
    KeyboardShortcuts.disable(names)

    NotificationCenter.default.addObserver(
      forName: Notification.Name("KeyboardShortcuts_shortcutByNameDidChange"),
      object: nil,
      queue: nil
    ) { notification in
      guard let name = notification.userInfo?["name"] as? KeyboardShortcuts.Name,
            names.contains(name) else { return }
      MainActor.assumeIsolated {
        KeyboardShortcuts.disable(name)
      }
    }
  }
}
