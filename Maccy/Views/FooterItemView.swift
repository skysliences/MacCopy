import SwiftUI

struct FooterItemView: View {
  @Bindable var item: FooterItem
  @Environment(AppState.self) private var appState

  private var symbol: String {
    switch item.title {
    case "clear": "trash"
    case "clear_all": "trash.fill"
    case "preferences": "gearshape"
    case "about": "info.circle"
    default: "power"
    }
  }

  private var shortcut: String? {
    guard let shortcut = item.shortcuts.first else { return nil }
    if item.confirmation != nil { return shortcut.modifierFlags.description + "⌫" }
    return shortcut.description
  }

  private var label: Text {
    if item.title == "preferences" {
      return Text("Settings", tableName: "Timeline")
    }
    return Text(LocalizedStringKey(item.title))
  }

  private var tooltip: Text {
    let description = item.help.map { Text($0) } ?? label
    guard let shortcut else { return description }
    return Text("\(description)  \(shortcut)")
  }

  var body: some View {
    let tint: Color = item.confirmation != nil ? .red : .accentColor
    ConfirmationView(item: item) {
      ViewThatFits(in: .horizontal) {
        if let shortcut, !shortcut.isEmpty {
          actionLabel(withTitle: true, keys: shortcut)
        }
        actionLabel(withTitle: true)
        actionLabel(withTitle: false)
      }
      .frame(minWidth: 28, minHeight: 28)
      .foregroundStyle(item.isSelected ? tint : .secondary)
      .background(
        item.isSelected ? tint.opacity(0.12) : .white.opacity(0.001),
        in: RoundedRectangle(cornerRadius: 8, style: .continuous)
      )
      .contentShape(Rectangle())
      .accessibilityElement(children: .ignore)
      .accessibilityLabel(Text(LocalizedStringKey(item.title)))
      .accessibilityAddTraits(item.isSelected ? .isSelected : [])
      .hoverSelectionId(item.id)
      .help(tooltip)
    }
    .onHover { hovering in
      if hovering && appState.preview.state.isOpen {
        appState.preview.togglePreview()
      }
    }
    .excludeFromWindowMovableByBackground()
  }

  private func actionLabel(withTitle: Bool, keys: String? = nil) -> some View {
    HStack(spacing: 5) {
      Image(systemName: symbol)
        .font(.system(size: 12, weight: .medium))
      if withTitle {
        label
          .font(.system(size: 12, weight: .medium))
      }
      if let keys {
        ShortcutKeycap(label: keys, isSelected: item.isSelected)
      }
    }
    .lineLimit(1)
    .padding(.horizontal, 7)
    .fixedSize()
  }
}
