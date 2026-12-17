import AppKit
import Defaults
import SwiftData
import Testing
@testable import Maccy

extension SharedStateTests {
  @MainActor
  final class HistorySearchTests {
    private let history = History.shared
    private let savedMode = Defaults[.searchMode]

    init() {
      history.clearAll()
      Defaults[.searchMode] = .exact
    }

    deinit {
      Defaults[.searchMode] = savedMode
    }

    private func insert(_ body: String, daysAgo: Int, in context: ModelContext) -> HistoryItem {
      let item = HistoryItem()
      context.insert(item)
      item.contents = [HistoryItemContent(type: NSPasteboard.PasteboardType.string.rawValue, value: Data(body.utf8))]
      item.lastCopiedAt = Calendar.current.date(byAdding: .day, value: -daysAgo, to: Date())!
      item.title = item.generateTitle()
      return item
    }

    private func query(_ string: String) async throws {
      history.searchQuery = string
      let deadline = ContinuousClock.now + .seconds(10)
      while history.isSearching && ContinuousClock.now < deadline {
        try await Task.sleep(for: .milliseconds(10))
      }
      try #require(!history.isSearching)
      try #require(history.historyError == nil)
    }

    @Test("Search returns a body excerpt from an unloaded week and leaves the browsing window intact")
    func fullHistory() async throws {
      let context = Storage.shared.context
      let old = insert(String(repeating: "a", count: 12_000) + "深海日记", daysAgo: 40, in: context)
      let recent = insert("recent", daysAgo: 0, in: context)
      let pin = insert("pinned", daysAgo: 60, in: context)
      pin.pin = "b"
      try context.save()
      try await history.load()
      #expect(history.pinnedItems.map(\.item) == [pin])
      #expect(history.unpinnedItems.map(\.item) == [recent])
      #expect(history.hasOlderItems)
      history.searchQuery = "recent"
      try await query("海")
      #expect(history.unpinnedItems.map(\.item) == [old])
      let snippet = try #require(history.firstUnpinnedItem?.attributedTitle)
      #expect(String(snippet.characters).contains("深海日记"))
      try await query("")
      #expect(history.unpinnedItems.map(\.item) == [recent])
      await history.loadOlder()
      #expect(history.unpinnedItems.map(\.item) == [recent, old])
      #expect(!history.hasOlderItems)
      try await query("深海")
      history.delete(history.firstUnpinnedItem)
      try await query("")
      #expect(history.unpinnedItems.map(\.item) == [recent])
      try await query("日记")
      #expect(history.items.isEmpty)
    }

    @Test("Search pages all matches, including old aliases, without duplicates")
    func paging() async throws {
      let context = Storage.shared.context
      for index in 0..<205 {
        let item = insert("record \(index)", daysAgo: index + 10, in: context)
        item.title = "Alias \(index)"
      }
      try context.save()
      try await history.load()
      #expect(history.unpinnedItems.isEmpty)
      try await query("RECORD")
      #expect(history.unpinnedItems.count == 200)
      #expect(history.hasMoreSearchResults)
      await history.loadMoreSearchResults()
      #expect(Set(history.unpinnedItems.map { $0.item.persistentModelID }).count == 205)
      #expect(!history.hasMoreSearchResults)
      try await query("alias 204")
      #expect(history.firstUnpinnedItem?.item.text == "record 204")
      history.togglePin(history.firstUnpinnedItem)
      #expect(history.pinnedItems.count == 1)
      history.clear()
      try await query("record")
      #expect(history.pinnedItems.count == 1)
      #expect(history.unpinnedItems.isEmpty)
    }

    @Test("Edit, literal special characters, regular expressions, mixed and fuzzy modes")
    func edits() async throws {
      let context = Storage.shared.context
      let item = history.add(insert("initial", daysAgo: 0, in: context))
      try await query("initial")
      #expect(history.unpinnedItems.count == 1)
      item.item.title = "alias"
      item.item.contents[0].value = Data("hello \"world\" + *".utf8)
      history.itemEdited(item.item)
      try await query("initial")
      #expect(history.items.isEmpty)
      try await query("\"world\" + *")
      #expect(history.unpinnedItems.count == 1)
      Defaults[.searchMode] = .regexp
      try await query("^hello.*world")
      #expect(history.unpinnedItems.count == 1)
      Defaults[.searchMode] = .mixed
      try await query("^hel+o")
      #expect(history.unpinnedItems.count == 1)
      Defaults[.searchMode] = .fuzzy
      try await query("hllo")
      #expect(history.unpinnedItems.count == 1)
    }

    @Test("Copying archived text merges the old row without loading that week")
    func copyArchived() async throws {
      let context = Storage.shared.context
      let old = insert("same text", daysAgo: 30, in: context)
      let firstDate = old.lastCopiedAt
      old.firstCopiedAt = firstDate
      try context.save()
      try await history.load()
      #expect(history.unpinnedItems.isEmpty)
      let recent = history.add(insert("same text", daysAgo: 0, in: context))
      #expect(recent.item.numberOfCopies == 2)
      #expect(recent.item.firstCopiedAt == firstDate)
      #expect(!history.hasOlderItems)
      try await query("same text")
      #expect(history.unpinnedItems.map(\.item) == [recent.item])
    }

    @Test("FTS restricts candidates for Chinese, punctuation and case-insensitive English")
    func indexedCandidates() throws {
      let db = try HistoryIndex(url: nil)
      let first = Data([1])
      let second = Data([2])
      try db.upsert(id: first, title: "Hello", body: "你好 \"测试\"", date: .now, pinned: false)
      try db.upsert(id: second, title: "unrelated", body: "其他内容", date: .now, pinned: true)

      // Check the raw SQLite candidates, before the Swift matcher runs.
      func candidates(_ query: String) throws -> [Data] {
        var ids: [Data] = []
        try db.scan(matching: query) { key, _, _, _, _ in
          ids.append(key)
          return true
        }
        return ids
      }

      for query in ["你", "你好", "\"测试\"", "ELLo"] {
        #expect(try candidates(query) == [first])
      }
      try db.upsert(id: first, title: "replacement", body: "", date: .now, pinned: false)
      #expect(try candidates("Hello").isEmpty)
      try db.removeAll(includePinned: false)
      #expect(try candidates("replacement").isEmpty)
      #expect(try candidates("内") == [second])
    }

    @Test("On-disk index catches edits and deletes from another context between launches")
    func durableIndex() async throws {
      let directory = URL.temporaryDirectory.appending(path: UUID().uuidString)
      try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
      defer { try? FileManager.default.removeItem(at: directory) }
      let config = ModelConfiguration(url: directory.appending(path: "store.sqlite"), cloudKitDatabase: .none)
      let container = try ModelContainer(for: HistoryItem.self, configurations: config)
      let context = container.mainContext
      let url = directory.appending(path: "index.sqlite")
      let item = insert("before", daysAgo: 100, in: context)
      item.title = "Alias"
      try context.save()
      let first = HistorySearch(context: context, url: url)
      first.synchronize()
      let hits = try await first.results("before", mode: .exact, offset: 0, limit: 10)
      #expect(hits.map(\.id) == [item.persistentModelID])
      item.contents[0].value = Data("after".utf8)
      try context.save()
      let second = HistorySearch(context: ModelContext(container), url: url)
      second.synchronize()
      let after = try await second.results("after", mode: .exact, offset: 0, limit: 10)
      #expect(after.map(\.id) == [item.persistentModelID])
      context.delete(item)
      try context.save()
      second.synchronize()
      let removed = try await second.results("after", mode: .exact, offset: 0, limit: 10)
      #expect(removed.isEmpty)
    }
  }
}
