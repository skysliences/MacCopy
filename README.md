<p align="center"><img src="docs/icon.png" alt="MacCopy" width="112"></p>

# MacCopy

[简体中文](README.zh-CN.md) · [Download for macOS and Windows](https://github.com/skysliences/MacCopy/releases/latest) · [Windows local edition](windows/README.md) · [Support](https://skysliences.github.io/MacCopy/#en) · [Privacy](https://skysliences.github.io/MacCopy/privacy-en.html)

A native macOS clipboard history with a searchable timeline. Press **⇧⌘C** to open the menu, type to search, and press **Return** to copy. MacCopy is an independent fork of [Maccy](https://github.com/p0deje/Maccy).

<p align="center"><img src="docs/timeline.png" width="450" alt="MacCopy timeline with sample entries, date headings and shortcuts"> <img src="docs/compact.png" width="318" alt="Compact dark appearance"></p>

## Find something you copied

- Browse seven local calendar days at a time. Older dates remain available. The default daily cap is 5,000 unpinned entries.
- Search across all locally available dates, including earlier pages, full text, aliases and recognized image text. SQLite FTS5 accelerates substring search. Short queries, regular expressions and fuzzy searches can scan the index.
- Pin an item with **⌥P**, preview with **⌃Space**, or remove it with **⌥Delete**. **⌘,** opens Settings. Automatic paste requires Accessibility permission.
- Enable private iCloud sync from **Settings → Privacy**. Changes to sync require saving, quitting and reopening MacCopy. Sync includes existing history and deletions. File references may be unusable on another Mac.

## Privacy

Recording and sync start off. Choose them separately. Use the recording indicator to pause or resume, and configure exclusions before copying sensitive material. Passwords without confidentiality markers can be saved. The local search index contains plaintext and stays on this Mac. Hold **Shift** to reveal **Clear All**, including pins. To propagate deletion, keep sync on until other devices receive the changes.

## Build

MacCopy requires macOS 14 or newer. Open `Maccy.xcodeproj` with a recent Xcode and choose the `Maccy` scheme. The project and Swift module keep their upstream names for compatibility. The product is `MacCopy.app`. Swift Package Manager resolves the dependencies.

To sign your build, create the gitignored `Maccy/Signing.local.xcconfig` with your own team and identifier. Use a private CloudKit container named `iCloud.<your bundle identifier>`. A different identifier creates a separate sandbox. See the [sync guide](docs/history-icloud.zh-CN.md) and [release checklist](docs/release.md).

```xcconfig
DEVELOPMENT_TEAM = YOURTEAMID
MACCY_BUNDLE_ID = com.example.MyMacCopy
```

```sh
xcodebuild -project Maccy.xcodeproj -scheme Maccy -destination 'platform=macOS' -only-testing:MaccyTests -parallel-testing-enabled NO test
```

The test target uses an in-memory store and a private pasteboard. The screenshots above use synthetic data. Regenerate icon assets on macOS with `xcrun swift scripts/render-icon.swift`.

## Automated builds and releases

Push a single `vX.Y.Z` tag to start the [release workflow](https://github.com/skysliences/MacCopy/actions/workflows/release.yml). It tests and builds macOS and Windows in parallel. Once both builds pass verification, it publishes one [GitHub Release](https://github.com/skysliences/MacCopy/releases) with a universal macOS DMG and ZIP, Windows x64 and ARM64 ZIPs, and one `SHA256SUMS.txt` covering all four downloads.

The macOS local edition supports Apple silicon and Intel. It uses its own sandbox and stores history on this Mac without iCloud. It uses an ad hoc signature and has no Apple notarization, so macOS may block it from opening. The Windows builds are unsigned and require the Microsoft Edge WebView2 Runtime.

[Package macOS](https://github.com/skysliences/MacCopy/actions/workflows/macos.yml) and [Package Windows](https://github.com/skysliences/MacCopy/actions/workflows/windows.yml) produce test artifacts for relevant changes on `main` and for manual runs.

## License and contact

MacCopy is based on [Maccy](https://github.com/p0deje/Maccy/tree/4f63376667ef8f104f3e211d615551b1983df0ef) by Alex Rodionov and contributors. The [MIT license](LICENSE) and [third-party notices](Maccy/ThirdPartyNotices.txt) are included with the app. Mac is a trademark of Apple Inc., registered in the U.S. and other countries and regions. This project is independent of Apple and the upstream Maccy team.

[skykyrens@gmail.com](mailto:skykyrens@gmail.com) · Please use synthetic examples in reports.
