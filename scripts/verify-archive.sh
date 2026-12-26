#!/bin/bash
# Offline, read-only verification. Requires macOS and Xcode command line tools.
set -euo pipefail

usage() {
  echo "用法  $0 [--distribution] <MochiClip.app 或 .xcarchive 路径>"
  echo "默认允许开发签名。--distribution 仅接受已按 Mac App Store 方式签名的生产构建。"
}

mode=development
case "${1:-}" in
  -h|--help) usage; exit 0 ;;
  --distribution) mode=distribution; shift ;;
esac
[[ $# == 1 ]] || { usage >&2; exit 2; }
target="${1%/}"
case "$target" in
  *.xcarchive) app="$target/Products/Applications/MochiClip.app" ;;
  *.app) app="$target" ;;
  *) usage >&2; exit 2 ;;
esac
[[ -d "$app/Contents" ]] || { echo "错误  找不到应用包 $app" >&2; exit 1; }
app=$(cd -P -- "$app" && pwd)
if ! /usr/bin/codesign --verify --deep --strict --all-architectures '-R=anchor apple generic' "$app"; then
  echo "错误  签名或 Apple 信任链验证失败。请在可访问系统信任服务的 macOS 终端中检查签名。" >&2
  exit 1
fi

# Parse binary/XML plists in memory. -I -B isolates Python and disables bytecode writes.
exec /usr/bin/python3 -IB - "$mode" "$app" <<'PY'
import datetime
import plistlib
import re
import subprocess
import sys
from pathlib import Path
from urllib.parse import urlsplit
from xml.parsers.expat import ExpatError

distribution = sys.argv[1] == "distribution"
app = Path(sys.argv[2])
contents = app / "Contents"
resources = contents / "Resources"
errors = []


def check(condition, message):
    if not condition:
        errors.append(message)


def run(*args, diagnostic=False):
    result = subprocess.run(args, capture_output=True)
    if result.returncode:
        detail = result.stderr.decode(errors="replace").strip()
        sys.exit(f"错误  {Path(args[0]).name} 无法检查 {args[-1]}。{detail}")
    return result.stderr if diagnostic else result.stdout


def plist(blob, label):
    try:
        value = plistlib.loads(blob)
        if isinstance(value, dict):
            return value
    except (ValueError, TypeError, ExpatError, plistlib.InvalidFileException):
        pass
    sys.exit(f"错误  无法读取 {label}。请检查 plist 格式及系统签名服务权限。")


def required(path):
    if path.is_symlink() or not path.is_file() or not path.stat().st_size:
        sys.exit(f"错误  缺失、为空或不是常规文件  {path.relative_to(app)}")
    return path


def public_https(value):
    if not isinstance(value, str) or re.search(r"[\s\\$<>{}]", value):
        return False
    try:
        url = urlsplit(value)
        host = (url.hostname or "").rstrip(".")
        if url.scheme != "https" or url.username is not None or url.port == 0 or "." not in host:
            return False
        if not re.fullmatch(r"(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}", host):
            return False
        return not any(host == h or host.endswith("." + h) for h in (
            "localhost", "example", "test", "local", "invalid", "example.org", "example.com", "example.net", "maccy.app"
        ))
    except ValueError:
        return False


info = plist(required(contents / "Info.plist").read_bytes(), "Info.plist")
bundle = info.get("CFBundleIdentifier", "")
check(info.get("CFBundleName") == "MochiClip" and info.get("CFBundlePackageType") == "APPL",
      "CFBundleName 应为 MochiClip，CFBundlePackageType 应为 APPL")
check(info.get("CFBundleDisplayName") == "MochiClip" and info.get("CFBundleExecutable") == "MochiClip",
      "请核实 MochiClip 的显示名称与可执行文件名")
for language, product in [("en", "MochiClip"), ("zh-Hans", "麻薯剪贴板"), ("zh-Hant", "麻薯剪貼板")]:
    localized_name = required(resources / (language + ".lproj") / "InfoPlist.strings")
    for key in ("CFBundleName", "CFBundleDisplayName"):
        value = run("/usr/bin/plutil", "-extract", key, "raw", localized_name).decode().strip()
        check(value == product, language + " " + key + " 应为 " + product)
if not isinstance(bundle, str) or not re.fullmatch(r"[\w-]+(?:\.[\w-]+)+", bundle, re.ASCII) or bundle.lower() == "org.p0deje.maccy":
    sys.exit("错误  应用标识缺失、未展开或仍为上游标识")
check(not any(key.startswith("SU") for key in info), "Info.plist 仍有 Sparkle 的 SU 配置")
if distribution:
    check(public_https(info.get("PrivacyPolicyURL")), "PrivacyPolicyURL 必须配置为实际的公开 HTTPS 地址，不能使用占位域名")
exe = info.get("CFBundleExecutable", "")
if not isinstance(exe, str) or not exe or Path(exe).name != exe:
    sys.exit("错误  CFBundleExecutable 无效")
binary = required(contents / "MacOS" / exe)

profile_path = required(contents / "embedded.provisionprofile")
profile = plist(run("/usr/bin/security", "cms", "-D", "-i", profile_path), "嵌入的描述文件")
grant = profile.get("Entitlements", {})
check("OSX" in profile.get("Platform", []), "描述文件不适用于 macOS")
check(profile.get("ExpirationDate", datetime.datetime.min) > datetime.datetime.utcnow(), "描述文件已过期或缺少有效期")
if distribution:
    check(not profile.get("ProvisionedDevices") and not profile.get("ProvisionsAllDevices"),
          "生产构建必须使用 Mac App Store 描述文件")

cloud = "iCloud." + bundle
push_key = "com.apple.developer.aps-environment"
env_key = "com.apple.developer.icloud-container-environment"
services = "com.apple.developer.icloud-services"
containers = "com.apple.developer.icloud-container-identifiers"


def grants(key, value):
    allowed = grant.get(key, [])
    return allowed in ("*", value) or (isinstance(allowed, list) and (value in allowed or "*" in allowed))


architectures = run("/usr/bin/lipo", "-archs", binary).decode().split()
check(architectures, "无法确定主程序架构")
for arch in architectures:
    def verify(condition, message):
        check(condition, arch + "  " + message)

    details = run("/usr/bin/codesign", "-d", "--arch", arch, "--verbose=4", app, diagnostic=True).decode()
    ent = plist(run("/usr/bin/codesign", "-d", "--arch", arch, "--entitlements", "-", "--xml", app),
                arch + " 签名权限")
    team = ent.get("com.apple.developer.team-identifier")
    app_id = ent.get("com.apple.application-identifier")
    verify(team and team in profile.get("TeamIdentifier", []) and team == grant.get("com.apple.developer.team-identifier")
           and ("TeamIdentifier=" + team) in details.splitlines(),
           "签名团队与描述文件不匹配")
    verify(("Identifier=" + bundle) in details.splitlines(), "签名标识与 Bundle ID 不匹配")
    verify(app_id in [prefix + "." + bundle for prefix in profile.get("ApplicationIdentifierPrefix", [])]
           and app_id == grant.get("com.apple.application-identifier"), "App ID 与描述文件或 Bundle ID 不匹配")
    verify(ent.get("com.apple.security.app-sandbox") is True, "未启用 App Sandbox")
    verify(not any("temporary-exception" in key for key in ent), "仍有 App Sandbox 临时例外权限")
    verify(ent.get(services) == ["CloudKit"] and grants(services, "CloudKit"), "CloudKit 服务权限错误")
    verify(ent.get(containers) == [cloud] and grants(containers, cloud), "签名或描述文件不匹配容器 " + cloud)
    push = ent.get(push_key)
    environment = ent.get(env_key, "Development" if not distribution else None)
    verify(push in ("development", "production") and push == grant.get(push_key), "推送权限与描述文件不匹配")
    verify(environment in ("Development", "Production") and environment.lower() == push and grants(env_key, environment),
           "CloudKit 环境与推送权限或描述文件不匹配")
    if distribution:
        verify(re.search(r"^Authority=(?:Apple Distribution|3rd Party Mac Developer Application):", details, re.M),
               "签名证书不是 Mac App Store 分发证书")
        verify(environment == "Production" and push == "production", "需要 Production 容器和 production 推送权限")
        verify(not any(src.get(key) for src in (ent, grant) for key in ("get-task-allow", "com.apple.security.get-task-allow")),
               "生产构建不得允许调试器附加")

for name in ("LICENSE", "ThirdPartyNotices.txt", "en.lproj/PrivacyPolicy.html", "zh-Hans.lproj/PrivacyPolicy.html"):
    required(resources / name)
manifest = plist(required(resources / "PrivacyInfo.xcprivacy").read_bytes(), "PrivacyInfo.xcprivacy")
check(any(entry.get("NSPrivacyAccessedAPIType") == "NSPrivacyAccessedAPICategoryUserDefaults"
          and "CA92.1" in entry.get("NSPrivacyAccessedAPITypeReasons", [])
          for entry in manifest.get("NSPrivacyAccessedAPITypes", [])), "隐私清单缺少应用偏好设置用途 CA92.1")
icon = info.get("CFBundleIconFile") or info.get("CFBundleIconName")
if not isinstance(icon, str) or not icon or Path(icon).name != icon:
    sys.exit("错误  缺少有效的应用图标名称")
required(resources / (icon if icon.endswith(".icns") else icon + ".icns"))
required(resources / "Assets.car")
check(not any(b"sparkle" in line.lower() for line in run("/usr/bin/otool", "-L", binary).splitlines()
              if line.startswith((b" ", b"\t"))), "主程序仍链接 Sparkle")
for file in contents.rglob("*"):
    if "sparkle" in file.name.lower() or file.name.lower() in ("updater.app", "appcast.xml"):
        errors.append("应用包仍包含更新组件 " + str(file.relative_to(app)))
    if file.is_symlink() or not file.is_file():
        continue
    if file == binary or file.suffix.lower() in (".plist", ".dylib", ".strings", ".html", ".xml"):
        if re.search(rb"SUFeedURL|Sparkle\.framework|(?:maccy\.app|p0deje/Maccy)/[^\x00\s]*appcast", file.read_bytes(), re.I):
            errors.append("发现上游更新源或 Sparkle 残留 " + str(file.relative_to(app)))

if errors:
    for message in errors:
        print("错误  " + message, file=sys.stderr)
    sys.exit(1)
print(f"通过  {app.name}  {bundle}  {cloud}  {' '.join(architectures)}")
print("已检查 Mac App Store 分发签名及 HTTPS 地址格式，未联网检查网页。" if distribution else
      "已完成本地归档检查，允许开发签名。发布前请用 --distribution 检查导出的应用。")
PY
