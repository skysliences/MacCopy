import Defaults
import SwiftUI

struct ListHeaderView: View {
  @FocusState.Binding var searchFocused: Bool
  @Binding var searchQuery: String

  @Environment(AppState.self) private var appState
  @Environment(\.scenePhase) private var scenePhase
  @Default(.showSearch) private var showSearch
  @Default(.searchVisibility) private var visibility

  var body: some View {
    let visible = showSearch && (visibility == .always || !searchQuery.isEmpty)
    SearchFieldView(placeholder: "search_placeholder", query: $searchQuery, isFocused: searchFocused)
      .focused($searchFocused)
      .onChange(of: scenePhase) {
        if scenePhase == .background && !searchQuery.isEmpty {
          searchQuery = ""
        }
      }
      .onChange(of: visible) {
        appState.popup.needsResize = true
      }
      // The field must remain the first responder for type-to-search. Move
      // its insertion cursor out of the panel when the search bar is hidden.
      .offset(y: visible ? 0 : -100)
      .invisible(!visible)
      .allowsHitTesting(visible)
      .frame(height: visible ? 36 : 0)
      .padding(.bottom, visible ? 5 : 0)
  }
}
