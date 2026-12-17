import AppKit
import Defaults
import SwiftUI
import Testing
@testable import Maccy

extension SharedStateTests {
  @MainActor
  struct InterfaceTests {
    @Test("Welcome and privacy panels fit a compact Mac display without any real clipboard access")
    func privacyScreens() throws {
      try capture(PrivacyWelcome { _, _ in }, name: "welcome", size: nil)
      try capture(PrivacySettingsPane(), name: "privacy", size: nil)
      #expect(PrivacyLinks.policyURL?.scheme == "https")
      for locale in ["en", "zh-Hans"] {
        let url = Bundle.main.url(forResource: "PrivacyPolicy", withExtension: "html",
                                  subdirectory: nil, localization: locale)
        #expect(url != nil)
      }
    }

    @Test("Timeline renders both recent and earlier records with sample data")
    func timeline() async throws {
      try #require(Storage.shared.container.configurations.first?.isStoredInMemoryOnly == true)
      let history = AppState.shared.history
      history.clearAll()
      let width = AppState.shared.preview.contentWidth
      let app = AppState.shared
      let previousPins = Defaults[.pinOrder]
      defer {
        history.clearAll()
        app.preview.contentWidth = width
        Defaults[.pinOrder] = previousPins
      }
      let start = Calendar.current.startOfDay(for: Date.now)
      let samples = [
        ("MacCopy · Design notes", 0, 605),
        ("周末旅行计划 · 订好周六的车票", 0, 595),
        ("https://developer.apple.com/swiftui/", 0, 574),
        ("#4254DE", 0, 527),
        ("核对新版图标的字体和配色", 0, 523),
        ("上午 10:30 在图书馆见", -1, 986),
        ("https://github.com/skysliences/MacCopy", -1, 931),
        ("A page from the archive", -12, 488)
      ]
      for (index, sample) in samples.enumerated() {
        let model = HistoryItem()
        Storage.shared.context.insert(model)
        model.contents = [HistoryItemContent(type: NSPasteboard.PasteboardType.string.rawValue,
                                            value: Data(sample.0.utf8))]
        model.title = sample.0
        let day = try #require(Calendar.current.date(byAdding: .day, value: sample.1, to: start))
        model.lastCopiedAt = day.addingTimeInterval(Double(sample.2) * 60)
        if index == 0 { model.pin = "d" }
      }
      try await history.load()
      #expect(history.items.count == samples.count - 1)
      #expect(history.hasOlderItems)
      app.navigator.select(item: history.firstUnpinnedItem)
      for (w, scheme) in [(450.0, ColorScheme.light), (318.0, .dark)] {
        app.preview.contentWidth = w
        let size = NSSize(width: w, height: 580)
        try capture(ContentView().environment(\.colorScheme, scheme),
                    name: scheme == .dark ? "compact" : "timeline", size: size)
      }
      await history.loadOlder()
      #expect(history.items.count == samples.count)
    }

    private func capture(_ content: some View, name: String, size: NSSize?) throws {
      let host = NSHostingView(rootView: content)
      let target = size ?? host.fittingSize
      #expect(target.width <= 520 && target.height < 720)
      #expect(target.width >= 300 && target.height > 200)
      host.frame = NSRect(origin: .zero, size: target)
      let window = NSWindow(contentRect: host.frame, styleMask: .borderless, backing: .buffered, defer: false)
      window.contentView = host
      host.layoutSubtreeIfNeeded()
      let image = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
      host.cacheDisplay(in: host.bounds, to: image)
      let data = try #require(image.representation(using: .png, properties: [:]))
      #expect(data.count > 2_000)
      Attachment.record(data, named: name + ".png")
    }
  }
}
