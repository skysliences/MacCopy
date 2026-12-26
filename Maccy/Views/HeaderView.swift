import Defaults
import SwiftUI

struct HeaderView: View {
  @State private var appState = AppState.shared
  @Default(.showTitle) private var showTitle

  let controller: SlideoutController
  @FocusState.Binding var searchFocused: Bool

  var body: some View {
    VStack(spacing: 0) {
      HStack(spacing: 6) {
        if showTitle {
          Image(nsImage: MochiClipBrand.icon)
            .resizable()
            .interpolation(.high)
            .frame(width: 32, height: 32)
            .accessibilityHidden(true)
          Text(verbatim: MochiClipBrand.displayName)
            .font(.system(size: 17, weight: .bold, design: .rounded))
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .accessibilityAddTraits(.isHeader)
          Spacer(minLength: 0)
        }

        CaptureStatusButton()
        if showTitle {
          Divider()
            .frame(height: 14)
            .padding(.horizontal, 3)
        } else {
          Spacer(minLength: 0)
        }
        storageButton
        previewButton
      }
      .frame(height: 32)
      .padding(.horizontal, 2)
      .padding(.bottom, 9)

      ListHeaderView(
        searchFocused: $searchFocused,
        searchQuery: $appState.history.searchQuery
      )
    }
    .padding(.top, 10)
    .padding(.horizontal, Popup.horizontalPadding + 5)
    .readHeight(appState, into: \.popup.headerHeight)
  }

  private var storageButton: some View {
    let storage = Storage.shared
    return Button {
      appState.openPreferences(privacy: true)
    } label: {
      Image(systemName: storage.cloudEnabled ? "icloud" : "internaldrive")
        .font(.system(size: 15, weight: .medium))
        .frame(width: 28, height: 27)
        .contentShape(Rectangle())
    }
    .buttonStyle(HeaderButtonStyle())
    .accessibilityIdentifier("history-storage-status")
    .accessibilityLabel(Text(verbatim: storage.cloudStatus))
    .accessibilityHint(Text("Open Privacy settings", tableName: "Timeline"))
    .help(Text(verbatim: storage.cloudStatus))
    .excludeFromWindowMovableByBackground()
  }

  private var previewButton: some View {
    let open = controller.state.isOpen
    return ToolbarButton {
      controller.togglePreview()
    } label: {
      Image(systemName: controller.placement == .right ? "sidebar.right" : "sidebar.left")
        .font(.system(size: 14, weight: .medium))
        .foregroundStyle(open ? Color.accentColor : .secondary)
        .frame(width: 28, height: 27)
        .background(Color.accentColor.opacity(open ? 0.12 : 0), in: RoundedRectangle(cornerRadius: 7))
        .contentShape(Rectangle())
    }
    .shortcutKeyHelp(
      name: .togglePreview,
      key: open ? "ClosePreview" : "OpenPreview",
      tableName: "PreviewItemView",
      replacementKey: "previewKey"
    )
    .accessibilityLabel(Text(open ? "Hide preview" : "Show preview", tableName: "Timeline"))
    .accessibilityIdentifier("toggle-preview")
  }
}

private struct CaptureStatusButton: View {
  @Environment(AppState.self) private var appState
  @Default(.captureConsent) private var consent
  @Default(.privacySetupComplete) private var setupComplete
  @Default(.enabledPasteboardTypes) private var types
  @Default(.ignoreEvents) private var paused
  @Default(.ignoreOnlyNextEvent) private var skipNext

  private var canRecord: Bool { setupComplete && consent && !types.isEmpty }
  private var active: Bool { canRecord && !paused && !skipNext }

  private var actionLabel: Text {
    guard canRecord else { return Text("Open Privacy settings", tableName: "Timeline") }
    return Text(active ? "Pause clipboard history" : "Resume clipboard history", tableName: "Timeline")
  }

  var body: some View {
    let tint = active ? Color.green : .orange
    Button {
      guard canRecord else {
        appState.openPreferences(privacy: true)
        return
      }
      let shouldPause = active
      skipNext = false
      paused = shouldPause
    } label: {
      HStack(spacing: 6) {
        if active {
          Circle()
            .fill(tint)
            .frame(width: 6, height: 6)
            .padding(2)
            .background(tint.opacity(0.16), in: Circle())
        } else {
          Image(systemName: canRecord ? "pause.fill" : "lock.fill")
            .font(.system(size: 9))
            .foregroundStyle(tint)
        }
        Text(active ? "Recording" : "Paused", tableName: "Timeline")
          .font(.system(size: 11, weight: .semibold, design: .rounded))
          .lineLimit(1)
      }
      .padding(.horizontal, 9)
      .frame(height: 23)
      .background(tint.opacity(0.1), in: Capsule())
      .overlay(Capsule().strokeBorder(tint.opacity(0.2), lineWidth: 0.7))
      .contentShape(Capsule())
    }
    .buttonStyle(.plain)
    .fixedSize()
    .help(actionLabel)
    .accessibilityHint(actionLabel)
    .accessibilityIdentifier("history-recording-status")
    .excludeFromWindowMovableByBackground()
  }
}

private struct HeaderButtonStyle: ButtonStyle {
  @State private var hovered = false

  func makeBody(configuration: Configuration) -> some View {
    configuration.label
      .foregroundStyle(hovered ? Color.accentColor : .secondary)
      .background(
        Color.accentColor.opacity(configuration.isPressed ? 0.18 : (hovered ? 0.09 : 0)),
        in: RoundedRectangle(cornerRadius: 7)
      )
      .onHover { hovered = $0 }
  }
}
