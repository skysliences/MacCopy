import Defaults
import Foundation
import SwiftData
import Testing
@testable import Maccy

extension SharedStateTests {
  @MainActor
  final class HistoryWindowTests {
    private let savedSize = Defaults[.size]
    private let savedSort = Defaults[.sortBy]
    private let container: ModelContainer
    private var context: ModelContext { container.mainContext }
    private var calendar = Calendar(identifier: .gregorian)

    init() throws {
      let config = ModelConfiguration(isStoredInMemoryOnly: true, cloudKitDatabase: .none)
      container = try ModelContainer(for: HistoryItem.self, configurations: config)
      calendar.timeZone = try #require(TimeZone(identifier: "America/Los_Angeles"))
      Defaults[.sortBy] = .lastCopiedAt
    }

    deinit {
      Defaults[.size] = savedSize
      Defaults[.sortBy] = savedSort
    }

    private func march(_ day: Int) -> Date {
      calendar.date(from: DateComponents(year: 2025, month: 3, day: day))!
    }

    @discardableResult
    private func insert(_ date: Date, copies: Int = 1, pin: String? = nil) -> HistoryItem {
      let item = HistoryItem()
      context.insert(item)
      item.lastCopiedAt = date
      item.numberOfCopies = copies
      item.pin = pin
      return item
    }

    @Test("Seven local days include midnight across DST and exclude the preceding second")
    func daylightSaving() throws {
      let window = HistoryWindow(now: march(14), calendar: calendar)
      let boundary = insert(march(8))
      let today = insert(march(14))
      insert(march(8).addingTimeInterval(-1))
      try context.save()

      #expect(window.start == march(8))
      #expect(try window.page(in: context) == [today, boundary])
    }

    @Test("Older pages skip gaps and pins without duplicating the prior boundary")
    func olderPage() throws {
      var window = HistoryWindow(now: march(30), calendar: calendar)
      let previousStart = window.start
      insert(previousStart)
      insert(march(22), pin: "b")
      let last = insert(march(11))
      let first = insert(march(5))
      try context.save()

      window.start = try #require(try window.olderStart(in: context))
      #expect(window.start == march(5))
      #expect(try window.page(in: context, before: previousStart) == [last, first])
      #expect(try window.olderStart(in: context) == nil)
    }

    @Test("Sort within days, retain newest per day and exempt pins on a 23-hour day")
    func dailyRetention() throws {
      Defaults[.sortBy] = .numberOfCopies
      Defaults[.size] = 1
      let window = HistoryWindow(now: march(10), calendar: calendar)
      let popular = insert(march(9), copies: 99)
      let late = insert(march(10).addingTimeInterval(-1))
      let midnight = insert(march(10))
      let latest = insert(march(10).addingTimeInterval(1), copies: 2)
      insert(march(9).addingTimeInterval(600), pin: "b")
      try context.save()

      #expect(try window.page(in: context) == [latest, midnight, popular, late])
      #expect(try window.overflow(in: context, day: march(9)) == [popular])
      #expect(try window.overflow(in: context) == [midnight, popular])
    }

    @Test("The hard daily limit applies across metadata batches even with an oversized preference")
    func maximumDailyLimit() throws {
      Defaults[.size] = 5_001
      let start = march(10)
      let window = HistoryWindow(now: start, calendar: calendar)
      let oldest = insert(start)
      for second in 1...5_000 {
        insert(start.addingTimeInterval(TimeInterval(second)))
      }
      try context.save()
      #expect(try window.overflow(in: context, day: start) == [oldest])
      #expect(try window.overflow(in: context) == [oldest])
    }
  }
}
