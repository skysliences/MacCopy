import Foundation
import SwiftData

/// SwiftData models stay on the main actor. Only immutable snapshots and IDs
/// cross to the serial SQLite worker.
private nonisolated struct SearchDocument: Sendable {
  let id: PersistentIdentifier
  let title: String
  let body: String
  let date: Date
  let pinned: Bool

  @MainActor
  init(_ item: HistoryItem) {
    id = item.persistentModelID
    title = item.title
    let text = item.previewableText
    body = text == title ? "" : text
    date = item.lastCopiedAt
    pinned = item.pin != nil
  }
}

nonisolated struct SearchHit: Sendable {
  let id: PersistentIdentifier
  let key: Data
  let snippet: String?
  let ranges: [Range<String.Index>]

  init(key: Data, id: PersistentIdentifier, text: String, match: Search.Matcher.Match, isTitle: Bool) {
    self.key = key
    self.id = id
    guard let first = match.ranges.first,
          !isTitle || first.lowerBound >= text.prefix(500).endIndex else {
      snippet = nil
      ranges = match.ranges
      return
    }
    // Never apply offsets from a long body to the much shorter display title.
    let start = text.index(first.lowerBound, offsetBy: -60, limitedBy: text.startIndex) ?? text.startIndex
    let end = text.index(first.lowerBound, offsetBy: 180, limitedBy: text.endIndex) ?? text.endIndex
    let excerpt = (start == text.startIndex ? "" : "…") + text[start..<end] + (end == text.endIndex ? "" : "…")
    let safe = String(excerpt).replacingOccurrences(of: "\u{FFFC}", with: " ")
    snippet = safe
    let offset = text.distance(from: start, to: first.lowerBound) + (start == text.startIndex ? 0 : 1)
    let length = text.distance(from: first.lowerBound, to: min(first.upperBound, end))
    if let lower = safe.index(safe.startIndex, offsetBy: offset, limitedBy: safe.endIndex),
       let upper = safe.index(lower, offsetBy: length, limitedBy: safe.endIndex) {
      ranges = [lower..<upper]
    } else {
      ranges = []
    }
  }
}

private actor SearchWorker {
  private let url: URL?
  private var connection: HistoryIndex?
  private let encoder = JSONEncoder()
  private let decoder = JSONDecoder()

  init(url: URL?) {
    self.url = url
    encoder.outputFormatting = .sortedKeys
  }

  private func database() throws -> HistoryIndex {
    if let connection { return connection }
    let index = try HistoryIndex(url: url)
    connection = index
    return index
  }

  func checkpoint() throws -> Date? { try database().checkpoint() }
  func mark(_ date: Date) throws { try database().setCheckpoint(date) }
  func clear(includePinned: Bool) throws { try database().removeAll(includePinned: includePinned) }

  func apply(_ records: [SearchDocument], removing ids: [PersistentIdentifier]) throws {
    let index = try database()
    try index.transaction {
      for id in ids { try index.remove(id: encoder.encode(id)) }
      for record in records {
        try index.upsert(id: encoder.encode(record.id), title: record.title, body: record.body,
                         date: record.date, pinned: record.pinned)
      }
    }
  }

  func search(_ query: String, mode: Search.Mode, offset: Int, limit: Int) throws -> [SearchHit] {
    let index = try database()
    for pass in mode.passes {
      let matcher = Search.Matcher(query: query, mode: pass)
      var hits = [SearchHit]()
      var count = 0
      try index.scan(matching: pass == .exact ? query : nil) { key, title, body, _, pinned in
        let titleMatch = matcher.match(title)
        guard let match = titleMatch ?? (body.isEmpty ? nil : matcher.match(body)) else { return true }
        if pinned && offset > 0 { return true }
        if !pinned {
          count += 1
          if count <= offset { return true }
        }
        let id = try decoder.decode(PersistentIdentifier.self, from: key)
        hits.append(SearchHit(key: key, id: id, text: titleMatch == nil ? body : title,
                              match: match, isTitle: titleMatch != nil))
        return count < offset + limit
      }
      if !hits.isEmpty || count > 0 { return hits }
    }
    return []
  }
}

@MainActor
final class HistorySearch {
  private let worker: SearchWorker
  private var writer: Task<Void, Error>?
  private let context: ModelContext
  private let inMemory: Bool

  init(context: ModelContext, url: URL?) {
    self.context = context
    worker = SearchWorker(url: url)
    inMemory = url == nil
  }

  // Keep backfills, edits and deletes in commit order, even if a new copy
  // arrives while the first index is being built. A failed write invalidates
  // the cache and the next search repairs it from the authoritative store.
  private func enqueue(_ action: @escaping @MainActor () async throws -> Void) {
    let previous = writer
    writer = Task {
      _ = await previous?.result
      do {
        try await action()
      } catch {
        try? await worker.clear(includePinned: true)
        throw error
      }
    }
  }

  func finishWrites() async {
    _ = await writer?.result
  }

  func update(_ items: [HistoryItem] = [], removing ids: [PersistentIdentifier] = []) {
    let documents = items.map(SearchDocument.init)
    enqueue { [worker] in try await worker.apply(documents, removing: ids) }
  }

  func clear(includePinned: Bool) {
    enqueue { [worker] in try await worker.clear(includePinned: includePinned) }
  }

  func synchronize() {
    enqueue { [self] in
      let now = Date.now
      if #available(macOS 15, *), !inMemory,
         let date = try await worker.checkpoint(), date <= now,
         let changes = try? changes(since: date) {
        try await refresh(Array(changes))
      } else {
        // A new or discarded index, or a system without persistent history.
        try await worker.clear(includePinned: true)
        try await refresh(context.fetchIdentifiers(FetchDescriptor<HistoryItem>()))
      }
      try await worker.mark(now)
    }
  }

  @available(macOS 15, *)
  private func changes(since date: Date) throws -> Set<PersistentIdentifier> {
    let since = date.addingTimeInterval(-1)
    let descriptor = HistoryDescriptor<DefaultHistoryTransaction>(predicate: #Predicate { $0.timestamp >= since })
    var items = Set<PersistentIdentifier>()
    var contents = Set<PersistentIdentifier>()
    for transaction in try context.fetchHistory(descriptor) {
      for change in transaction.changes {
        let id = change.changedPersistentIdentifier
        if id.entityName == "HistoryItem" { items.insert(id) }
        if id.entityName == "HistoryItemContent" { contents.insert(id) }
      }
    }
    // An edit or a later CloudKit import may update only the child records.
    for batch in Array(contents).batches {
      let request = FetchDescriptor<HistoryItemContent>(predicate: #Predicate { batch.contains($0.persistentModelID) })
      for content in try context.fetch(request) {
        if let parent = content.item { items.insert(parent.persistentModelID) }
      }
    }
    return items
  }

  private func refresh(_ ids: [PersistentIdentifier]) async throws {
    for batch in ids.batches {
      let records = try Self.fetch(batch, in: context).map(SearchDocument.init)
      let removed = Set(batch).subtracting(records.map(\.id))
      try await worker.apply(records, removing: Array(removed))
      await Task.yield()
    }
  }

  static func fetch(_ ids: [PersistentIdentifier], in context: ModelContext) throws -> [HistoryItem] {
    try context.fetch(FetchDescriptor<HistoryItem>(predicate: #Predicate { ids.contains($0.persistentModelID) }))
  }

  func results(_ query: String, mode: Search.Mode, offset: Int, limit: Int) async throws -> [SearchHit] {
    try? await writer?.value
    try Task.checkCancellation()
    if try await worker.checkpoint() == nil {
      synchronize()
      try await writer?.value
    }
    try Task.checkCancellation()
    return try await worker.search(query, mode: mode, offset: offset, limit: limit)
  }
}

private extension Array where Element == PersistentIdentifier {
  var batches: some Sequence<[PersistentIdentifier]> {
    stride(from: 0, to: count, by: 100).lazy.map { Array(self[$0..<Swift.min($0 + 100, count)]) }
  }
}
