import AppKit
import Defaults
import Fuse

class Search {
  nonisolated enum Mode: String, Sendable, CaseIterable, Identifiable, CustomStringConvertible, Defaults.Serializable {
    case exact
    case fuzzy
    case regexp
    case mixed

    var id: Self { self }

    var description: String {
      switch self {
      case .exact:
        return NSLocalizedString("Exact", tableName: "GeneralSettings", comment: "")
      case .fuzzy:
        return NSLocalizedString("Fuzzy", tableName: "GeneralSettings", comment: "")
      case .regexp:
        return NSLocalizedString("Regex", tableName: "GeneralSettings", comment: "")
      case .mixed:
        return NSLocalizedString("Mixed", tableName: "GeneralSettings", comment: "")
      }
    }
  }

  struct SearchResult: Equatable {
    var score: Double?
    var object: Searchable
    var ranges: [Range<String.Index>] = []
  }

  typealias Searchable = HistoryItemDecorator

  /// The same matcher verifies SQLite candidates and computes highlights.
  /// A mixed search falls back only when the preceding pass found nothing.
  nonisolated struct Matcher {
    let query: String
    let mode: Mode
    private let fuse: Fuse
    private let pattern: Fuse.Pattern?

    init(query: String, mode: Mode) {
      self.query = query
      self.mode = mode
      fuse = Fuse(threshold: 0.7)
      pattern = mode == .fuzzy && query.count <= 32 ? fuse.createPattern(from: query) : nil
    }

    struct Match {
      var score: Double?
      var ranges: [Range<String.Index>]
    }

    func match(_ text: String) -> Match? {
      if mode == .fuzzy, let pattern {
        // Fuse penalizes the distance from the beginning of a string. Check
        // long text in overlapping windows, including the very last one.
        if text.utf8.count > 5_000, let range = text.range(of: query, options: .caseInsensitive) {
          return Match(score: 0, ranges: [range])
        }
        var start = text.startIndex
        let long = text.utf8.count > 5_000
        let engine = long ? Fuse(distance: 10_000, threshold: 0.7) : fuse
        while start < text.endIndex && !Task.isCancelled {
          let end = text.index(start, offsetBy: 5_000, limitedBy: text.endIndex) ?? text.endIndex
          if let result = engine.search(pattern, in: String(text[start..<end])) {
            let ranges: [Range<String.Index>] = result.ranges.compactMap { range in
              guard let lower = text.index(start, offsetBy: range.lowerBound, limitedBy: end),
                    let upper = text.index(start, offsetBy: range.upperBound + 1, limitedBy: end)
              else { return nil }
              return lower..<upper
            }
            return Match(score: result.score, ranges: ranges)
          }
          guard end != text.endIndex else { break }
          start = text.index(end, offsetBy: -64)
        }
        return nil
      }

      let options: NSString.CompareOptions = mode == .regexp ? .regularExpression : .caseInsensitive
      guard let range = text.range(of: query, options: options) else { return nil }
      return Match(ranges: [range])
    }
  }

  func search(string: String, within: [Searchable]) -> [SearchResult] {
    guard !string.isEmpty else { return within.map { SearchResult(object: $0) } }
    for mode in Defaults[.searchMode].passes {
      let matcher = Matcher(query: string, mode: mode)
      let results = within.compactMap { item -> SearchResult? in
        guard let match = matcher.match(item.title) else { return nil }
        return SearchResult(score: match.score, object: item, ranges: match.ranges)
      }
      if !results.isEmpty {
        return mode == .fuzzy ? results.sorted { ($0.score ?? 0) < ($1.score ?? 0) } : results
      }
    }
    return []
  }
}

nonisolated extension Search.Mode {
  var passes: [Self] { self == .mixed ? [.exact, .regexp, .fuzzy] : [self] }
}
