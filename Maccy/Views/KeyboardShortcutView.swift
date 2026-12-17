import SwiftUI

struct KeyboardShortcutView: View {
  var shortcut: KeyShortcut?
  var isSelected = false

  var body: some View {
    if let label = shortcut?.description, !label.isEmpty {
      ShortcutKeycap(label: label, isSelected: isSelected)
    }
  }
}

struct ShortcutKeycap: View {
  let label: String
  var isSelected = false

  var body: some View {
    let tint = isSelected ? Color.accentColor : .secondary
    let shape = RoundedRectangle(cornerRadius: 5, style: .continuous)
    Text(verbatim: label)
      .font(.system(size: 11, weight: .medium, design: .rounded))
      .monospacedDigit()
      .lineLimit(1)
      .foregroundStyle(tint)
      .padding(.horizontal, 5)
      .frame(minWidth: 32, minHeight: 19)
      .background(tint.opacity(isSelected ? 0.1 : 0.065), in: shape)
      .overlay(shape.strokeBorder(tint.opacity(isSelected ? 0.23 : 0.15), lineWidth: 0.7))
      .fixedSize()
  }
}

#Preview {
  List {
    KeyboardShortcutView(shortcut: KeyShortcut(key: .a, modifierFlags: [.command]))
    KeyboardShortcutView(shortcut: KeyShortcut(key: .w))
    KeyboardShortcutView(shortcut: KeyShortcut(key: .one, modifierFlags: [.command]))
    KeyboardShortcutView(shortcut: KeyShortcut(key: .two, modifierFlags: [.command]))
    KeyboardShortcutView()

    KeyboardShortcutView(shortcut: KeyShortcut(key: .delete, modifierFlags: [.command, .option, .control, .shift]))
    KeyboardShortcutView(shortcut: KeyShortcut(key: .c, modifierFlags: [.command, .option]))
  }
}
