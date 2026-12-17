import Defaults
import SwiftUI

enum SelectionAppearance {
  case none
  case topConnection
  case bottomConnection
  case topBottomConnection

  func rect(cornerRadius: CGFloat) -> some Shape {
    var cornerRadii = RectangleCornerRadii()
    switch self {
    case .none:
      cornerRadii.topLeading = cornerRadius
      cornerRadii.topTrailing = cornerRadius
      cornerRadii.bottomLeading = cornerRadius
      cornerRadii.bottomTrailing = cornerRadius
    case .topConnection:
      cornerRadii.bottomLeading = cornerRadius
      cornerRadii.bottomTrailing = cornerRadius
    case .bottomConnection:
      cornerRadii.topLeading = cornerRadius
      cornerRadii.topTrailing = cornerRadius
    case .topBottomConnection:
      break
    }
    return .rect(cornerRadii: cornerRadii)
  }
}

struct ListItemView<Title: View, ID: Hashable>: View {
  var id: ID
  var selectionId: UUID
  var appIcon: ApplicationImage?
  var image: NSImage?
  var accessoryImage: NSImage?
  var attributedTitle: AttributedString?
  var shortcuts: [KeyShortcut]
  var isSelected: Bool
  var selectionIndex: Int?
  var help: LocalizedStringKey?
  var selectionAppearance: SelectionAppearance = .none
  // Complete description used when the row's visual content is hidden from accessibility.
  var accessibilityLabel: String = ""
  var historyDate: Date?
  var kind: HistoryContentKind?
  @ViewBuilder var title: () -> Title

  @Default(.showApplicationIcons) private var showIcons
  @Environment(\.colorScheme) private var colorScheme
  @Environment(\.colorSchemeContrast) private var contrast
  @Environment(ModifierFlags.self) private var modifierFlags

  // Use the same selection number for the visible badge and accessibility value.
  private var displaySelectionIndex: String? {
    selectionIndex.map { "\($0 + 1)" }
  }

  private var isHistory: Bool { historyDate != nil }

  private var spokenValue: Text {
    if let displaySelectionIndex { return Text(displaySelectionIndex) }
    if let historyDate { return Text(historyDate, format: .dateTime.hour().minute()) }
    return Text("")
  }

  var body: some View {
    HStack(spacing: 10) {
      leadingIcon
      content
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityHidden(true)
      trailingDetails
        .fixedSize()
        .accessibilityHidden(true)
    }
    .padding(.horizontal, 10)
    .frame(maxWidth: .infinity, minHeight: isHistory ? Popup.itemHeight : 28, alignment: .leading)
    .id(id)
    .foregroundStyle(isSelected && !isHistory ? Color.white : .primary)
    .background { rowBackground }
    .contentShape(Rectangle())
    .accessibilityElement(children: .ignore)
    .accessibilityLabel(Text(accessibilityLabel))
    .accessibilityAddTraits(isSelected ? .isSelected : [])
    .accessibilityValue(spokenValue)
    .hoverSelectionId(selectionId)
    .help(help ?? "")
  }

  @ViewBuilder
  private var rowBackground: some View {
    let shape = selectionAppearance.rect(cornerRadius: max(Popup.cornerRadius, 9))
    if isSelected && isHistory {
      shape.fill(Color.accentColor.opacity(colorScheme == .dark ? 0.22 : 0.10))
      if case .none = selectionAppearance {
        shape.stroke(Color.accentColor.opacity(contrast == .increased ? 0.7 : 0.22), lineWidth: 1)
      }
      Capsule()
        .fill(Color.accentColor)
        .frame(width: 3, height: 18)
        .frame(maxWidth: .infinity, alignment: .leading)
    } else {
      // A nonzero background allows macOS 26 to track row hovers.
      shape.fill(isSelected ? Color.accentColor.opacity(0.85) : .white.opacity(0.001))
    }
  }

  @ViewBuilder
  private var leadingIcon: some View {
    if let kind {
      HistoryTypeIcon(kind: kind, swatch: accessoryImage)
        .overlay(alignment: .bottomTrailing) {
          if showIcons, let appIcon {
            AppImageView(appImage: appIcon, size: CGSize(width: 15, height: 15))
              .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 4))
              .offset(x: 4, y: 3)
          }
        }
    } else {
      if showIcons, let appIcon {
        AppImageView(appImage: appIcon, size: CGSize(width: 16, height: 16))
      }
      if let accessoryImage { Image(nsImage: accessoryImage) }
    }
  }

  @ViewBuilder
  private var content: some View {
    if let image {
      HStack(spacing: 8) {
        Image(nsImage: image)
          .resizable()
          .scaledToFit()
          .frame(maxWidth: attributedTitle == nil ? image.size.width : 52, maxHeight: image.size.height,
                 alignment: .leading)
          .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))
        if let attributedTitle {
          ListItemTitleView(attributedTitle: attributedTitle, title: title)
        }
      }
      .padding(.vertical, 5)
    } else {
      ListItemTitleView(attributedTitle: attributedTitle, title: title)
    }
  }

  private var trailingDetails: some View {
    HStack(spacing: 10) {
      if let displaySelectionIndex {
        Text(displaySelectionIndex)
          .font(.caption.weight(.semibold))
          .frame(minWidth: 11, minHeight: 11)
          .padding(3)
          .background(Color.accentColor, in: Capsule())
          .foregroundStyle(.white)
      }
      if let historyDate {
        Text(historyDate, format: .dateTime.hour().minute())
          .font(.system(size: 11))
          .monospacedDigit()
          .foregroundStyle(.secondary)
      }
      if let shortcut = shortcuts.first(where: { $0.isVisible(shortcuts, modifierFlags.flags) }) {
        KeyboardShortcutView(shortcut: shortcut, isSelected: isSelected && isHistory)
      } else if isHistory {
        // Keep the time column aligned after the last numbered shortcut.
        Color.clear.frame(width: 32, height: 1)
      }
    }
  }
}
