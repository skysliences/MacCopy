<p align="center"><img src="docs/icon.png" alt="MochiClip" width="112"></p>

# MochiClip

[简体中文](README.zh-CN.md) · [Download for macOS and Windows](https://github.com/skysliences/MacCopy/releases/latest) · [Windows local edition](windows/README.md) · [Support](https://skysliences.github.io/MacCopy/#en) · [Privacy](https://skysliences.github.io/MacCopy/privacy-en.html)

MochiClip keeps a searchable timeline of your clipboard history on macOS and Windows. Press **⇧⌘C** on Mac or **Ctrl+Shift+C** on Windows, type to search, then press **Enter** to copy. MochiClip is an independent fork of [Maccy](https://github.com/p0deje/Maccy).

<p align="center"><img src="docs/timeline.png" width="450" alt="MochiClip timeline with sample entries, date headings and shortcuts"> <img src="docs/compact.png" width="318" alt="Compact dark appearance"></p>

## Find something you copied

- Browse seven local calendar days at a time. Older dates remain available. The default daily cap is 5,000 unpinned entries.
- Search across all locally available dates, including earlier pages, full text, aliases and recognized image text. SQLite FTS5 accelerates substring search. Short queries, regular expressions and fuzzy searches can scan the index.
- On Mac, pin an item with **⌥P**, preview with **⌃Space**, or remove it with **⌥Delete**. **⌘,** opens Settings. Automatic paste requires Accessibility permission. See the [Windows shortcuts](windows/README.md#操作) for PC controls.

## Privacy

Recording starts off. Use the recording indicator to pause or resume, and configure exclusions before copying sensitive material. Passwords without confidentiality markers can be saved. The local search index contains plaintext. Hold **Shift** to reveal **Clear All**, including pins.

The Windows and macOS editions distributed on GitHub keep history on your device. In macOS builds that support private iCloud sync, you can turn it on separately in **Settings → Privacy**. Save, quit and reopen MochiClip to apply changes. Sync includes existing history and deletions. Keep sync on until other devices receive deletions. File references may be unusable on another Mac.

## Check for updates

Automatic update checks are available starting with **v1.0.2**. The [v1.0.1 downloads](https://github.com/skysliences/MacCopy/releases/tag/v1.0.1) predate this feature. If your copy has no update controls, visit [GitHub Releases](https://github.com/skysliences/MacCopy/releases/latest) manually.

After initial setup, the Windows and macOS local editions distributed on GitHub check the [GitHub Releases API](https://api.github.com/repos/skysliences/MacCopy/releases/latest) once a day by default. Use **Settings → General** to turn off automatic checks or check manually. MochiClip only prompts for a newer stable release tagged `vX.Y.Z`. The prompt shows the version number. Choose Later or open that version’s GitHub release page to download it yourself. Automatic checks fail silently. MochiClip never downloads or installs updates in the background. The Mac App Store edition uses the App Store for updates and does not query GitHub.

MochiClip compares versions on your device. GitHub receives the request and your IP address. The check sends no clipboard content, installed MochiClip version, device identifier or settings. See [update check privacy](https://skysliences.github.io/MacCopy/privacy-en.html#updates).

## Build

Building the macOS edition requires macOS 14 or newer. Open `Maccy.xcodeproj` with a recent Xcode and choose the `Maccy` scheme. The project and Swift module keep their upstream names for compatibility. The product is `MochiClip.app`. Swift Package Manager resolves the dependencies.

To sign your build, create the gitignored `Maccy/Signing.local.xcconfig` with your own team and identifier. Use a private CloudKit container named `iCloud.<your bundle identifier>`. A different identifier creates a separate sandbox. See the [sync guide](docs/history-icloud.zh-CN.md) and [release checklist](docs/release.md).

```xcconfig
DEVELOPMENT_TEAM = YOURTEAMID
MACCY_BUNDLE_ID = com.example.MochiClip
```

```sh
xcodebuild -project Maccy.xcodeproj -scheme Maccy -destination 'platform=macOS' -only-testing:MaccyTests -parallel-testing-enabled NO test
```

The test target uses an in-memory store and a private pasteboard. The screenshots above use synthetic data. Regenerate icon assets on macOS with `xcrun swift scripts/render-icon.swift`.

## Automated builds and releases

Push a single `vX.Y.Z` tag to start the [release workflow](https://github.com/skysliences/MacCopy/actions/workflows/release.yml). It tests and builds macOS and Windows in parallel. Once both builds pass verification, it publishes one [GitHub Release](https://github.com/skysliences/MacCopy/releases) with a universal macOS DMG and ZIP, Windows x64 and ARM64 ZIPs, and one `SHA256SUMS.txt` covering all four downloads.

The macOS local edition supports Apple silicon and Intel. Quit the previous version before opening `MochiClip.app`. The renamed app uses the same sandbox as earlier GitHub builds so it can read your local history and settings. This edition does not use iCloud. It uses an ad hoc signature and has no Apple notarization, so macOS may block it from opening. On Windows, extract the ZIP for your processor and run `MochiClip.exe`. The Windows builds are unsigned and require the Microsoft Edge WebView2 Runtime.

[Package macOS](https://github.com/skysliences/MacCopy/actions/workflows/macos.yml) and [Package Windows](https://github.com/skysliences/MacCopy/actions/workflows/windows.yml) produce test artifacts for relevant changes on `main` and for manual runs.

## License and contact

MochiClip is based on [Maccy](https://github.com/p0deje/Maccy/tree/4f63376667ef8f104f3e211d615551b1983df0ef) by Alex Rodionov and contributors. The [MIT license](LICENSE) and [third-party notices](Maccy/ThirdPartyNotices.txt) are included with the app. Mac is a trademark of Apple Inc., registered in the U.S. and other countries and regions. This project is independent of Apple and the upstream Maccy team.

[skykyrens@gmail.com](mailto:skykyrens@gmail.com) · Please use synthetic examples in reports.
