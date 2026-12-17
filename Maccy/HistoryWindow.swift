import Defaults
import Foundation
import SwiftData

@MainActor
struct HistoryWindow {
  var start: Date
  private let calendar: Calendar

  init(now: Date = .now, calendar: Calendar = .current) {
    self.calendar = calendar
    // Count local calendar days, including today, across daylight saving changes.
    let firstDay = calendar.date(byAdding: .day, value: -6, to: now) ?? now
    start = calendar.startOfDay(for: firstDay)
  }

  func page(in context: ModelContext, before: Date? = nil) throws -> [HistoryItem] {
    let lower = start
    let upper = before ?? Date.distantFuture
    let descriptor = FetchDescriptor<HistoryItem>(
      predicate: #Predicate { $0.pin == nil && $0.lastCopiedAt >= lower && $0.lastCopiedAt < upper },
      sortBy: [SortDescriptor(\.lastCopiedAt, order: .reverse)]
    )
    let items = try context.fetch(descriptor)
    let order = Defaults[.sortBy]
    guard order != .lastCopiedAt else { return items }

    // Preferences affect order within a date, never the order of the dates.
    let sorter = Sorter()
    let days = Dictionary(grouping: items) { calendar.startOfDay(for: $0.lastCopiedAt) }
    return days.keys.sorted(by: >).flatMap { sorter.sort(days[$0, default: []], by: order) }
  }

  func olderStart(in context: ModelContext) throws -> Date? {
    let lower = start
    var descriptor = FetchDescriptor<HistoryItem>(
      predicate: #Predicate { $0.pin == nil && $0.lastCopiedAt < lower },
      sortBy: [SortDescriptor(\.lastCopiedAt, order: .reverse)]
    )
    descriptor.propertiesToFetch = [\.lastCopiedAt]
    descriptor.fetchLimit = 1
    guard let latest = try context.fetch(descriptor).first else { return nil }
    return Self(now: latest.lastCopiedAt, calendar: calendar).start
  }

  func overflow(in context: ModelContext, day: Date? = nil) throws -> [HistoryItem] {
    let range = Defaults.Keys.dailyLimits
    let limit = min(range.upperBound, max(range.lowerBound, Defaults[.size]))
    if let day {
      guard let interval = calendar.dateInterval(of: .day, for: day) else { return [] }
      let lower = interval.start
      let upper = interval.end
      var descriptor = FetchDescriptor<HistoryItem>(
        predicate: #Predicate { $0.pin == nil && $0.lastCopiedAt >= lower && $0.lastCopiedAt < upper }
      )
      let excess = try context.fetchCount(descriptor) - limit
      guard excess > 0 else { return [] }
      descriptor.sortBy = [SortDescriptor(\.lastCopiedAt)]
      descriptor.fetchLimit = excess
      return try context.fetch(descriptor)
    }

    // Reconcile imported or previously stored dates in one pass without loading contents.
    var descriptor = FetchDescriptor<HistoryItem>(predicate: #Predicate { $0.pin == nil })
    guard try context.fetchCount(descriptor) > limit else { return [] }
    descriptor.sortBy = [SortDescriptor(\.lastCopiedAt, order: .reverse)]
    descriptor.propertiesToFetch = [\.lastCopiedAt]
    var excess: [HistoryItem] = []
    var dayStart = Date.distantFuture
    var count = 0
    try context.enumerate(descriptor, batchSize: 512) { item in
      if item.lastCopiedAt < dayStart {
        dayStart = calendar.startOfDay(for: item.lastCopiedAt)
        count = 0
      }
      count += 1
      if count > limit { excess.append(item) }
    }
    return excess
  }
}
