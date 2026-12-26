# 剪贴板历史、全文搜索与 iCloud

## 存储范围

在首次运行或「设置 → 隐私」中分别授权记录和私人 iCloud 同步。两项默认关闭。更改同步选择时需保存并退出，重新打开后生效，此次退出会保留历史。在「设置 → 存储」可查看 iCloud 状态。带有正确签名和容器权限的构建会在授权后使用当前 Apple 账号的私人 CloudKit 数据库。未签名、缺少容器权限或没有登录时仍可本地使用。同步由系统调度，新设备上的搜索结果会随记录下载和索引更新而补全。

同步对象是 麻薯剪贴板实际保存的剪贴板记录，包括原有的文字、富文本、图片、应用来源、复制时间、次数和置顶标记。复制文件时，麻薯剪贴板保存的是文件 URL 等剪贴板数据。原始文件不会随之上传，另一台 Mac 可能无法访问同一路径。忽略规则依旧生效。显示偏好、置顶排序和搜索索引保留在本机。

**启用同步前请检查忽略规则。** 复制的敏感文字也可能进入 iCloud。清除历史、退出时清除和降低每日上限都可能删除未加载日期中的记录，并将删除同步到其他设备。每日上限按设备的本地时区计算。建议各设备使用相同的上限。

## 开发签名

本机签名设置保存在 Git 忽略的 `Maccy/Signing.local.xcconfig`。Xcode 的 Debug 和 Release 配置都会读取它。换 Mac 时，可在同一路径创建以下文件，并用同一团队与应用的实际标识替换示例值。此文件只包含标识，签名私钥始终由钥匙串管理。已有 App Store 记录在应用更名时沿用原有的 Bundle ID 和 iCloud 容器。下面的示例值仅供新建项目时参考。

```xcconfig
DEVELOPMENT_TEAM = YOURTEAMID
MACCY_BUNDLE_ID = com.example.MochiClip
```

同一开发容器只需初始化一次。Xcode 构建产物为 `MochiClip.app`。它与原版可分开存放，同时运行可能造成快捷键冲突。要在另一台 Mac 上测试同步，应在该设备上使用相同标识和团队构建开发版，并登录同一 iCloud 账号。

1. 打开 `Maccy.xcodeproj`，在 Maccy 应用目标的 **Signing & Capabilities** 选择有权限的 Apple Developer 团队和该团队拥有的 Bundle Identifier。项目中的默认标识是示例值。更换 Bundle Identifier 会切换沙盒，原应用的本地历史不会自动进入另一个沙盒。
2. 在 **iCloud** 选择 **CloudKit**，关联名称为 `iCloud.<应用的 Bundle Identifier>` 的容器，并保留 **Push Notifications**。例如应用为 `com.example.MochiClip` 时，容器为 `iCloud.com.example.MochiClip`。让 Xcode 生成包含这些权限的 macOS 开发描述文件。参见 [Apple 的 iCloud 配置说明](https://developer.apple.com/documentation/xcode/configuring-icloud-services)。
3. 首次使用新容器时，在 Debug 方案的 **Run → Arguments Passed On Launch** 中临时加入 `-initialize-cloudkit-schema`，启动并在首次授权界面开启云同步。使用专用测试账号和空白库，完成后移除此参数。初始化使用临时空库，随后应用正常打开和同步当前沙盒中的历史。在 [CloudKit Console](https://icloud.developer.apple.com/) 确认开发环境中的记录类型。参见 [SwiftData 同步与架构初始化](https://developer.apple.com/documentation/swiftdata/syncing-model-data-across-a-persons-devices)。
4. 两台 Mac 使用同一个账号、应用标识、容器和环境。用无敏感信息的示例文本、图片分别验证新增、编辑、置顶、离线后重连和删除。应用显示「已启用」表示已配置同步，不能据此判断所有条目都已上传。
5. 发布前使用适合分发的签名和推送环境，并按照 [Apple 的部署说明](https://developer.apple.com/documentation/cloudkit/deploying-an-icloud-container-s-schema) 将开发环境中的架构部署到生产环境。

## 本地搜索

SwiftData 继续使用应用沙盒中 Application Support 下的 `Maccy/Storage.sqlite`。首次建立索引时分批读取存量内容。macOS 15 及以上利用 SwiftData 事务历史补齐增量变更，macOS 14 在重新同步索引时分批重建。索引位于 Caches 下的 `Maccy/HistorySearch.sqlite`，包含用于匹配的明文副本，不参与 CloudKit 同步。退出应用后可删除这份缓存，下一次启动将重新建立索引。请勿删除主数据库。

精确模式用 SQLite FTS5 的 trigram 分词器筛选候选记录，再用原文进行忽略大小写的子串匹配。中文单字也可命中。过短的 ASCII 查询、正则模式和模糊模式在后台逐条检查索引中的文本。混合模式按精确、正则、模糊的顺序回退。长文本命中位置会在列表中显示为摘要，复制操作仍使用原始内容。
