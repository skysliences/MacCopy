// swiftlint:disable file_length
import AppKit.NSRunningApplication
import Combine
import Defaults
import Foundation
import Logging
import Observation
import Sauce
import Settings
import SwiftData

@Observable
class History: ItemsContainer { // swiftlint:disable:this type_body_length
  static let shared = History()
  let logger = Logger(label: "MochiClip")

  var pasteStack: PasteStack?

  var items: ConcatenatedCollection<HistoryItemDecorator> {
    switch Defaults[.pinTo] {
    case .top:
      ConcatenatedCollection(pinnedItems, unpinnedItems)
    case .bottom:
      ConcatenatedCollection(unpinnedItems, pinnedItems)
    }
  }
  var pinnedItems: [HistoryItemDecorator] {
    searchQuery.isEmpty ? allPinnedItems : filteredPinnedItems
  }
  var unpinnedItems: [HistoryItemDecorator] {
    searchQuery.isEmpty ? allUnpinnedItems : filteredUnpinnedItems
  }
  var availablePins: [String] { pinManager.availablePins }

  var firstPinnedItem: HistoryItemDecorator? { pinnedItems.first }
  var firstUnpinnedItem: HistoryItemDecorator? { unpinnedItems.first }

  var searchQuery: String = "" {
    didSet {
      guard oldValue != searchQuery else { return }
      updateSearchResults(debounce: true)
    }
  }

  private(set) var hasOlderItems = false
  private(set) var hasMoreSearchResults = false
  private(set) var isSearching = false
  private(set) var historyError: String?
  @ObservationIgnored private var window = HistoryWindow()
  @ObservationIgnored private var searchTask: Task<Void, Never>?
  @ObservationIgnored private var subscriptions = Set<AnyCancellable>()
  @ObservationIgnored private lazy var search: HistorySearch = {
    let url = URL.cachesDirectory.appending(path: "Maccy/HistorySearch.sqlite")
    let memory = Storage.shared.container.configurations.first?.isStoredInMemoryOnly == true
    return HistorySearch(context: Storage.shared.context, url: memory ? nil : url)
  }()

  var pressedShortcutItem: HistoryItemDecorator? {
    guard let event = NSApp.currentEvent else {
      return nil
    }

    let modifierFlags = event.modifierFlags
      .intersection(.deviceIndependentFlagsMask)
      .subtracting(.capsLock)

    guard HistoryItemAction(modifierFlags) != .unknown else {
      return nil
    }

    let key = Sauce.shared.key(for: Int(event.keyCode))
    return items.first { $0.shortcuts.contains(where: { $0.key == key }) }
  }

  private let pinManager = PinManager()
  private var allPinnedItems: [HistoryItemDecorator] { pinManager.pinnedItems }
  private var allUnpinnedItems: [HistoryItemDecorator] = []
  private var filteredPinnedItems: [HistoryItemDecorator] = []
  private var filteredUnpinnedItems: [HistoryItemDecorator] = []

  @ObservationIgnored
  private var sessionLog: [Int: HistoryItem] = [:]

#if DEBUG
  nonisolated static let isRunningUnitTests = ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil
#endif

  init() {
    #if DEBUG
    guard !Self.isRunningUnitTests else { return }
    #endif

    let center = NotificationCenter.default
    center.publisher(for: .historyItemEdited).sink { [weak self] note in
      if let item = note.object as? HistoryItem { self?.itemEdited(item) }
    }.store(in: &subscriptions)
    center.publisher(for: .historyCloudChanged)
      .debounce(for: .milliseconds(250), scheduler: DispatchQueue.main)
      .sink { [weak self] _ in
        Task { try? await self?.reload(synchronize: true) }
      }.store(in: &subscriptions)
    center.publisher(for: .historyAccountChanged).sink { [weak self] _ in
      self?.search.clear(includePinned: true)
      Task { try? await self?.load() }
    }.store(in: &subscriptions)
    center.publisher(for: .NSCalendarDayChanged)
      .merge(with: center.publisher(for: .NSSystemTimeZoneDidChange))
      .receive(on: DispatchQueue.main)
      .sink { [weak self] _ in Task { try? await self?.load() } }
      .store(in: &subscriptions)

    Task {
      for await _ in Defaults.updates(.size, initial: false) {
        try? await reload(synchronize: true)
      }
    }

    Task {
      for await _ in Defaults.updates(.searchMode, initial: false) where !searchQuery.isEmpty {
        updateSearchResults()
      }
    }

    Task {
      for await _ in Defaults.updates(.pasteByDefault, initial: false) {
        updateShortcuts()
      }
    }

    Task {
      for await _ in Defaults.updates(.sortBy, initial: false) {
        try? await reload(synchronize: false)
      }
    }

    Task {
      for await _ in Defaults.updates(.pinTo, initial: false) {
        try? await reload(synchronize: false)
      }
    }

    Task {
      for await _ in Defaults.updates(.showSpecialSymbols, initial: false) {
        updateTitlesForSpecialSymbols()
      }
    }

    Task {
      for await _ in Defaults.updates(.imageMaxHeight, initial: false) {
        for item in items {
          item.cleanupImages()
        }
      }
    }
  }

  func load() async throws {
    window = HistoryWindow()
    try await reload(synchronize: true)
  }

  private func reload(synchronize: Bool) async throws {
    let context = Storage.shared.context
    do {
      try context.save()
      if synchronize {
        try trimOverflow()
        search.synchronize()
      }
      let navigator = AppState.shared.navigator
      let selected = navigator.leadHistoryItem?.item.persistentModelID
      let pins = try context.fetch(FetchDescriptor<HistoryItem>(predicate: #Predicate { $0.pin != nil }))
      pinManager.load(from: pins.map { HistoryItemDecorator($0) })
      sessionLog.removeValues { $0.modelContext == nil || $0.lastCopiedAt < window.start }
      allUnpinnedItems = try window.page(in: context).map { HistoryItemDecorator($0) }
      hasOlderItems = try window.olderStart(in: context) != nil
      historyError = nil
      updateShortcuts()
      if !searchQuery.isEmpty {
        updateSearchResults()
      } else if let selected {
        let restored = items.first { $0.item.persistentModelID == selected }
        navigator.select(item: restored ?? firstUnpinnedItem ?? firstPinnedItem)
      }
      AppState.shared.popup.needsResize = true
    } catch {
      report(error)
      throw error
    }
  }

  func loadOlder() async {
    guard searchQuery.isEmpty else { return }
    let context = Storage.shared.context
    do {
      guard let start = try window.olderStart(in: context) else {
        hasOlderItems = false
        return
      }
      var page = window
      page.start = start
      let items = try page.page(in: context, before: window.start)
      hasOlderItems = try page.olderStart(in: context) != nil
      allUnpinnedItems.append(contentsOf: items.map { HistoryItemDecorator($0) })
      window = page
      historyError = nil
      updateUnpinnedShortcuts()
      AppState.shared.popup.needsResize = true
    } catch {
      report(error)
    }
  }

  private func report(_ error: Error, searching: Bool = false) {
    logger.error("History operation failed with code \((error as NSError).code)")
    historyError = NSLocalizedString(
      searching ? "SearchError" : "HistoryError", tableName: "StorageSettings",
      value: searching ? "Couldn’t search clipboard history." : "Couldn’t load clipboard history.", comment: ""
    )
  }

  private func trimOverflow(day: Date? = nil) throws {
    let context = Storage.shared.context
    let expired = try window.overflow(in: context, day: day)
    guard !expired.isEmpty else { return }
    let ids = Set(expired.map(\.persistentModelID))
    let discard: (HistoryItemDecorator) -> Bool = { ids.contains($0.item.persistentModelID) }
    allUnpinnedItems.removeAll(where: discard)
    filteredUnpinnedItems.removeAll(where: discard)
    sessionLog.removeValues { ids.contains($0.persistentModelID) }
    expired.forEach(context.delete)
    try context.save()
    search.update(removing: Array(ids))
  }

  @MainActor
  func insertIntoStorage(_ item: HistoryItem) throws {
    Storage.shared.context.insert(item)
    Storage.shared.context.processPendingChanges()
    try Storage.shared.context.save()
  }

  @discardableResult
  @MainActor
  func add(_ item: HistoryItem) -> HistoryItemDecorator {
    // On macOS 14 the clipboard already inserted this model. Save once
    // after duplicate merging so CloudKit never sees a partial copy.
    if item.modelContext == nil { Storage.shared.context.insert(item) }
    var replacedIDs: [PersistentIdentifier] = []
    var replacedPinnedItem: HistoryItemDecorator?
    if let existingHistoryItem = findSimilarItem(item) {
      if isModified(item) == nil {
        transferContents(from: existingHistoryItem, to: item)
      }
      item.firstCopiedAt = existingHistoryItem.firstCopiedAt
      item.numberOfCopies += existingHistoryItem.numberOfCopies
      item.pin = existingHistoryItem.pin
      item.title = existingHistoryItem.title
      if !item.fromMaccy {
        item.application = existingHistoryItem.application
      }
      replacedIDs.append(existingHistoryItem.persistentModelID)
      sessionLog.removeValues { $0 == existingHistoryItem }
      if let existingDecorator = firstStoredItem(where: { $0.item == existingHistoryItem }) {
        cleanup(existingDecorator)
        allUnpinnedItems.removeAll { $0 == existingDecorator }
        if existingDecorator.isPinned {
          replacedPinnedItem = existingDecorator
        }
      }
      deleteFromStorage(existingHistoryItem)
    } else {
      Task {
        Notifier.notify(sound: .write)
      }
    }

    do {
      try Storage.shared.context.save()
      if hasOlderItems && !replacedIDs.isEmpty {
        hasOlderItems = try window.olderStart(in: Storage.shared.context) != nil
      }
      search.update([item], removing: replacedIDs)
    } catch {
      report(error)
    }

    sessionLog[Clipboard.shared.changeCount] = item

    let itemDecorator: HistoryItemDecorator
    if let pin = item.pin {
      itemDecorator = HistoryItemDecorator(item, shortcuts: KeyShortcut.create(character: pin))
      if let replacedPinnedItem {
        pinManager.replace(replacedPinnedItem, with: itemDecorator)
      } else {
        pinManager.add(itemDecorator)
      }
    } else {
      itemDecorator = HistoryItemDecorator(item)
      if item.lastCopiedAt >= window.start {
        insertUnpinned(itemDecorator)
      } else {
        hasOlderItems = true
      }
      do { try trimOverflow(day: item.lastCopiedAt) } catch { report(error) }
    }

    if searchQuery.isEmpty {
      updateUnpinnedShortcuts()
    } else {
      updateSearchResults()
    }
    AppState.shared.popup.needsResize = true
    return itemDecorator
  }

  @MainActor
  private func withLogging(_ msg: String, _ block: () throws -> Void) rethrows {
    func dataCounts() -> String {
      let historyItemCount = try? Storage.shared.context.fetchCount(FetchDescriptor<HistoryItem>())
      let historyContentCount = try? Storage.shared.context.fetchCount(FetchDescriptor<HistoryItemContent>())
      return "HistoryItem=\(historyItemCount ?? 0) HistoryItemContent=\(historyContentCount ?? 0)"
    }

    logger.info("\(msg) Before: \(dataCounts())")
    try? block()
    logger.info("\(msg) After: \(dataCounts())")
  }

  func finishIndexWrites() async {
    await search.finishWrites()
  }

  @MainActor
  func clear() {
    withLogging("Clearing history") {
      allUnpinnedItems.forEach(cleanup)
      allUnpinnedItems.removeAll()
      filteredUnpinnedItems.removeAll()
      sessionLog.removeValues { $0.pin == nil }

      do {
        let context = Storage.shared.context
        try context.delete(model: HistoryItem.self, where: #Predicate { $0.pin == nil })
        try context.save()
        _ = try Storage.shared.cleanupOrphanedContents()
        resetAfterClear(includePinned: false)
      } catch {
        report(error)
      }
    }

    Clipboard.shared.clear()
    AppState.shared.popup.close()
    Task {
      AppState.shared.popup.needsResize = true
    }
  }

  @MainActor
  func clearAll() {
    withLogging("Clearing all history") {
      allPinnedItems.forEach(cleanup)
      allUnpinnedItems.forEach(cleanup)
      allUnpinnedItems.removeAll()
      filteredPinnedItems.removeAll()
      filteredUnpinnedItems.removeAll()
      pinManager.removeAll()
      sessionLog.removeAll()

      do {
        let context = Storage.shared.context
        try context.transaction {
          // Bulk deletion cannot remove children with live inverse relationships.
          try context.delete(
            model: HistoryItemContent.self,
            where: #Predicate { $0.item == nil }
          )
          try context.delete(model: HistoryItem.self)
          try context.delete(model: HistoryItemContent.self)
        }
        try context.save()
        resetAfterClear(includePinned: true)
      } catch {
        report(error)
      }
    }

    Clipboard.shared.clear()
    AppState.shared.popup.close()
    Task {
      AppState.shared.popup.needsResize = true
    }
  }

  private func resetAfterClear(includePinned: Bool) {
    searchTask?.cancel()
    searchQuery = ""
    AppState.shared.navigator.select(item: nil)
    isSearching = false
    hasMoreSearchResults = false
    hasOlderItems = false
    window = HistoryWindow()
    search.clear(includePinned: includePinned)
  }

  @MainActor
  func delete(_ item: HistoryItemDecorator?) {
    guard let item else { return }

    cleanup(item)
    let id = item.item.persistentModelID
    do {
      deleteFromStorage(item.item)
      try Storage.shared.context.save()
      search.update(removing: [id])
      hasOlderItems = try window.olderStart(in: Storage.shared.context) != nil
    } catch {
      report(error)
      return
    }

    pinManager.remove(item)
    allUnpinnedItems.removeAll { $0.item == item.item }
    filteredPinnedItems.removeAll { $0 == item }
    filteredUnpinnedItems.removeAll { $0.item == item.item }
    sessionLog.removeValues { $0 == item.item }
    if isSearching { updateSearchResults() }

    updateUnpinnedShortcuts()
    Task {
      AppState.shared.popup.needsResize = true
    }
  }

  @MainActor
  private func transferContents(from existingItem: HistoryItem, to newItem: HistoryItem) {
    deleteContents(of: newItem)
    newItem.contents = existingItem.contents
    existingItem.contents = []
  }

  @MainActor
  private func deleteFromStorage(_ item: HistoryItem) {
    deleteContents(of: item)
    Storage.shared.context.delete(item)
  }

  @MainActor
  private func deleteContents(of item: HistoryItem) {
    item.contents.forEach(Storage.shared.context.delete)
  }

  @MainActor
  private func cleanup(_ item: HistoryItemDecorator) {
    item.cleanupImages()
  }

  @MainActor
  func select(_ item: HistoryItemDecorator?, flags modifierFlags: NSEvent.ModifierFlags) {
    guard let item else {
      return
    }

    if modifierFlags.isEmpty {
      AppState.shared.popup.close()
      Clipboard.shared.copy(item.item, removeFormatting: Defaults[.removeFormattingByDefault])
      if Defaults[.pasteByDefault] {
        Clipboard.shared.paste()
      }
    } else {
      switch HistoryItemAction(modifierFlags) {
      case .copy:
        AppState.shared.popup.close()
        Clipboard.shared.copy(item.item)
      case .paste:
        AppState.shared.popup.close()
        Clipboard.shared.copy(item.item)
        Clipboard.shared.paste()
      case .pasteWithoutFormatting:
        AppState.shared.popup.close()
        Clipboard.shared.copy(item.item, removeFormatting: true)
        Clipboard.shared.paste()
      case .unknown:
        return
      }
    }

    Task {
      searchQuery = ""
    }
  }

  @MainActor
  func startPasteStack(selection: inout Selection<HistoryItemDecorator>, flags modifierFlags: NSEvent.ModifierFlags) {
    guard AppState.shared.multiSelectionEnabled else { return }
    guard let item = selection.first else { return }
    PasteStack.initializeIfNeeded()

    let stack = PasteStack(items: selection.items, modifierFlags: modifierFlags)
    pasteStack = stack

    logger.info("Initialising PasteStack with \(stack.items.count) items")

    if modifierFlags.isEmpty {
      AppState.shared.popup.close()
      Clipboard.shared.copy(item.item, removeFormatting: Defaults[.removeFormattingByDefault])
    } else {
      switch HistoryItemAction(modifierFlags) {
      case .copy:
        AppState.shared.popup.close()
        Clipboard.shared.copy(item.item)
      case .paste:
        AppState.shared.popup.close()
        Clipboard.shared.copy(item.item)
      case .pasteWithoutFormatting:
        AppState.shared.popup.close()
        Clipboard.shared.copy(item.item, removeFormatting: true)
        Clipboard.shared.paste()
      case .unknown:
        return
      }
    }

    Task {
      searchQuery = ""
    }
  }

  func handlePasteStack() {
    guard let stack = pasteStack else {
      return
    }

    guard !stack.items.isEmpty else {
      pasteStack = nil
      logger.info("PasteStack is empty")
      return
    }

    stack.items.removeFirst()

    guard let item = stack.items.first else {
      pasteStack = nil
      logger.info("PasteStack is empty")
      return
    }

    logger.info("Copying from PasteStack. \(stack.items.count) items remaining in stack.")

    Task {
      if stack.modifierFlags.isEmpty {
        Clipboard.shared.copy(item.item, removeFormatting: Defaults[.removeFormattingByDefault])
      } else {
        switch HistoryItemAction(stack.modifierFlags) {
        case .copy:
          Clipboard.shared.copy(item.item)
        case .paste:
          Clipboard.shared.copy(item.item)
        case .pasteWithoutFormatting:
          Clipboard.shared.copy(item.item, removeFormatting: true)
        case .unknown:
          return
        }
      }
    }
  }

  func interruptPasteStack() {
    guard pasteStack != nil else {
      return
    }
    logger.info("Interrupting PasteStack")
    pasteStack = nil
  }

  @MainActor
  func togglePin(_ item: HistoryItemDecorator?) {
    guard let item else { return }

    let wasPinned = item.isPinned
    pinManager.toggle(item)
    guard item.isPinned != wasPinned else { return }

    if wasPinned {
      if item.item.lastCopiedAt >= window.start {
        insertUnpinned(item)
      } else {
        hasOlderItems = true
      }
    } else {
      allUnpinnedItems.removeAll { $0.item == item.item }
    }

    searchQuery = ""
    itemEdited(item.item)
    if wasPinned {
      do { try trimOverflow(day: item.item.lastCopiedAt) } catch { report(error) }
    }
    updateUnpinnedShortcuts()
    if item.isUnpinned && allUnpinnedItems.contains(item) {
      AppState.shared.navigator.scrollTarget = item.id
    }
  }

  @MainActor
  func movePin(from source: IndexSet, to destination: Int) {
    guard searchQuery.isEmpty else { return }
    pinManager.move(from: source, to: destination)
  }

  @MainActor
  func updatePin(_ item: HistoryItem, to pin: String) {
    guard let itemDecorator = firstStoredItem(where: { $0.item.id == item.id }) else { return }

    let wasPinned = itemDecorator.isPinned
    pinManager.updatePin(of: itemDecorator, to: pin)
    if !wasPinned && itemDecorator.isPinned {
      allUnpinnedItems.removeAll { $0.item == item }
    }
    // The editor commits the pin, alias and contents as one change.
    updateShortcuts()
  }

  func itemEdited(_ item: HistoryItem) {
    guard item.modelContext != nil, !item.isDeleted else { return }
    do {
      try Storage.shared.context.save()
      search.update([item])
      if hasOlderItems && item.pin != nil {
        hasOlderItems = try window.olderStart(in: Storage.shared.context) != nil
      }
      if !searchQuery.isEmpty { updateSearchResults() }
    } catch {
      report(error)
    }
  }

  @MainActor
  private func findSimilarItem(_ item: HistoryItem) -> HistoryItem? {
    // Most copies contain a plain-text flavor. Let the store narrow those
    // candidates before comparing the remaining flavors, even for older dates.
    let type = NSPasteboard.PasteboardType.string.rawValue
    if let value = item.contents.first(where: { $0.type == type })?.value {
      let descriptor = FetchDescriptor<HistoryItemContent>(
        predicate: #Predicate { $0.type == type && $0.value == value }
      )
      if let matches = try? Storage.shared.context.fetch(descriptor) {
        let candidates = matches.compactMap(\.item).filter { $0 != item && $0.supersedes(item) }
        return candidates.max { $0.lastCopiedAt < $1.lastCopiedAt } ?? isModified(item)
      }
    }

    if let duplicate = firstStoredItem(where: { $0.item != item && $0.item.supersedes(item) }) {
      return duplicate.item
    }

    return isModified(item)
  }

  private func isModified(_ item: HistoryItem) -> HistoryItem? {
    if let modified = item.modified {
      return sessionLog[modified]
    }

    return nil
  }

  private func updateSearchResults(debounce: Bool = false) {
    searchTask?.cancel()
    hasMoreSearchResults = false
    filteredPinnedItems.forEach { $0.attributedTitle = nil }
    filteredUnpinnedItems.forEach { $0.attributedTitle = nil }
    filteredPinnedItems = []
    filteredUnpinnedItems = []
    historyError = nil
    guard !searchQuery.isEmpty else {
      isSearching = false
      updateUnpinnedShortcuts()
      AppState.shared.navigator.select(item: firstUnpinnedItem)
      AppState.shared.popup.needsResize = true
      return
    }
    isSearching = true
    AppState.shared.navigator.select(item: nil)
    searchTask = Task {
      if debounce { try? await Task.sleep(for: .milliseconds(200)) }
      guard !Task.isCancelled else { return }
      await fetchSearchPage(offset: 0)
    }
  }

  func loadMoreSearchResults() async {
    guard hasMoreSearchResults && !isSearching && !searchQuery.isEmpty else { return }
    isSearching = true
    searchTask = Task { await fetchSearchPage(offset: filteredUnpinnedItems.count) }
    await searchTask?.value
  }

  private func fetchSearchPage(offset: Int) async {
    let pageSize = 200
    defer {
      if !Task.isCancelled {
        isSearching = false
        AppState.shared.popup.needsResize = true
      }
    }
    do {
      let hits = try await search.results(searchQuery, mode: Defaults[.searchMode], offset: offset, limit: pageSize + 1)
      try Task.checkCancellation()
      let models = try HistorySearch.fetch(hits.map(\.id), in: Storage.shared.context)
      // A decoded SwiftData identifier can have a different hash than
      // the live model's identifier. Use the canonical index key to join.
      let encoder = JSONEncoder()
      encoder.outputFormatting = .sortedKeys
      let byID = try Dictionary(uniqueKeysWithValues: models.map { (try encoder.encode($0.persistentModelID), $0) })
      let pins = Dictionary(uniqueKeysWithValues: allPinnedItems.map { ($0.item.persistentModelID, $0) })
      var pinned = Set<UUID>()
      var page = [HistoryItemDecorator]()
      for hit in hits {
        guard let model = byID[hit.key] else { continue }
        let decorator: HistoryItemDecorator
        if let pin = pins[model.persistentModelID] {
          pinned.insert(pin.id)
          decorator = pin
        } else {
          decorator = HistoryItemDecorator(model)
          page.append(decorator)
        }
        decorator.highlight(searchQuery, hit.ranges, in: hit.snippet)
      }
      if offset == 0 {
        filteredPinnedItems = allPinnedItems.filter { pinned.contains($0.id) }
      }
      hasMoreSearchResults = page.count > pageSize
      filteredUnpinnedItems.append(contentsOf: page.prefix(pageSize))
      updateUnpinnedShortcuts()
      if offset == 0 { AppState.shared.navigator.highlightFirst() }
      historyError = nil
    } catch {
      if !Task.isCancelled { report(error, searching: true) }
    }
  }

  private func firstStoredItem(
    where predicate: (HistoryItemDecorator) -> Bool
  ) -> HistoryItemDecorator? {
    allPinnedItems.first(where: predicate) ?? allUnpinnedItems.first(where: predicate)
      ?? filteredUnpinnedItems.first(where: predicate)
  }

  private func insertUnpinned(_ item: HistoryItemDecorator) {
    let date = item.item.lastCopiedAt
    let calendar = Calendar.current
    let day = calendar.startOfDay(for: date)
    let order = Defaults[.sortBy]
    let index = allUnpinnedItems.firstIndex { existing in
      let other = existing.item
      if other.lastCopiedAt < day { return true }
      guard calendar.isDate(other.lastCopiedAt, inSameDayAs: date) else { return false }
      switch order {
      case .lastCopiedAt: return date > other.lastCopiedAt
      case .firstCopiedAt: return item.item.firstCopiedAt > other.firstCopiedAt
      case .numberOfCopies: return item.item.numberOfCopies > other.numberOfCopies
      }
    }
    allUnpinnedItems.insert(item, at: index ?? allUnpinnedItems.count)
  }

  private func updateShortcuts() {
    for item in pinManager.pinnedItems {
      if let pin = item.item.pin {
        item.shortcuts = KeyShortcut.create(character: pin)
      }
    }

    updateUnpinnedShortcuts()
  }

  @MainActor
  private func updateTitlesForSpecialSymbols() {
    let changed = (allPinnedItems + allUnpinnedItems).filter { $0.item.imageData == nil }
    for item in changed {
      updateTitle(item: item, title: item.item.generateTitle())
    }
    do {
      try Storage.shared.context.save()
      search.update(changed.map(\.item))
      if !searchQuery.isEmpty { updateSearchResults() }
    } catch {
      report(error)
    }
  }

  @MainActor
  private func updateTitle(item: HistoryItemDecorator, title: String) {
    item.title = title
    item.item.title = title
  }

  @ObservationIgnored private var previousShortcuts: [HistoryItemDecorator] = []

  private func updateUnpinnedShortcuts() {
    let shortcutItems = unpinnedItems.lazy.filter(\.isVisible)
    for item in previousShortcuts {
      item.shortcuts = []
    }
    previousShortcuts = Array(shortcutItems.prefix(9))

    var index = 1
    for item in previousShortcuts {
      item.shortcuts = KeyShortcut.create(character: String(index))
      index += 1
    }
  }
}
