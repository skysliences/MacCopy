import SwiftUI
import Defaults
import Settings

struct StorageSettingsPane: View {
  @Default(.enabledPasteboardTypes) private var enabledTypes

  private func selection(_ type: StorageType) -> Binding<Bool> {
    Binding(
      get: { enabledTypes.isSuperset(of: type.types) },
      set: { enabled in
        if enabled {
          enabledTypes.formUnion(type.types)
        } else {
          enabledTypes.subtract(type.types)
        }
      }
    )
  }

  @Default(.size) private var size
  @Default(.sortBy) private var sortBy

  @State private var storageSize = Storage.shared.size
  @State private var proposedLimit = Defaults[.size]
  @State private var confirmingReduction = false

  private static let sizeFormatter: NumberFormatter = {
    let formatter = NumberFormatter()
    formatter.allowsFloats = false
    formatter.minimum = NSNumber(value: Defaults.Keys.dailyLimits.lowerBound)
    formatter.maximum = NSNumber(value: Defaults.Keys.dailyLimits.upperBound)
    return formatter
  }()

  private var dailyLimitLabel: Text {
    Text("Daily limit", tableName: "StorageSettings")
  }

  var body: some View {
    Settings.Container(contentWidth: 450) {
      Settings.Section(
        bottomDivider: true,
        label: { Text("Save", tableName: "StorageSettings") }
      ) {
        Toggle(
          isOn: selection(.files),
          label: { Text("Files", tableName: "StorageSettings") }
        )
        Toggle(
          isOn: selection(.images),
          label: { Text("Images", tableName: "StorageSettings") }
        )
        Toggle(
          isOn: selection(.text),
          label: { Text("Text", tableName: "StorageSettings") }
        )
        Text("SaveDescription", tableName: "StorageSettings")
          .controlSize(.small)
          .foregroundStyle(.gray)
      }

      Settings.Section(label: { dailyLimitLabel }) {
        HStack {
          TextField("", value: $proposedLimit, formatter: Self.sizeFormatter)
            .frame(width: 80)
            .accessibilityLabel(dailyLimitLabel)
          Stepper("", value: $proposedLimit, in: Defaults.Keys.dailyLimits)
            .labelsHidden()
            .accessibilityLabel(dailyLimitLabel)
          if proposedLimit != size {
            Button {
              if proposedLimit < size {
                confirmingReduction = true
              } else {
                size = proposedLimit
              }
            } label: {
              Text("Apply", tableName: "StorageSettings")
            }
            .disabled(!Defaults.Keys.dailyLimits.contains(proposedLimit))
            .confirmationDialog(
              Text("Reduce the daily limit?", tableName: "StorageSettings"),
              isPresented: $confirmingReduction,
              titleVisibility: .visible
            ) {
              Button(role: .destructive) {
                size = proposedLimit
              } label: {
                Text("Reduce limit", tableName: "StorageSettings")
              }
              Button(role: .cancel) {
                proposedLimit = size
              } label: {
                Text("Cancel", tableName: "StorageSettings")
              }
            } message: {
              Text("Daily limit warning", tableName: "StorageSettings")
            }
          }
          Text(storageSize)
            .controlSize(.small)
            .foregroundStyle(.gray)
            .help(Text("CurrentSizeTooltip", tableName: "StorageSettings"))
            .onAppear {
              storageSize = Storage.shared.size
            }
        }
        Text("Up to 5,000 items per day, excluding pins.", tableName: "StorageSettings")
          .font(.callout)
          .foregroundStyle(.secondary)
      }

      Settings.Section(label: { Text("SortBy", tableName: "StorageSettings") }) {
        Picker("", selection: $sortBy) {
          ForEach(Sorter.By.allCases) { mode in
            Text(mode.description)
          }
        }
        .labelsHidden()
        .frame(width: 160, alignment: .leading)
        .help(Text("SortByTooltip", tableName: "StorageSettings"))
        .accessibilityLabel(Text("SortBy", tableName: "StorageSettings"))
      }

      Settings.Section(label: { Text(verbatim: "iCloud") }) {
        Text(verbatim: Storage.shared.cloudStatus)
          .fixedSize(horizontal: false, vertical: true)
      }
    }
  }
}

#Preview {
  StorageSettingsPane()
    .environment(\.locale, .init(identifier: "en"))
}
