#!/bin/zsh
# 取得描述文件，密钥才能经 iCloud 钥匙串同步。一年一次，换 Mac 时也要跑一次：scripts/profile.sh
# 会在付费团队里登记 app.moonunder.workspace 和这台 Mac。先在 Xcode 的“设置 → Accounts”里登录。
set -e
cd "${0:A:h}/../signing"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
if ! xcodebuild -project Profile.xcodeproj -target Profile -configuration Debug \
  -allowProvisioningUpdates -allowProvisioningDeviceRegistration \
  SYMROOT="$out/a" OBJROOT="$out/b" build > "$out/log" 2>&1; then
  grep "error:" "$out/log" | sed 's/^.*error: //' >&2
  exit 1
fi
cp "$out/a/Debug/Profile.app/Contents/embedded.provisionprofile" moon.provisionprofile
echo "好了，有效期到 $(security cms -D -i moon.provisionprofile | plutil -extract ExpirationDate raw -)"
