import SwiftUI

struct SearchFieldView: View {
  var placeholder: LocalizedStringKey
  @Binding var query: String
  var isFocused = false

  @Environment(AppState.self) private var appState
  @Environment(\.colorScheme) private var colorScheme
  @Environment(\.colorSchemeContrast) private var contrast

  var body: some View {
    let shape = RoundedRectangle(cornerRadius: Popup.cornerRadius, style: .continuous)
    let border = isFocused ? Color.accentColor : .secondary
    HStack(spacing: 8) {
      Image(systemName: "magnifyingglass")
        .font(.system(size: 14, weight: .medium))
        .foregroundStyle(border)
        .accessibilityHidden(true)

      TextField(placeholder, text: $query)
        .disableAutocorrection(true)
        .lineLimit(1)
        .textFieldStyle(.plain)
        .font(.system(size: 13))
        .frame(maxWidth: .infinity)
        .onSubmit {
          appState.select(flags: .currentModifierFlags)
        }

      if !query.isEmpty {
        Button {
          query = ""
        } label: {
          Image(systemName: "xmark.circle.fill")
            .font(.system(size: 14))
            .frame(width: 20, height: 24)
            .foregroundStyle(.secondary)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text("search_clear_accessibility_label"))
      }
    }
    .padding(.horizontal, 11)
    .frame(height: 36)
    .background(.white.opacity(colorScheme == .dark ? 0.055 : 0.82), in: shape)
    .overlay(shape.strokeBorder(border.opacity(contrast == .increased ? 0.9 : (isFocused ? 0.42 : 0.24))))
    .shadow(color: Color.accentColor.opacity(isFocused ? 0.06 : 0), radius: 4, y: 2)
    .excludeFromWindowMovableByBackground()
  }
}

#Preview {
  List {
    SearchFieldView(placeholder: "search_placeholder", query: .constant(""))
    SearchFieldView(placeholder: "search_placeholder", query: .constant("search"), isFocused: true)
  }
  .frame(width: 300)
  .environment(AppState.shared)
  .environment(\.locale, .init(identifier: "en"))
}
