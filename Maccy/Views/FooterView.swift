import Defaults
import SwiftUI

struct FooterView: View {
  @Bindable var footer: Footer

  @Environment(AppState.self) private var appState
  @Environment(ModifierFlags.self) private var modifierFlags
  @Default(.showFooter) private var showFooter

  private var clearAllModifiersPressed: Bool {
    let clearModifiers = footer.items[0].shortcuts.first?.modifierFlags ?? []
    let clearAllModifiers = footer.items[1].shortcuts.first?.modifierFlags ?? []
    return !modifierFlags.flags.isEmpty
      && !modifierFlags.flags.isSubset(of: clearModifiers)
      && modifierFlags.flags.isSubset(of: clearAllModifiers)
  }

  var body: some View {
    let clearAll = clearAllModifiersPressed
    VStack(spacing: 0) {
      Divider()
        .padding(.horizontal, Popup.horizontalSeparatorPadding)
        .opacity(0.8)

      HStack(spacing: 3) {
        // Keep both dialogs attached so keyboard commands can still present
        // them after the user releases Shift or hides the toolbar.
        ZStack {
          FooterItemView(item: footer.items[0])
            .invisible(clearAll)
            .allowsHitTesting(!clearAll)
          FooterItemView(item: footer.items[1])
            .invisible(!clearAll)
            .allowsHitTesting(clearAll)
        }
        .onChange(of: clearAll, initial: true) {
          let visible = footer.items[clearAll ? 1 : 0]
          let hidden = footer.items[clearAll ? 0 : 1]
          visible.isVisible = true
          hidden.isVisible = false
          if footer.selectedItem == hidden {
            appState.navigator.select(footerItem: visible)
          }
        }

        Spacer(minLength: 0)
        ForEach(footer.items.dropFirst(2)) { item in
          if item.title == "quit" {
            Divider().frame(height: 14)
          }
          FooterItemView(item: item)
        }
      }
      .padding(.vertical, 7)
    }
    .invisible(!showFooter)
    .allowsHitTesting(showFooter)
    .frame(height: showFooter ? nil : 0)
    .readHeight(appState, into: \.popup.footerHeight)
  }
}
