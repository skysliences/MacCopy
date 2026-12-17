import Foundation
import SQLite3

/// A disposable, device-local index. Only the search worker may access its connection.
/// SwiftData remains authoritative. Never point this at the SwiftData store.
nonisolated final class HistoryIndex {
  private struct Failure: LocalizedError {
    let code: Int32
    var errorDescription: String? { String(cString: sqlite3_errstr(code)) }
  }

  private let database: OpaquePointer
  private var indexed = false
  private static let transient = unsafeBitCast(-1, to: sqlite3_destructor_type.self)

  convenience init(url: URL?) throws {
    guard let url else {
      try self.init(path: ":memory:")
      return
    }
    let manager = FileManager.default
    try manager.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true,
                                attributes: [.posixPermissions: 0o700])
    // macOS aliases /var and /tmp. Resolve the directory, but never follow
    // a symlink at the index file itself.
    guard let directory = realpath(url.deletingLastPathComponent().path, nil) else {
      throw CocoaError(.fileReadUnknown)
    }
    defer { free(directory) }
    let path = String(cString: directory) + "/" + url.lastPathComponent
    do {
      try self.init(path: path)
    } catch let error as Failure where error.code == SQLITE_NOTADB || error.code == SQLITE_CORRUPT {
      // Only discard a corrupt cache. A busy, read-only or full disk must never trigger a reset.
      try manager.removeItem(at: url)
      try self.init(path: path)
    }
    var file = url
    var attributes = URLResourceValues()
    attributes.isExcludedFromBackup = true
    try? file.setResourceValues(attributes)
  }

  private init(path: String) throws {
    var handle: OpaquePointer?
    let flags = SQLITE_OPEN_CREATE | SQLITE_OPEN_READWRITE | SQLITE_OPEN_NOFOLLOW
    let status = sqlite3_open_v2(path, &handle, flags, nil)
    guard status == SQLITE_OK, let handle else {
      sqlite3_close_v2(handle)
      throw Failure(code: status)
    }
    database = handle
    if path != ":memory:" {
      try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: path)
    }
    sqlite3_busy_timeout(database, 2_000)
    try execute("PRAGMA secure_delete = ON; PRAGMA temp_store = MEMORY; PRAGMA journal_mode = DELETE;")
    try execute("""
      CREATE TABLE IF NOT EXISTS documents (
        rowid INTEGER PRIMARY KEY, id BLOB UNIQUE NOT NULL, title TEXT NOT NULL,
        body TEXT NOT NULL, date REAL NOT NULL, pinned INTEGER NOT NULL
      );
      CREATE INDEX IF NOT EXISTS by_date ON documents(pinned DESC, date DESC, rowid DESC);
      CREATE TABLE IF NOT EXISTS checkpoint (id INTEGER PRIMARY KEY CHECK(id = 1), date REAL NOT NULL);
      """)
    try configureFTS()
  }

  deinit {
    sqlite3_close_v2(database)
  }

  private func configureFTS() throws {
    // Original strings stay in documents for highlighting, regex and fuzzy matches.
    // The FTS table holds only postings, not a second copy of the clipboard text.
    do {
      try execute("""
        CREATE VIRTUAL TABLE IF NOT EXISTS terms USING fts5(
          text, content='', tokenize='trigram case_sensitive 1'
        )
        """)
    } catch let error as Failure where error.code == SQLITE_ERROR {
      let message = String(cString: sqlite3_errmsg(database))
      guard message.contains("tokenizer") || message.contains("no such module") else { throw error }
      return
    }
    indexed = true
    if sqlite3_libversion_number() >= 3_042_000 {
      try execute("INSERT INTO terms(terms, rank) VALUES('secure-delete', 1)")
    }
    var version = 0
    try rows("PRAGMA user_version") { version = Int(sqlite3_column_int($0, 0)) }
    if version == 0 {
      try transaction {
        try rebuildTerms()
        try execute("PRAGMA user_version = 1")
      }
    }
  }

  func transaction<T>(_ body: () throws -> T) throws -> T {
    guard sqlite3_get_autocommit(database) != 0 else { return try body() }
    try execute("BEGIN IMMEDIATE")
    do {
      let result = try body()
      try execute("COMMIT")
      return result
    } catch {
      try? execute("ROLLBACK")
      throw error
    }
  }

  func upsert(id: Data, title: String, body: String, date: Date, pinned: Bool) throws {
    try transaction {
      try remove(id: id)
      try rows("INSERT INTO documents(id,title,body,date,pinned) VALUES(?,?,?,?,?)",
               [.blob(id), .text(title), .text(body), .date(date), .integer(pinned ? 1 : 0)])
      if indexed {
        try addTerms(rowID: sqlite3_last_insert_rowid(database), title: title, body: body)
      }
    }
  }

  func remove(id: Data) throws {
    try transaction {
      try rows("DELETE FROM documents WHERE id = ? RETURNING rowid,title,body", [.blob(id)]) { row in
        guard indexed else { return }
        let text = terms(title: string(row, 1), body: string(row, 2))
        try rows("INSERT INTO terms(terms,rowid,text) VALUES('delete',?,?)",
                 [.integer(sqlite3_column_int64(row, 0)), .text(text)])
      }
    }
  }

  func removeAll(includePinned: Bool) throws {
    try transaction {
      try execute(includePinned ? "DELETE FROM documents" : "DELETE FROM documents WHERE pinned = 0")
      if includePinned { try execute("DELETE FROM checkpoint") }
      if indexed { try rebuildTerms() }
    }
  }

  private func rebuildTerms() throws {
    try execute("INSERT INTO terms(terms) VALUES('delete-all')")
    try rows("SELECT rowid,title,body FROM documents") { row in
      try addTerms(rowID: sqlite3_column_int64(row, 0), title: string(row, 1), body: string(row, 2))
    }
  }

  private func addTerms(rowID: Int64, title: String, body: String) throws {
    let text = terms(title: title, body: body)
    try rows("INSERT INTO terms(rowid,text) VALUES(?,?)", [.integer(rowID), .text(text)])
  }

  private func terms(title: String, body: String) -> String {
    // Most clipboard titles are already prefixes of the body.
    normalized(body.hasPrefix(title) ? body : title + "\n" + body)
  }

  func checkpoint() throws -> Date? {
    var result: Date?
    try rows("SELECT date FROM checkpoint") { result = date($0, 0) }
    return result
  }

  func setCheckpoint(_ date: Date) throws {
    try rows("INSERT OR REPLACE INTO checkpoint(id,date) VALUES(1,?)", [.date(date)])
  }

  /// Emits pins first, then unpinned candidates, newest first within each group.
  /// The caller verifies the match in the original text.
  /// A nil query and patterns too short for a trigram stream every document.
  func scan(
    matching query: String?,
    _ visit: (Data, String, String, Date, Bool) throws -> Bool
  ) throws {
    func emit(_ row: OpaquePointer) throws -> Bool {
      try Task.checkCancellation()
      return try visit(identifier(row), string(row, 1), string(row, 2), date(row, 3), sqlite3_column_int(row, 4) != 0)
    }

    try Task.checkCancellation()
    sqlite3_progress_handler(database, 2_000, { _ in Task.isCancelled ? 1 : 0 }, nil)
    defer { sqlite3_progress_handler(database, 0, nil, nil) }

    let select = "SELECT id,title,body,date,pinned FROM documents"
    let order = " ORDER BY pinned DESC, date DESC, documents.rowid DESC"
    let pattern = normalized(query ?? "")
    guard indexed, pattern.unicodeScalars.prefix(3).count == 3 else {
      try statement(select + order, []) { row in
        while try step(row) {
          if try !emit(row) { break }
        }
      }
      return
    }

    // Escape literal phrases and bound their length in case a long text was pasted.
    // Sort only row IDs. Large clipboard bodies are read one at a time, until the page fills.
    let literal = String(pattern.unicodeScalars.prefix(128)).replacingOccurrences(of: "\"", with: "\"\"")
    let hits = """
      SELECT documents.rowid FROM terms JOIN documents ON documents.rowid = terms.rowid
      WHERE terms MATCH ?
      """
    try statement(hits + order, [.text("\"\(literal)\"")]) { hit in
      try statement(select + " WHERE rowid = ?", []) { row in
        while try step(hit) {
          try check(sqlite3_reset(row))
          try check(sqlite3_bind_int64(row, 1, sqlite3_column_int64(hit, 0)))
          if try step(row), try !emit(row) { break }
        }
      }
    }
  }

  private func normalized(_ text: String) -> String {
    let folded = text.folding(options: .caseInsensitive, locale: nil).decomposedStringWithCanonicalMapping
    if folded.utf8.allSatisfy({ $0 > 0 && $0 < 128 }) { return folded }

    // Trigram needs three scalars. Pad non-ASCII scalars at their boundaries
    // (中文 → ␟中␟文␟) so even a single Chinese character has an indexed token.
    var output = String.UnicodeScalarView()
    var pad = false
    for scalar in folded.unicodeScalars {
      if pad || !scalar.isASCII { output.append("\u{1F}") }
      output.append(scalar == "\0" ? " " : scalar)
      pad = !scalar.isASCII
    }
    if pad { output.append("\u{1F}") }
    return String(output)
  }

  private func execute(_ sql: String) throws {
    try check(sqlite3_exec(database, sql, nil, nil, nil))
  }

  private func rows(
    _ sql: String, _ bindings: [Binding] = [], _ visit: (OpaquePointer) throws -> Void = { _ in }
  ) throws {
    try statement(sql, bindings) { row in
      while try step(row) { try visit(row) }
    }
  }

  private enum Binding {
    case integer(Int64), blob(Data), text(String), date(Date)
  }

  private func statement(_ sql: String, _ bindings: [Binding], _ body: (OpaquePointer) throws -> Void) throws {
    var prepared: OpaquePointer?
    try check(sqlite3_prepare_v2(database, sql, -1, &prepared, nil))
    guard let prepared else { throw Failure(code: SQLITE_MISUSE) }
    defer { sqlite3_finalize(prepared) }

    for (offset, value) in bindings.enumerated() {
      let column = Int32(offset + 1)
      switch value {
      case .integer(let number):
        try check(sqlite3_bind_int64(prepared, column, number))
      case .blob(let data):
        try data.withUnsafeBytes {
          try check(sqlite3_bind_blob64(prepared, column, $0.baseAddress, UInt64($0.count), Self.transient))
        }
      case .text(let text):
        let length = UInt64(text.utf8.count)
        try check(sqlite3_bind_text64(prepared, column, text, length, Self.transient, UInt8(SQLITE_UTF8)))
      case .date(let date):
        try check(sqlite3_bind_double(prepared, column, date.timeIntervalSinceReferenceDate))
      }
    }
    try body(prepared)
  }

  private func check(_ result: Int32) throws {
    if result == SQLITE_INTERRUPT { throw CancellationError() }
    guard result == SQLITE_OK else {
      throw Failure(code: result)
    }
  }

  private func step(_ statement: OpaquePointer) throws -> Bool {
    let result = sqlite3_step(statement)
    if result == SQLITE_ROW { return true }
    if result == SQLITE_DONE { return false }
    try check(result)
    return false
  }

  private func identifier(_ row: OpaquePointer) -> Data {
    guard let bytes = sqlite3_column_blob(row, 0) else { return Data() }
    return Data(bytes: bytes, count: Int(sqlite3_column_bytes(row, 0)))
  }

  private func string(_ row: OpaquePointer, _ column: Int32) -> String {
    guard let bytes = sqlite3_column_text(row, column) else { return "" }
    let buffer = UnsafeBufferPointer(start: bytes, count: Int(sqlite3_column_bytes(row, column)))
    return String(decoding: buffer, as: UTF8.self)
  }

  private func date(_ row: OpaquePointer, _ column: Int32) -> Date {
    Date(timeIntervalSinceReferenceDate: sqlite3_column_double(row, column))
  }
}
