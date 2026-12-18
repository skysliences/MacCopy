# MacCopy 上架检查

## macOS 本地版自动打包

[Package macOS](https://github.com/skysliences/MacCopy/actions/workflows/macos.yml) 使用 Xcode 运行 `MaccyTests`，编译同时包含 arm64 和 x86_64 的 Release 版 `MacCopy.app`，检查应用资源、签名和沙盒权限，再生成 DMG、ZIP 和 `SHA256SUMS.txt`。两种格式包含相同的应用，适用于 macOS 14 及以上版本。

测试会独立检查图片数据传递和异步标题更新。若运行器无法执行系统 Vision 识别请求，只有真实 OCR 集成测试会标记为跳过。可在支持 Vision 的 Mac 上运行 `MaccyTests` 验证实际识别结果。

| 触发方式 | 版本号 | 结果 |
| --- | --- | --- |
| `main` 收到 macOS 应用、工程、单元测试、打包脚本或工作流改动 | 工程中的 `MARKETING_VERSION` | 构建产物保留 30 天 |
| 在 Actions 选择 **Package macOS → Run workflow** | 可填写 `X.Y.Z`，留空使用工程版本 | 只生成测试包，保留 30 天 |
| 推送 `macos-vX.Y.Z` 标签 | 标签中的 `X.Y.Z` | 检查通过后创建 [GitHub Release](https://github.com/skysliences/MacCopy/releases)，附上 DMG、ZIP 和校验文件 |

本地运行 `scripts/package-macos.sh`，输出到 `build/macos/`。可以在命令后指定版本号，例如 `scripts/package-macos.sh 2.8.0`。指定版本不修改工程文件。CI 使用工作流运行编号作为构建号。

正式发布本地版时，先确认当前提交和版本号，再推送独立的 macOS 标签。例如发布 2.8.0 时执行以下命令。

```sh
git tag macos-v2.8.0
git push https://github.com/skysliences/MacCopy.git refs/tags/macos-v2.8.0
```

这个工作流使用临时签名和独立标识 `io.github.skysliences.MacCopy.local`，仅在本机保存历史，不启用 iCloud 或推送。应用未经 Apple 公证，macOS 可能阻止打开。工作流不读取 Apple 证书、不提交 App Store，也不触发 Windows 版发布。需要 iCloud 和商店分发时，使用下方的 Apple 签名归档流程。

## 构建与验证

1. 在已获授权的 Apple Developer 团队下配置 [签名与 iCloud](history-icloud.zh-CN.md)。升级已有版本前核对 Bundle ID、容器和数据路径。保留 `Maccy` 的工程、模块及本机数据库目录名以兼容已有数据。请勿将私钥、描述文件、测试记录或个人签名配置提交到仓库。
2. 在干净的测试账号中确认首次运行两个开关都关闭。分别验证只启用记录、拒绝、撤回、暂停、恢复、保密标记、菜单栏快捷键，以及授权或拒绝自动粘贴。修改同步设置后保存并退出，再重新打开。
3. 使用两台测试 Mac 和同一测试 iCloud 账号核对上传、下载、离线重连、去重、删除、置顶、退出清除、账号切换和分页外的搜索。使用合成数据。检查云同步异常提示和重复开关后数据的一致性。
4. 在 CloudKit Console 复核生产架构差异，获授权后[部署架构](https://developer.apple.com/documentation/cloudkit/deploying-an-icloud-container-s-schema)。该操作不复制开发环境中的记录。对生产环境已有字段的修改存在限制。不要重置使用中的容器。
5. 使用 Xcode 归档，确认 App Store Connect 分发使用生产签名与推送环境。签名权限以导出包为准。先做离线检查，再通过 Xcode Organizer 执行 Validate App。建议在 TestFlight 中复核真实同步后再提交。

```sh
xcodebuild -project Maccy.xcodeproj -scheme Maccy -configuration Release \
  -destination 'generic/platform=macOS' -archivePath build/MacCopy.xcarchive archive
scripts/verify-archive.sh build/MacCopy.xcarchive
# 下面的命令只用于已经分发签名的应用包
scripts/verify-archive.sh --distribution path/to/MacCopy.app
```

## App Store Connect

- 应用名称暂定 MacCopy。按 [Apple 商标指南](https://www.apple.com/legal/intellectual-property/guidelinesfor3rdparties.html) 和[审核指南](https://developer.apple.com/app-store/review/guidelines/) 核实名称、独立设计和分发权。「Copy」有可能被视为通用词。商店的名称可用性与商标许可需单独确认。
- 类别为效率。建议副标题为「按日期查找剪贴板历史」。英文可用 “Search your clipboard by date”。按上架语言准备真实产品截图，使用合成示例。仓库的窗口预览供开发核对，商店截图需按 App Store Connect 规格重新制作。
- [支持网站](https://skysliences.github.io/MacCopy/) · [中文隐私政策](https://skysliences.github.io/MacCopy/privacy.html) · [English privacy policy](https://skysliences.github.io/MacCopy/privacy-en.html) · [支持邮箱](mailto:skykyrens@gmail.com)
- 按实际数据流核对 [App 隐私信息](https://developer.apple.com/app-store/app-privacy-details/)、SDK 隐私报告、加密出口合规、年龄分级、版权及目标地区的要求。应用使用本地索引和可选的私人 CloudKit 数据库。未集成第三方广告、开发者剪贴板服务器或追踪 SDK。同步和邮件支持的处理方式详见隐私政策。内置政策与 docs 下的两个网页应保持一致。
- 复核公司主体、相关协议、必要的联系信息及版本号。只通过 Mac App Store 分发商店版的更新。

## 审核备注草稿

MacCopy is an independent menu bar clipboard manager derived from Maccy under the MIT license. It adds a date-based timeline, historical pagination, on-device SQLite full-text search and optional private iCloud sync. It includes the original license and dependency notices.

On first launch, enable clipboard history and choose Continue. A separate switch enables iCloud. Local recording and search work without an iCloud account. Copy sample text, press Shift-Command-C and type a word to find it. Press Return to copy the selection. A colored status control shows whether recording is active. Click it to pause. The cloud or drive button opens Privacy settings. Changing sync from Settings requires saving and reopening the app. Automatic paste is optional and requires Accessibility permission. Holding Shift reveals Clear All, which includes pinned items. Synced deletions propagate to the user's other devices.
