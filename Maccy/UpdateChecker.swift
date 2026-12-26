#if MACCOPY_LOCAL
import AppKit
import Defaults
import Observation

nonisolated struct GitHubUpdate: Equatable, Sendable {
  let version: String
  let url: URL

  private struct Release: Decodable {
    let tag_name: String
    let draft: Bool
    let prerelease: Bool
  }

  private static func components(_ version: String) throws -> [UInt16] {
    let parts = version.split(separator: ".", omittingEmptySubsequences: false)
    guard parts.count == 3 else { throw URLError(.cannotParseResponse) }
    return try parts.map { part in
      guard let number = UInt16(part), String(number) == part else { throw URLError(.cannotParseResponse) }
      return number
    }
  }

  static func available(in data: Data, current: String) throws -> Self? {
    let release = try JSONDecoder().decode(Release.self, from: data)
    guard !release.draft, !release.prerelease, release.tag_name.hasPrefix("v") else {
      throw URLError(.cannotParseResponse)
    }
    let version = String(release.tag_name.dropFirst())
    guard try components(current).lexicographicallyPrecedes(components(version)) else { return nil }

    // Use only the validated version, never a URL supplied by the release.
    guard let url = URL(string: "https://github.com/skysliences/MacCopy/releases/tag/v\(version)") else {
      throw URLError(.badURL)
    }
    return Self(version: version, url: url)
  }
}

private actor ReleaseFeed {
  private final class NoRedirects: NSObject, URLSessionTaskDelegate {
    func urlSession(
      _ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
      newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void
    ) {
      completionHandler(nil)
    }
  }

  func fetch() async throws -> Data {
    let config = URLSessionConfiguration.ephemeral
    config.urlCredentialStorage = nil
    config.httpCookieStorage = nil
    config.urlCache = nil
    config.timeoutIntervalForResource = 15
    let session = URLSession(configuration: config)
    defer { session.invalidateAndCancel() }

    let endpoint = "https://api.github.com/repos/skysliences/MacCopy/releases/latest"
    guard let url = URL(string: endpoint) else { throw URLError(.badURL) }
    var request = URLRequest(url: url)
    request.setValue("MochiClip", forHTTPHeaderField: "User-Agent")
    request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
    let (bytes, response) = try await session.bytes(for: request, delegate: NoRedirects())
    let limit = 1_048_576
    guard (response as? HTTPURLResponse)?.statusCode == 200, response.expectedContentLength <= limit else {
      throw URLError(.badServerResponse)
    }
    var data = Data()
    for try await byte in bytes {
      guard data.count < limit else { throw URLError(.dataLengthExceedsMaximum) }
      data.append(byte)
    }
    return data
  }
}

@MainActor
@Observable
final class UpdateChecker {
  enum Notice: Equatable {
    case available(GitHubUpdate, current: String)
    case upToDate(String)
    case failed
  }

  static let shared = UpdateChecker()

  private convenience init() {
    let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
    self.init(current: version, fetch: { try await ReleaseFeed().fetch() }, notify: Self.present)
  }

  private let current: String
  private let fetch: @MainActor () async throws -> Data
  private let notify: @MainActor (Notice) -> Void
  private(set) var isChecking = false
  @ObservationIgnored private var timer: Task<Void, Never>?

  init(
    current: String, fetch: @escaping @MainActor () async throws -> Data,
    notify: @escaping @MainActor (Notice) -> Void
  ) {
    self.current = current
    self.fetch = fetch
    self.notify = notify
  }

  func start() {
    #if DEBUG
    guard !AppDelegate.isTesting, !History.isRunningUnitTests else { return }
    #endif
    Task {
      for await _ in Defaults.updates(.automaticUpdateChecks) {
        schedule()
      }
    }
  }

  static func delay(since last: Date, now: Date) -> TimeInterval {
    let elapsed = now.timeIntervalSince(last)
    return elapsed < 0 ? 0 : max(0, 86_400 - elapsed)
  }

  private func schedule() {
    timer?.cancel()
    guard Defaults[.automaticUpdateChecks] else { return }
    let delay = Self.delay(since: Defaults[.lastUpdateCheck], now: .now)
    timer = Task { [weak self] in
      do {
        try await Task.sleep(for: .seconds(delay))
        await self?.check(manual: false)
      } catch { /* The update preference or deadline changed. */ }
    }
  }

  func check(manual: Bool) async {
    guard !isChecking, manual || Defaults[.automaticUpdateChecks] else { return }
    isChecking = true
    Defaults[.lastUpdateCheck] = .now
    defer {
      isChecking = false
      schedule()
    }

    let notice: Notice
    do {
      let data = try await fetch()
      if let update = try GitHubUpdate.available(in: data, current: current) {
        notice = .available(update, current: current)
      } else {
        guard manual else { return }
        notice = .upToDate(current)
      }
    } catch {
      guard manual else { return }
      notice = .failed
    }
    guard !Task.isCancelled, manual || Defaults[.automaticUpdateChecks] else { return }
    notify(notice)
  }

  private static func present(_ notice: Notice) {
    func text(_ key: String) -> String { NSLocalizedString(key, tableName: "Privacy", comment: "") }
    let alert = NSAlert()
    alert.icon = MochiClipBrand.icon
    switch notice {
    case .available(let update, let current):
      alert.messageText = String(format: text("UpdateAvailable"), update.version)
      alert.informativeText = String(format: text("UpdateDownload"), current)
      alert.addButton(withTitle: text("ViewUpdate"))
      alert.addButton(withTitle: text("RemindLater")).keyEquivalent = "\u{1b}"
    case .upToDate(let version):
      alert.messageText = String(format: text("UpToDate"), version)
    case .failed:
      alert.messageText = text("UpdateFailed")
      alert.informativeText = text("UpdateRetry")
    }
    NSApp.activate()
    if alert.runModal() == .alertFirstButtonReturn, case .available(let update, _) = notice {
      NSWorkspace.shared.open(update.url)
    }
  }
}
#endif
