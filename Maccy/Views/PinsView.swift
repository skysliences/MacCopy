import SwiftUI
import UniformTypeIdentifiers

private enum PinReorderDrag {
  static let contentType = UTType(exportedAs: "io.github.skysliences.mochiclip.pin-reorder")
}

struct PinsView: View {
  @Environment(AppState.self) private var appState

  var items: [HistoryItemDecorator]
  @State private var draggedItems: [HistoryItemDecorator] = []

  private var isDragAndDropEnabled: Bool {
    appState.history.searchQuery.isEmpty
  }

  var body: some View {
    VStack(spacing: 0) {
      TimelineHeading(date: nil)
      // Leave space for the dated history, even with a large collection of pins.
      if items.count > 4 {
        ScrollViewReader { proxy in
          ScrollView {
            rows
          }
          .frame(height: 4 * Popup.itemHeight)
          .onChange(of: appState.navigator.leadSelection, initial: true) { _, selection in
            guard let selection, appState.navigator.isKeyboardNavigating,
                  items.contains(where: { $0.id == selection }) else { return }
            proxy.scrollTo(selection)
          }
        }
      } else {
        rows
      }
    }
    .excludeFromWindowMovableByBackground()
  }

  private var rows: some View {
    LazyVStack(spacing: 0) {
      if isDragAndDropEnabled {
        MultipleSelectionListView(items: items) { prev, item, next, index in
          HistoryItemView(
            item: item,
            previous: prev,
            next: next,
            index: index
          )
          .draggableItem(item)
        }
        .draggableContainer(
          items: items,
          contentType: PinReorderDrag.contentType,
          dragPreview: { draggedItems in
            MultipleSelectionListView(items: draggedItems) { prev, item, next, index in
              HistoryItemView(
                item: item,
                previous: prev,
                next: next,
                index: index
              )
            }
            .background(.regularMaterial)
            .clipShape(SelectionAppearance.none.rect(cornerRadius: Popup.cornerRadius))
          },
          selection: Binding(
            get: { appState.navigator.selection },
            set: { appState.navigator.selection = $0 }
          ),
          draggedItems: $draggedItems,
          moveAction: { source, destination in
            withAnimation(.default.speed(2)) {
              move(from: source, to: destination)
            }
          }
        )
      } else {
        MultipleSelectionListView(items: items) { prev, item, next, index in
          HistoryItemView(
            item: item,
            previous: prev,
            next: next,
            index: index
          )
        }
      }
    }
  }

  func move(from source: IndexSet, to destination: Int) {
    appState.history.movePin(from: source, to: destination)
  }
}
