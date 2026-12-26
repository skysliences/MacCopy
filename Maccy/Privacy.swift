import Defaults
import SwiftUI

enum PrivacyLinks {
  static var policyURL: URL? {
    guard let address = Bundle.main.object(forInfoDictionaryKey: "PrivacyPolicyURL") as? String,
          let url = URL(string: address), url.scheme == "https", url.host != nil else { return nil }
    return url
  }

  static func openResource(_ name: String, extension fileExtension: String) {
    if let url = Bundle.main.url(forResource: name, withExtension: fileExtension) {
      NSWorkspace.shared.open(url)
    }
  }
}

private struct PolicyLinks: View {
  var body: some View {
    HStack(spacing: 16) {
      if let url = PrivacyLinks.policyURL {
        Link(destination: url) { Text("Policy", tableName: "Privacy") }
      }
      Button {
        PrivacyLinks.openResource("PrivacyPolicy", extension: "html")
      } label: { Text("Offline", tableName: "Privacy") }
    }
    .buttonStyle(.link)
    .font(.callout)
  }
}

private struct AccessChoice: View {
  let symbol: String
  let title: LocalizedStringKey
  let detail: LocalizedStringKey
  @Binding var isOn: Bool

  var body: some View {
    HStack(alignment: .top, spacing: 13) {
      Image(systemName: symbol)
        .font(.system(size: 17, weight: .medium))
        .foregroundStyle(Color.accentColor)
        .frame(width: 34, height: 34)
        .background(Color.accentColor.opacity(0.1), in: RoundedRectangle(cornerRadius: 10))
        .accessibilityHidden(true)

      VStack(alignment: .leading, spacing: 5) {
        HStack {
          Text(title, tableName: "Privacy").font(.headline).accessibilityHidden(true)
          Spacer()
          Toggle(isOn: $isOn) { Text(title, tableName: "Privacy") }
            .labelsHidden()
            .toggleStyle(.switch)
            .controlSize(.small)
        }
        Text(detail, tableName: "Privacy")
          .font(.callout)
          .foregroundStyle(.secondary)
          .fixedSize(horizontal: false, vertical: true)
      }
      .frame(maxWidth: .infinity, alignment: .leading)
    }
  }
}

private enum PrivacyCopy {
  #if MACCOPY_LOCAL
  static let welcome = Text("WelcomeLocal", tableName: "Privacy")
  static let warning = Text("WarningLocal", tableName: "Privacy")
  static let deleteHelp = Text("DeleteHelpLocal", tableName: "Privacy")
  #else
  static let welcome = Text("Welcome", tableName: "Privacy")
  static let warning = Text("Warning", tableName: "Privacy")
  static let deleteHelp = Text("DeleteHelp", tableName: "Privacy")
  #endif
}

#if MACCOPY_LOCAL
private struct LocalStorageNotice: View {
  var body: some View {
    HStack(spacing: 13) {
      Image(systemName: "internaldrive")
        .foregroundStyle(Color.accentColor)
        .frame(width: 34, height: 34)
        .background(Color.accentColor.opacity(0.1), in: RoundedRectangle(cornerRadius: 10))
        .accessibilityHidden(true)
      Text("CloudLocal", tableName: "StorageSettings")
        .font(.callout)
        .foregroundStyle(.secondary)
        .fixedSize(horizontal: false, vertical: true)
    }
    .frame(maxWidth: .infinity, alignment: .leading)
  }
}
#endif

struct PrivacyWelcome: View {
  @State private var capture = false
  #if MACCOPY_LOCAL
  private let sync = false
  @Default(.automaticUpdateChecks) private var automaticUpdateChecks
  #else
  @State private var sync = false
  #endif
  let finish: (Bool, Bool) -> Void

  var body: some View {
    VStack(alignment: .leading, spacing: 19) {
      HStack(spacing: 13) {
        Image(nsImage: MochiClipBrand.icon)
          .resizable().frame(width: 68, height: 68)
          .accessibilityHidden(true)
        VStack(alignment: .leading, spacing: 3) {
          Text(verbatim: MochiClipBrand.displayName)
            .font(.system(size: 25, weight: .bold, design: .rounded))
          PrivacyCopy.welcome.foregroundStyle(.secondary)
        }
      }
      VStack(spacing: 16) {
        AccessChoice(symbol: "doc.on.clipboard", title: "Capture", detail: "CaptureDetail", isOn: $capture)
        Divider()
        #if MACCOPY_LOCAL
        LocalStorageNotice()
        Divider()
        AccessChoice(symbol: "arrow.down.circle", title: "AutomaticUpdates", detail: "UpdateDetail",
                     isOn: $automaticUpdateChecks)
        #else
        AccessChoice(symbol: "icloud", title: "Sync", detail: "SyncDetail", isOn: $sync)
        #endif
      }
      .padding(18)
      .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
      .overlay(RoundedRectangle(cornerRadius: 16).stroke(.quaternary))
      PrivacyCopy.warning.font(.callout)
        .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
      HStack {
        PolicyLinks()
        Spacer()
        Button { finish(capture, sync) } label: {
          Text("Continue", tableName: "Privacy").frame(minWidth: 70)
        }
        .buttonStyle(.borderedProminent)
        .controlSize(.large)
        .keyboardShortcut(.defaultAction)
        .accessibilityIdentifier("privacy-continue")
      }
    }
    .padding(28)
    .frame(width: 500)
    .fixedSize(horizontal: false, vertical: true)
    .background(LinearGradient(colors: [Color.accentColor.opacity(0.12), .clear],
                               startPoint: .topLeading, endPoint: .bottom))
    .background(Color(nsColor: .windowBackgroundColor))
  }
}

struct PrivacySettingsPane: View {
  @Default(.captureConsent) private var capture
  #if !MACCOPY_LOCAL
  @Default(.cloudSyncConsent) private var sync
  @State private var confirmChange = false
  @State private var proposedSync = false
  #endif

  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      AccessChoice(symbol: "doc.on.clipboard", title: "Capture", detail: "CaptureDetail",
                   isOn: Binding(get: { capture }, set: { value in
                     capture = value
                     Defaults[.ignoreOnlyNextEvent] = false
                     Defaults[.ignoreEvents] = false
                   }))
      Divider()
      #if MACCOPY_LOCAL
      LocalStorageNotice()
      #else
      AccessChoice(symbol: "icloud", title: "Sync", detail: "SyncDetail",
                   isOn: Binding(get: { sync }, set: { value in
                     proposedSync = value
                     confirmChange = true
                   }))
      Text(verbatim: Storage.shared.cloudStatus)
        .font(.callout.weight(.medium))
        .foregroundStyle(.secondary)
        .padding(.leading, 47)
      #endif
      Divider()
      PrivacyCopy.warning.fixedSize(horizontal: false, vertical: true)
      PrivacyCopy.deleteHelp.fixedSize(horizontal: false, vertical: true)
      PolicyLinks()
      HStack {
        Link(destination: URL(string: "mailto:skykyrens@gmail.com")!) {
          Text(verbatim: "skykyrens@gmail.com")
        }
        Spacer()
        Button { PrivacyLinks.openResource("ThirdPartyNotices", extension: "txt") } label: {
          Text("Notices", tableName: "Privacy")
        }
        .buttonStyle(.link)
      }
    }
    .padding(24)
    .frame(width: 502)
    .background(Color(nsColor: .windowBackgroundColor))
    #if !MACCOPY_LOCAL
    .alert(Text("ChangeSync", tableName: "Privacy"), isPresented: $confirmChange) {
      Button { AppState.shared.appDelegate?.applySyncChange(enabled: proposedSync) } label: {
        Text("SaveQuit", tableName: "Privacy")
      }
      Button(role: .cancel) {} label: { Text("Cancel", tableName: "StorageSettings") }
    } message: {
      if proposedSync {
        Text("Enabling", tableName: "Privacy")
      } else {
        Text("Disabling", tableName: "Privacy")
      }
    }
    #endif
  }
}
