# MacCopy 上架检查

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
