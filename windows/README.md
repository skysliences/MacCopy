# 麻薯剪贴板 · MochiClip for Windows

Windows 10 / 11 剪贴板管理器。支持日期时间线、紧凑模式、明暗主题和侧边预览。程序使用 Win32、WebView2 和本地 SQLite，界面资源内置，不启动 Web 服务。

## 开始使用

1. 在 [GitHub 最新发布页](https://github.com/skysliences/MacCopy/releases/latest)选择对应的压缩包。Intel 或 AMD 的 64 位电脑选择 `MochiClip-Windows-x64.zip`，Windows on ARM 设备选择 `MochiClip-Windows-ARM64.zip`。解压到本机，双击 `MochiClip.exe`。无需管理员权限。此构建未签名。
2. 界面需要 Microsoft Edge WebView2 运行时。若启动时提示缺少组件，可使用[微软提供的 Evergreen 安装程序](https://developer.microsoft.com/microsoft-edge/webview2/#download)。
3. 首次运行时，选择本地目录，按需开启「记录剪贴板历史」。默认关闭，只记录授权后的新复制。关闭历史窗口后程序驻留托盘，右键托盘图标可暂停、忽略下一次复制、打开设置或退出。
4. 复制一段示例文字，按 **Ctrl+Shift+C** 打开历史。输入关键词搜索，用上下键选择，按 Enter 重新复制。若快捷键冲突，点击托盘图标，在「设置 → 通用」中更换。

## 从旧版升级

从系统托盘退出 MacCopy，将新版解压到原程序目录，运行一次 `MochiClip.exe`。如果旧版已设置开机启动，程序会沿用原启动项并将它指向同目录的新版。旧版的 `%LOCALAPPDATA%\MacCopy` 设置、本地历史和自选目录继续使用，无需手动复制数据库。

## 悬停查看历史

完成首次设置后，屏幕右侧默认显示半透明的 MochiClip 图标。把鼠标停在悬浮图标或系统托盘中的 MochiClip 图标上约 0.2 秒，即可查看剪贴板历史。悬停时输入焦点留在原应用。鼠标移入列表后可直接单击记录进行复制，移出图标和列表约 0.4 秒后面板自动收起。单击图标或搜索框即可输入关键词。

拖动悬浮图标可调整位置，松开后自动保存。右键单击悬浮图标，或打开「设置 → 外观 → 桌面与托盘」，可以调整以下选项。拖动滑块时右侧实时预览，点击「保存」后应用到桌面。

- **显示悬浮图标** 关闭后仍可使用托盘悬停和快捷键。重新开启时保留图标的位置、大小和透明度。
- **图标大小** 默认 48 px，可选 24 到 96 px，随 Windows 显示缩放调整。
- **图标透明度** 默认 30%，与旧版一致。0% 表示完全不透明，数值越高图标越淡，最高可设为 90%。鼠标移入时图标会变清晰，移开后恢复设置的透明度。

## 开机启动

在「设置 → 通用」打开「开机启动」并保存。此选项默认关闭，仅对当前 Windows 用户生效。下次登录后，MochiClip 会驻留系统托盘，按 **Ctrl+Shift+C** 可打开历史。记录授权、暂停状态和本地目录保持不变。首次设置未完成或存储目录不可用时，会显示设置页。

在同一处关闭并保存即可取消开机启动。程序使用[当前用户的 Windows 登录启动项](https://learn.microsoft.com/zh-cn/windows/win32/setupapi/run-and-runonce-registry-keys)，不需要管理员权限。若在 Windows 的「启动应用」中禁用了 MochiClip，请在那里重新启用。移动便携版前请先关闭此选项，在新位置启动后重新开启。原位置替换新版可执行文件不需要重新设置。

## 检查更新

完成首次设置后，MochiClip 默认每天向 GitHub 检查一次更新。可以在「设置 → 通用」中关闭自动检查并保存，也可以随时手动检查。自动检查失败时不会弹窗。若你仍在使用 v1.0.1，请直接访问[最新发布页](https://github.com/skysliences/MacCopy/releases/latest)，该版没有内置检查功能。

发现比当前版本更新的 `vX.Y.Z` 正式版时，提示会显示版本号。可以选择稍后处理，或打开该版本的 GitHub 发布页，下载与你的电脑架构相符的 ZIP。更新前从托盘退出 MochiClip，再将新版解压到原程序目录。MochiClip 不会在后台下载或安装更新。

自动和手动检查都从 [GitHub API](https://api.github.com/repos/skysliences/MacCopy/releases/latest) 读取最新发布信息，在本机比较版本。GitHub 会收到请求和你的 IP 地址。请求不含剪贴板内容、本机安装的 MochiClip 版本号、设备标识或设置。详见[隐私政策](https://skysliences.github.io/MacCopy/privacy.html#updates)。

## 本地文件

全新安装默认使用以下路径。

| 路径 | 用途 |
| --- | --- |
| `%LOCALAPPDATA%\MochiClip\Storage.sqlite` | 默认历史库，包含正文、原始格式、图片、文件路径、时间、来源程序、置顶、缩略图和搜索索引 |
| `%LOCALAPPDATA%\MochiClip\settings.json` | 用户设置、悬浮图标的位置、大小和透明度、所选历史目录 |
| `%LOCALAPPDATA%\MochiClip\WebView2\` | 界面运行时的本地配置和缓存 |

可在首次运行或「设置 → 存储」中浏览或输入绝对路径，例如 `D:\MochiClip`。每个目录使用独立的 `Storage.sqlite`，切换目录时原库保留在原处。要迁移已有历史，先从托盘退出，再备份数据库，将其复制到空的新目录，重新打开程序并选中该目录。请勿覆盖另一个已有的库。如果启动时无法访问原目录，程序暂停记录并重新显示目录选择页。文件记录只保存路径，源文件移走后引用可能失效。

MochiClip 不提供云同步。历史和索引以明文保存在磁盘上，请选用仅自己可访问、未由网盘同步的目录。系统剪贴板历史和其他软件的同步由各自设置控制。应用跳过带有保密标记的内容，无法保证识别所有密码。可通过「设置 → 忽略」配置应用名、完整程序路径和正则表达式。清除历史只作用于当前库，不清空 Windows 系统剪贴板。

## 操作

| 快捷键 | 功能 |
| --- | --- |
| Ctrl+Shift+C / Esc | 打开或隐藏窗口 / 先清空搜索，再隐藏窗口 |
| ↑、↓、Enter | 选择、复制。也可以直接单击条目 |
| Ctrl+1 至 9、Ctrl+置顶字母 | 选用对应记录 |
| Alt+Enter、Alt+Shift+Enter | 临时切换复制或粘贴、粘贴为纯文本 |
| Alt+P、F2、Alt+Delete | 置顶或取消、编辑、删除 |
| Ctrl+空格、Ctrl+PageDown | 切换预览、加载前一周或更多搜索结果 |
| Ctrl+单击、Shift+单击 | 多选、连续选择。按 Enter 后回到目标应用，逐次按 Ctrl+V 粘贴 |
| Ctrl+逗号、Ctrl+Q | 打开设置、退出 |

右键菜单可更改置顶快捷键、调整置顶顺序。默认显示含今天的七个本地自然日，每日保留最多 5,000 条普通记录，置顶项单独保留。调低上限会整理所有日期。「清除」保留置顶项，按住 Shift 可选择「全部清除」。

搜索覆盖当前库的所有日期，包括标题、正文、文件路径及已识别的图片文字。精确子串搜索使用 FTS5 trigram 索引，短查询可逐条匹配。混合模式依次尝试精确、正则、模糊搜索。Windows 版使用 Go 正则语法和编辑距离，边界匹配可能与 macOS 版不同。图片识别为可选功能，依赖本机语言包和 [Windows OCR 支持](https://learn.microsoft.com/uwp/api/windows.media.ocr)。便携版无法保证 OCR 可用，识别失败仍会保存图片。

自动粘贴仅在目标窗口和剪贴板未变化时尝试。管理员权限窗口、远程桌面、特殊快捷键和输入法可能影响自动粘贴或 Ctrl+空格。可手动按 Ctrl+V，或使用顶部预览按钮。多选队列根据 Ctrl+V 松开事件切换条目，使用菜单粘贴不会前进。复制其他内容会打断队列。

## 源码构建和测试

安装 Go 1.25 或更高版本。在仓库的 `windows` 目录运行，首次编译需要下载 go.mod 中的依赖。

```sh
go test ./...
go run ./tools/package
```

打包工具为两种架构生成应用资源，编译 GUI 可执行文件，校验 PE 架构和资源节，输出 `dist` 下的解压目录、ZIP 及 `SHA256SUMS.txt`。单独构建时先运行 `go generate .` 以嵌入图标和 DPI 清单。更换编译器或依赖后可用 `go run ./tools/notices.go` 刷新第三方声明。

界面回归测试可使用已安装的 Node.js、Playwright 和 Chromium 运行 `node tools/ui-test.cjs`。可设置 `CHROME_PATH` 指定浏览器。脚本使用模拟数据和隔离的临时配置。Windows 上的 `go test ./...` 还包含路径恢复、Win32 结构和 OCR 测试。发布前请在目标系统验证托盘唤起、中文输入、文本和截图回贴、文件引用、暂停恢复、重启持久化及多屏缩放。

基于 Maccy 开发。发行包包含 `LICENSE` 和 `ThirdPartyNotices.txt`。

## GitHub Actions 自动打包

[Package Windows](https://github.com/skysliences/MacCopy/actions/workflows/windows.yml) 在 Windows 上运行测试，打包 x64 和 ARM64 两个便携版，并校验 SHA-256。每次成功构建的两个 ZIP 文件和 `SHA256SUMS.txt` 都可以在运行页面的 **Artifacts** 中下载，保留 30 天。

| 触发方式 | 使用的版本号 | 结果 |
| --- | --- | --- |
| 向 `main` 推送 Windows 代码、应用图标、许可证或本工作流的修改 | `windows/VERSION` | 生成测试包 |
| 在 Actions 中选择 **Package Windows → Run workflow** | 可填写 `X.Y.Z`，留空使用 `windows/VERSION` | 仅生成测试包 |

正式发布时，macOS 和 Windows 共用一个 `vX.Y.Z` 标签，例如 `v1.0.3`。[发布工作流](https://github.com/skysliences/MacCopy/actions/workflows/release.yml) 并行测试和构建两个平台。两边都通过校验后，同一个 [GitHub Release](https://github.com/skysliences/MacCopy/releases) 会提供两个 Windows ZIP、macOS 通用版 DMG 和 ZIP，以及一份覆盖四个文件的 `SHA256SUMS.txt`。详见[双平台发布说明](https://github.com/skysliences/MacCopy/blob/main/docs/release.md#双平台发布)。

版本号由三段 0 至 65535 的整数构成，不带前导零。程序「关于」页面显示 `X.Y.Z`，EXE 的文件版本和产品版本为 `X.Y.Z.0`。指定版本只影响当次构建。要调整本地和主分支的默认版本，修改 `windows/VERSION`。
