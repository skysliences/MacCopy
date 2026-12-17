import Defaults
import SwiftUI

struct HistoryListView: View {
  @Binding var searchQuery: String
  @FocusState.Binding var searchFocused: Bool
  @State private var loadingPage = false

  @Environment(AppState.self) private var appState
  @Environment(ModifierFlags.self) private var modifierFlags
  @Environment(\.scenePhase) private var scenePhase

  @Default(.pinTo) private var pinTo
  @Default(.showFooter) private var showFooter

  private var pinnedItems: [HistoryItemDecorator] {
    appState.history.pinnedItems
  }
  private var unpinnedItems: [HistoryItemDecorator] {
    appState.history.unpinnedItems
  }
  private var hasNextPage: Bool {
    searchQuery.isEmpty ? appState.history.hasOlderItems : appState.history.hasMoreSearchResults
  }

  private var pinsVisible: Bool {
    return !pinnedItems.isEmpty
  }

  private var pasteStackVisible: Bool {
    if let stack = appState.history.pasteStack,
       !stack.items.isEmpty {
      return true
    }
    return false
  }

  private var topPadding: CGFloat {
    return Popup.verticalSeparatorPadding
  }

  private var bottomPadding: CGFloat {
    return showFooter
      ? Popup.verticalSeparatorPadding
      : (Popup.verticalSeparatorPadding - 1)
  }

  private func topSeparator() -> some View {
    Divider()
      .padding(.horizontal, Popup.horizontalSeparatorPadding)
      .padding(.top, Popup.verticalSeparatorPadding)
  }

  @ViewBuilder
  private func bottomSeparator() -> some View {
    Divider()
      .padding(.horizontal, Popup.horizontalSeparatorPadding)
      .padding(.bottom, Popup.verticalSeparatorPadding)
  }

  @ViewBuilder
  private func separator() -> some View {
    Divider()
      .padding(.horizontal, Popup.horizontalSeparatorPadding)
      .padding(.vertical, Popup.verticalSeparatorPadding)
  }

  private func loadPage() {
    guard !loadingPage, !appState.history.isSearching, hasNextPage else { return }
    let query = searchQuery
    let firstNewIndex = unpinnedItems.count
    let selection = appState.navigator.leadSelection
    loadingPage = true
    Task {
      defer { loadingPage = false }
      if query.isEmpty {
        await appState.history.loadOlder()
      } else {
        await appState.history.loadMoreSearchResults()
      }
      guard query == searchQuery, scenePhase == .active,
            appState.navigator.leadSelection == selection,
            unpinnedItems.indices.contains(firstNewIndex) else { return }
      appState.navigator.select(item: unpinnedItems[firstNewIndex])
      searchFocused = true
    }
  }

  @ViewBuilder
  private var pageButton: some View {
    if loadingPage {
      ProgressView()
        .controlSize(.small)
        .frame(height: Popup.itemHeight)
    } else if hasNextPage && !appState.history.isSearching {
      Button(action: loadPage) {
        HStack(spacing: 8) {
          Image(systemName: searchQuery.isEmpty ? "calendar.badge.clock" : "chevron.down")
          if searchQuery.isEmpty {
            Text("Load previous week", tableName: "Timeline")
          } else {
            Text("Load more results", tableName: "StorageSettings")
          }
          Spacer(minLength: 2)
          ShortcutKeycap(label: "⌘⇟")
            .accessibilityHidden(true)
        }
        .font(.system(size: 12, weight: .medium))
        .foregroundStyle(Color.accentColor)
        .padding(.horizontal, 10)
        .frame(minHeight: 34)
        .contentShape(Rectangle())
      }
      .buttonStyle(PageButtonStyle())
      .keyboardShortcut(.pageDown, modifiers: .command)
      .accessibilityIdentifier(searchQuery.isEmpty ? "load-older-history" : "load-more-results")
      .excludeFromWindowMovableByBackground()
      .padding(.top, Popup.verticalSeparatorPadding)
    }
  }

  @ViewBuilder
  private var historyStatus: some View {
    if let error = appState.history.historyError {
      Label {
        Text(verbatim: error)
      } icon: {
        Image(systemName: "exclamationmark.triangle")
          .foregroundStyle(.orange)
      }
      .font(.callout)
      .padding(Popup.horizontalSeparatorPadding)
    }
  }

  @ViewBuilder
  private var emptyState: some View {
    if !pinsVisible && unpinnedItems.isEmpty && !loadingPage && appState.history.historyError == nil {
      if appState.history.isSearching {
        HStack(spacing: 8) {
          ProgressView().controlSize(.small)
          Text("Searching all dates…", tableName: "StorageSettings")
            .foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity, minHeight: 100)
      } else {
        EmptyTimeline(query: $searchQuery, hasEarlierCopies: hasNextPage)
      }
    }
  }

  var body: some View {
    let topPinsVisible = pinTo == .top && pinsVisible
    let bottomPinsVisible = pinTo == .bottom && pinsVisible
    let historyEmpty = unpinnedItems.isEmpty && !hasNextPage && !loadingPage
    let topSeparatorVisible = !historyEmpty && (topPinsVisible || pasteStackVisible)
    let bottomSeparatorVisible = !historyEmpty && bottomPinsVisible
    let scrollTopPadding = topSeparatorVisible ? Popup.verticalSeparatorPadding : topPadding
    let scrollBottomPadding = bottomSeparatorVisible ? Popup.verticalSeparatorPadding : bottomPadding

    VStack(spacing: 0) {
      historyStatus

      if let stack = appState.history.pasteStack,
         !stack.items.isEmpty {
        PasteStackView(stack: stack)

        if topPinsVisible {
          separator()
        }
      }

      if topPinsVisible {
        PinsView(items: pinnedItems)
      }

      if topSeparatorVisible {
        topSeparator()
      } else if showFooter && historyEmpty {
        Spacer()
          .frame(height: Popup.verticalSeparatorPadding)
      }
    }
    .padding(.top, topSeparatorVisible ? topPadding : 0)
    .readHeight(appState, into: \.popup.extraTopHeight)

    ScrollView {
      ScrollViewReader { proxy in
        VStack(spacing: 0) {
          emptyState
          MultipleSelectionListView(items: unpinnedItems) { previous, item, next, index in
            DatedHistoryRow(item: item, previous: previous, next: next, index: index)
          }
          pageButton
        }
        .padding(.top, scrollTopPadding)
        .padding(.bottom, scrollBottomPadding)
        .task(id: appState.navigator.scrollTarget) {
          guard appState.navigator.scrollTarget != nil else { return }

          try? await Task.sleep(for: .milliseconds(10))
          guard !Task.isCancelled else { return }

          if let selection = appState.navigator.scrollTarget {
            proxy.scrollTo(selection)
            appState.navigator.scrollTarget = nil
          }
        }
        .onChange(of: scenePhase) {
          if scenePhase == .active {
            searchFocused = true
            appState.navigator.isKeyboardNavigating = true
            appState.navigator.select(item: appState.history.firstUnpinnedItem ?? appState.history.firstPinnedItem)
            appState.preview.enableAutoOpen()
            appState.preview.resetAutoOpenSuppression()
            appState.preview.startAutoOpen()
          } else {
            modifierFlags.flags = []
            appState.navigator.isKeyboardNavigating = true
            appState.preview.cancelAutoOpen()
          }
        }
        // Calculate the total height inside a scroll view.
        .background {
          GeometryReader { geo in
            Color.clear
              .task(id: appState.popup.needsResize) {
                try? await Task.sleep(for: .milliseconds(10))
                guard !Task.isCancelled else { return }

                if appState.popup.needsResize {
                  appState.popup.resize(height: geo.size.height)
                }
              }
          }
        }
      }
      .contentMargins(.leading, 10, for: .scrollIndicators)
      .contentMargins(.top, scrollTopPadding, for: .scrollIndicators)
      .contentMargins(.bottom, scrollBottomPadding, for: .scrollIndicators)
    }
    .accessibilityIdentifier("history-scroll-view")

    VStack(spacing: 0) {
      if bottomSeparatorVisible {
        bottomSeparator()
      }

      if bottomPinsVisible {
        PinsView(items: pinnedItems)
      }
    }
    .padding(.bottom, bottomPinsVisible ? bottomPadding : 0)
    .readHeight(appState, into: \.popup.extraBottomHeight)
  }
}

// Keep one lazy row per record so date headings never become keyboard or shortcut targets.
private struct DatedHistoryRow: View {
  @Environment(\.calendar) private var calendar

  let item: HistoryItemDecorator
  let previous: HistoryItemDecorator?
  let next: HistoryItemDecorator?
  let index: Int

  private func sameDay(_ neighbor: HistoryItemDecorator?) -> HistoryItemDecorator? {
    guard let neighbor, calendar.isDate(neighbor.item.lastCopiedAt, inSameDayAs: item.item.lastCopiedAt)
    else { return nil }
    return neighbor
  }

  var body: some View {
    let previousOnDay = sameDay(previous)
    let nextOnDay = sameDay(next)
    VStack(spacing: 0) {
      if previousOnDay == nil {
        TimelineHeading(date: item.item.lastCopiedAt)
          .padding(.top, index == 0 ? 0 : Popup.verticalSeparatorPadding)
      }
      HistoryItemView(item: item, previous: previousOnDay, next: nextOnDay, index: index)
        .overlay(alignment: .bottom) {
          if let nextOnDay, !nextOnDay.isSelected && !item.isSelected {
            Divider()
              .padding(.leading, 45)
              .padding(.trailing, 10)
              .opacity(0.42)
              .allowsHitTesting(false)
          }
        }
    }
  }
}

struct TimelineHeading: View {
  @Environment(\.calendar) private var calendar
  let date: Date?

  var body: some View {
    HStack(spacing: 8) {
      Group {
        if let date {
          let today = calendar.isDateInToday(date)
          let tint = today ? Color.accentColor : Color.secondary
          Circle()
            .fill(tint)
            .frame(width: 6, height: 6)
            .padding(3)
            .background(tint.opacity(0.14), in: Circle())
        } else {
          Image(systemName: "pin.fill")
            .foregroundStyle(Color.accentColor)
        }
      }
      .frame(width: 25)
      .accessibilityHidden(true)
      if let date {
        if calendar.isDateInToday(date) {
          Text("Today", tableName: "Timeline")
            .foregroundStyle(Color.accentColor)
        } else if calendar.isDateInYesterday(date) {
          Text("Yesterday", tableName: "Timeline")
        } else {
          Text(date, format: .dateTime.weekday(.wide))
        }
        Text(date, format: .dateTime.year().month(.abbreviated).day())
          .font(.system(size: 11))
          .foregroundStyle(.secondary)
      } else {
        Text("Pinned", tableName: "Timeline")
      }
      VStack { Divider().opacity(0.65) }
    }
    .font(.system(size: 12, weight: .semibold))
    .lineLimit(1)
    .padding(.horizontal, 10)
    .frame(minHeight: 30)
    .accessibilityElement(children: .combine)
    .accessibilityAddTraits(.isHeader)
    .accessibilityIdentifier(date == nil ? "history-pinned-header" : "history-date-header")
  }
}

private struct PageButtonStyle: ButtonStyle {
  @State private var hovered = false

  func makeBody(configuration: Configuration) -> some View {
    let background = Color.accentColor.opacity(configuration.isPressed ? 0.16 : (hovered ? 0.1 : 0.05))
    return configuration.label
      .background(background, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
      .onHover { hovered = $0 }
  }
}

private struct EmptyTimeline: View {
  @Binding var query: String
  let hasEarlierCopies: Bool
  @Default(.captureConsent) private var captureConsent
  @Default(.ignoreEvents) private var paused
  @Default(.enabledPasteboardTypes) private var types

  var body: some View {
    VStack(spacing: 6) {
      let searching = !query.isEmpty
      let shape = RoundedRectangle(cornerRadius: 11, style: .continuous)
      Image(systemName: searching ? "magnifyingglass" : "doc.on.clipboard")
        .font(.system(size: 21, weight: .medium))
        .foregroundStyle(Color.accentColor)
        .frame(width: 44, height: 44)
        .background(Color.accentColor.opacity(0.09), in: shape)
        .overlay(shape.strokeBorder(Color.accentColor.opacity(0.18)))
        .background(shape.fill(Color.accentColor.opacity(0.08)).rotationEffect(.degrees(-10)))
        .padding(.bottom, 6)
        .accessibilityHidden(true)

      if searching {
        Text("No matches", tableName: "Timeline")
          .font(.headline)
        Text("Try a different search or check the search mode.", tableName: "Timeline")
          .foregroundStyle(.secondary)
        Button {
          query = ""
        } label: {
          Text("Clear search", tableName: "Timeline")
        }
        .buttonStyle(.link)
        .padding(.top, 3)
      } else if hasEarlierCopies {
        Text("No recent copies", tableName: "Timeline")
          .font(.headline)
        Text("You can still browse earlier dates.", tableName: "Timeline")
          .foregroundStyle(.secondary)
      } else if !captureConsent || paused || types.isEmpty {
        Text("History is paused", tableName: "Timeline")
          .font(.headline)
        Text("Resume saving copies in Settings.", tableName: "Timeline")
          .foregroundStyle(.secondary)
      } else {
        Text("No copies yet", tableName: "Timeline")
          .font(.headline)
        Text("Copy text, an image or a file to get started.", tableName: "Timeline")
          .foregroundStyle(.secondary)
      }
    }
    .font(.callout)
    .multilineTextAlignment(.center)
    .padding(.horizontal, 18)
    .padding(.vertical, 26)
    .frame(maxWidth: .infinity)
  }
}
