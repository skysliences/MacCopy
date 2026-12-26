#if MACCOPY_LOCAL
import Defaults
import Foundation
import Testing
@testable import Maccy

private func metadata(_ tag: String, draft: Bool = false, prerelease: Bool = false) -> Data {
  Data("""
  {"tag_name":"\(tag)","draft":\(draft),"prerelease":\(prerelease),"html_url":"https://other.invalid/"}
  """.utf8)
}

struct GitHubUpdateTests {
  @Test("Compare numeric components and link only to the MochiClip release")
  func versions() throws {
    for (installed, latest) in [("1.0.9", "1.0.10"), ("1.9.9", "1.10.0"), ("2.10.3", "10.0.0")] {
      let update = try #require(try GitHubUpdate.available(in: metadata("v" + latest), current: installed))
      #expect(update.version == latest)
      #expect(update.url.absoluteString == "https://github.com/skysliences/MacCopy/releases/tag/v" + latest)
      #expect(try GitHubUpdate.available(in: metadata("v" + latest), current: latest) == nil)
      #expect(try GitHubUpdate.available(in: metadata("v" + installed), current: latest) == nil)
    }
  }

  @Test("Reject untrusted and incomplete release data")
  func invalid() {
    for tag in ["2.0.0", "v2.1", "v2.0.0-beta", "v2.-1.0", "v2.01.2", "v2..0", "v2.65536.1",
                "v2.0.0/other", "v3.1.2?x", "v1.2.3.4", "v+2.1.0"] {
      #expect(throws: (any Error).self) { try GitHubUpdate.available(in: metadata(tag), current: "1.0.1") }
    }
    for data in [metadata("v2.0.0", draft: true), metadata("v2.0.0", prerelease: true), Data("{}".utf8)] {
      #expect(throws: (any Error).self) { try GitHubUpdate.available(in: data, current: "1.0.1") }
    }
  }

  @MainActor
  @Test("Use a persisted 24 hour interval and recover from clock rollback")
  func schedule() {
    let now = Date()
    #expect(UpdateChecker.delay(since: .distantPast, now: now) == 0)
    #expect(UpdateChecker.delay(since: now, now: now) == 86_400)
    #expect(UpdateChecker.delay(since: now.addingTimeInterval(-86_390), now: now) == 10)
    #expect(UpdateChecker.delay(since: now.addingTimeInterval(-86_400), now: now) == 0)
    #expect(UpdateChecker.delay(since: now.addingTimeInterval(3600), now: now) == 0)
  }
}

extension SharedStateTests {
  @MainActor
  @Test("Only new releases prompt automatically, with manual feedback even when disabled")
  static func updateNotices() async throws {
    let previous = Defaults[.automaticUpdateChecks]
    let last = Defaults[.lastUpdateCheck]
    defer {
      Defaults[.automaticUpdateChecks] = previous
      Defaults[.lastUpdateCheck] = last
    }
    var notices = [UpdateChecker.Notice]()
    var requests = 0
    let current = metadata("v1.0.1")
    let invalid = Data("invalid".utf8)
    let newer = metadata("v1.0.2")
    let responses = [current, current, invalid, invalid, newer]
    let checker = UpdateChecker(current: "1.0.1", fetch: {
      defer { requests += 1 }
      return responses[requests]
    }, notify: { notices.append($0) })
    Defaults[.automaticUpdateChecks] = false
    await checker.check(manual: false)
    #expect(requests == 0)
    await checker.check(manual: true)
    #expect(notices == [.upToDate("1.0.1")])
    notices.removeAll()
    Defaults[.automaticUpdateChecks] = true
    await checker.check(manual: false)
    await checker.check(manual: false)
    #expect(notices.isEmpty)
    await checker.check(manual: true)
    #expect(notices == [.failed])
    let expected = try #require(try GitHubUpdate.available(in: newer, current: "1.0.1"))
    await checker.check(manual: false)
    #expect(notices == [.failed, .available(expected, current: "1.0.1")])
    #expect(requests == responses.count)
    #expect(Defaults[.lastUpdateCheck].timeIntervalSinceNow > -10)
    #expect(!checker.isChecking)
  }

  @MainActor
  @Test("Disabling automatic checks dismisses a pending background result")
  static func disableDuringCheck() async {
    let previous = Defaults[.automaticUpdateChecks]
    let last = Defaults[.lastUpdateCheck]
    defer {
      Defaults[.automaticUpdateChecks] = previous
      Defaults[.lastUpdateCheck] = last
    }
    Defaults[.automaticUpdateChecks] = true
    let checker = UpdateChecker(current: "1.0.1", fetch: {
      Defaults[.automaticUpdateChecks] = false
      return metadata("v1.0.2")
    }, notify: { _ in Issue.record("Should suppress the automatic prompt") })
    await checker.check(manual: false)
    #expect(!checker.isChecking)
  }
}
#endif
