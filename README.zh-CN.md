<p align="center"><img src="docs/icon.png" alt="麻薯剪贴板 MochiClip" width="112"></p>

# 麻薯剪贴板（MochiClip）

[English](README.md) · [下载最新版（macOS 和 Windows）](https://github.com/skysliences/MacCopy/releases/latest) · [Windows 本地版](windows/README.md) · [使用帮助](https://skysliences.github.io/MacCopy/) · [隐私政策](https://skysliences.github.io/MacCopy/privacy.html)

麻薯剪贴板是基于 [Maccy](https://github.com/p0deje/Maccy) 独立开发的 macOS 和 Windows 剪贴板管理工具。在 Mac 上按 **⇧⌘C**，在 Windows 上按 **Ctrl+Shift+C** 打开历史。直接输入关键词即可搜索，按回车重新复制。

<p align="center"><img src="docs/timeline.png" width="450" alt="使用模拟数据的日期时间线"> <img src="docs/compact.png" width="318" alt="窄窗口深色模式"></p>

## 历史与搜索

- 默认展示含今天在内的七个自然日，可继续向前翻页。每天默认保留 5,000 条普通记录，置顶项单独保留。
- 搜索覆盖已下载到本机的全部日期，支持正文、标题和本机识别的图片文字。SQLite FTS5 加速子串搜索，短查询、模糊搜索和正则表达式可逐条扫描索引。
- 在 Mac 上按 **⌥P** 置顶，**⌃空格** 预览，**⌥删除** 删除，**⌘,** 打开设置。使用自动粘贴需允许辅助功能权限。Windows 用户可查看[快捷键列表](windows/README.md#操作)。

## 隐私与同步

首次运行时，记录剪贴板历史默认关闭。GitHub 提供的 Windows 和 macOS 本地版仅在本机保存历史。支持私人 iCloud 同步的 macOS 版本可在「设置 → 隐私」中单独开启同步，默认关闭。更改同步选项后需保存并退出，再重新打开应用。启用后已有和新增记录、置顶状态与删除操作都会参与同步。复制文件时保存的是文件引用，其他设备可能无法访问对应路径。

没有保密标记的密码等敏感内容也可能被保存。复制前可点击顶部状态暂停记录，或在「忽略」设置中排除指定应用。搜索索引保留在本机，可能包含明文副本。按住 ⇧ 可在底栏选择「全部清除」，包括置顶项。要同步删除，请保持同步开启并核对其他设备。

## 检查更新

从 **v1.0.2** 开始支持自动检查更新。[v1.0.1 的安装包](https://github.com/skysliences/MacCopy/releases/tag/v1.0.1) 尚无此功能。若设置中没有更新选项，可直接前往 [GitHub 发布页](https://github.com/skysliences/MacCopy/releases/latest) 查看新版本。

完成首次设置后，Windows 和 GitHub 发行的 macOS 本地版默认每天通过 [GitHub 接口](https://api.github.com/repos/skysliences/MacCopy/releases/latest) 检查一次更新。在「设置 → 通用」可关闭自动检查或手动检查。只有出现比当前版本更新的 `vX.Y.Z` 正式版时，麻薯剪贴板才会提示版本号。你可以选择稍后处理，或打开该版本的 GitHub 发布页自行下载。自动检查失败时不会弹窗。应用不会在后台下载或安装更新。Mac App Store 版通过商店更新，不向 GitHub 检查版本。

版本号在本机比较。GitHub 会收到请求及你的 IP 地址。检查时不会发送剪贴板内容、本机安装的应用版本号、设备标识或设置。详见[更新检查隐私说明](https://skysliences.github.io/MacCopy/privacy.html#updates)。

## 构建与发布

推送一个 `vX.Y.Z` 标签后，[发布工作流](https://github.com/skysliences/MacCopy/actions/workflows/release.yml) 会并行测试和构建 macOS 与 Windows 版。两边都通过校验后，工作流创建一个 [GitHub Release](https://github.com/skysliences/MacCopy/releases)，提供 macOS 通用版 DMG 和 ZIP、Windows x64 和 ARM64 便携版 ZIP，以及一份覆盖四个文件的 `SHA256SUMS.txt`。

macOS 本地版适用于 Apple 芯片和 Intel，仅在本机保存历史，不支持 iCloud。更名后沿用原本地版的沙盒，可继续读取已有历史和设置。请先退出旧版，再打开 `MochiClip.app`。应用使用临时签名，未经 Apple 公证，macOS 可能阻止打开。Windows 版解压后运行 `MochiClip.exe`。程序未签名，需要 Microsoft Edge WebView2 运行时。

[Package macOS](https://github.com/skysliences/MacCopy/actions/workflows/macos.yml) 和 [Package Windows](https://github.com/skysliences/MacCopy/actions/workflows/windows.yml) 在 `main` 收到相关改动或手动运行时只生成测试包。详见[自动打包和版本发布说明](docs/release.md#双平台发布)。

macOS 版需要 macOS 14 或更高版本。用新版 Xcode 打开 `Maccy.xcodeproj`，选择 `Maccy` 方案。工程和模块保留原名称，构建产物为 `MochiClip.app`。使用自己的团队和 Bundle ID 填写本机的 `Maccy/Signing.local.xcconfig`。此文件受 Git 忽略。配置方法见 [iCloud 与索引说明](docs/history-icloud.zh-CN.md) 和 [发布清单](docs/release.md)。

[MIT 许可](LICENSE) 和 [第三方声明](Maccy/ThirdPartyNotices.txt) 随应用分发。感谢原作者 Alex Rodionov 及社区贡献者。Mac 是 Apple Inc. 在美国及其他国家和地区注册的商标。本项目独立于 Apple 和 Maccy 原团队。

联系 [skykyrens@gmail.com](mailto:skykyrens@gmail.com) 时，请用模拟数据描述问题，避免发送真实剪贴板内容。
