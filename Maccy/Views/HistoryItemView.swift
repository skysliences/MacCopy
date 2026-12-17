import Defaults
import SwiftUI

struct HistoryItemView: View {
  @Bindable var item: HistoryItemDecorator
  var previous: HistoryItemDecorator?
  var next: HistoryItemDecorator?
  var index: Int

  private var selectionAppearance: SelectionAppearance {
    let previousSelected = previous?.isSelected ?? false
    let nextSelected = next?.isSelected ?? false
    switch (previousSelected, nextSelected) {
    case (true, false):
      return .topConnection
    case (false, true):
      return .bottomConnection
    case (true, true):
      return .topBottomConnection
    default:
      return .none
    }
  }

  @Default(.showHexColorSwatch) private var showHexColorSwatch
  @Default(.showApplicationIcons) private var showApplicationIcons
  @Environment(AppState.self) private var appState

  private var colorSwatchImage: NSImage? {
    guard showHexColorSwatch, item.thumbnailImage == nil else { return nil }
    return ColorImage.from(item.title)
  }

  private func contentKind(swatch: NSImage?) -> HistoryContentKind {
    if item.thumbnailImage != nil || item.hasImage { return .image }
    if swatch != nil { return .color }
    if item.hasFileURLs { return .file }
    let prefix = item.title.prefix(8).lowercased()
    if prefix.hasPrefix("https://") || prefix.hasPrefix("http://") || prefix.hasPrefix("www.") {
      return .link
    }
    return .text
  }

  private func performSelect() {
    if NSEvent.modifierFlags.contains(.command) && appState.multiSelectionEnabled {
      appState.navigator.addToSelection(item: item)
    } else {
      let flags = NSEvent.ModifierFlags.currentModifierFlags
      Task {
        appState.history.select(item, flags: flags)
      }
    }
  }

  var body: some View {
    let swatch = colorSwatchImage
    let kind = contentKind(swatch: swatch)
    ListItemView(
      id: item.id,
      selectionId: item.id,
      appIcon: showApplicationIcons ? item.applicationImage : nil,
      image: item.thumbnailImage,
      accessoryImage: swatch,
      attributedTitle: item.attributedTitle,
      shortcuts: item.shortcuts,
      isSelected: item.isSelected,
      selectionIndex: item.multiSelectionIndex,
      selectionAppearance: selectionAppearance,
      accessibilityLabel: item.accessibilityLabel,
      historyDate: item.item.lastCopiedAt,
      kind: kind
    ) {
      if kind == .image && item.title.isEmpty {
        Text("Image", tableName: "Timeline")
      } else {
        Text(verbatim: item.title)
      }
    }
    .accessibilityIdentifier("copy-history-item")
    .buttonAction(performSelect)
    .onAppear {
      item.ensureThumbnailImage()
    }
    .accessibilityAction(named: Text(item.isPinned ? "history_item_unpin_action" : "history_item_pin_action")) {
      appState.history.togglePin(item)
    }
    .accessibilityAction(named: Text("history_item_delete_action")) {
      appState.history.delete(item)
    }
  }
}

enum HistoryContentKind {
  case text, link, file, image, color

  var symbol: String {
    switch self {
    case .text: "text.alignleft"
    case .link: "link"
    case .file: "doc.fill"
    case .image: "photo"
    case .color: "paintpalette"
    }
  }

  var tint: Color {
    switch self {
    case .text: .accentColor
    case .link: .teal
    case .file: .orange
    case .image: .purple
    case .color: .secondary
    }
  }
}

struct HistoryTypeIcon: View {
  let kind: HistoryContentKind
  let swatch: NSImage?

  var body: some View {
    let shape = RoundedRectangle(cornerRadius: 7, style: .continuous)
    ZStack {
      shape.fill(kind.tint.gradient.opacity(0.12))
      shape.strokeBorder(kind.tint.opacity(0.16), lineWidth: 0.7)
      if kind == .color, let swatch {
        Image(nsImage: swatch)
          .resizable()
          .frame(width: 16, height: 16)
          .clipShape(RoundedRectangle(cornerRadius: 4))
          .overlay(RoundedRectangle(cornerRadius: 4).strokeBorder(.primary.opacity(0.18), lineWidth: 0.7))
      } else {
        Image(systemName: kind.symbol)
          .font(.system(size: 12, weight: .semibold))
          .foregroundStyle(kind.tint)
      }
    }
    .frame(width: 25, height: 25)
    .accessibilityHidden(true)
  }
}
