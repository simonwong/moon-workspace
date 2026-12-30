#!/bin/zsh
# 取得描述文件，密钥才能经 iCloud 钥匙串同步。一年一次，换 Mac 时也要跑一次：scripts/profile.sh
# 会在你的付费团队里登记这台 Mac。先在 Xcode 的“设置 → Accounts”里登录。
# 团队编号从手上那份描述文件里读；第一次取时写在前面：MOON_TEAM=团队编号 scripts/profile.sh
set -e
cd "${0:A:h}/../signing"
team=$MOON_TEAM
if [[ -z $team && -f moon.provisionprofile ]]; then
  team=$(security cms -D -i moon.provisionprofile | plutil -extract TeamIdentifier.0 raw -)
fi
if [[ -z $team ]]; then
  echo "不知道用哪个团队：MOON_TEAM=团队编号 scripts/profile.sh" >&2
  exit 2
fi
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
if ! xcodebuild -project Profile.xcodeproj -scheme Profile -configuration Debug \
  -destination "platform=macOS,arch=$(uname -m)" \
  -allowProvisioningUpdates -allowProvisioningDeviceRegistration \
  -derivedDataPath "$out/d" DEVELOPMENT_TEAM="$team" build > "$out/log" 2>&1; then
  grep "error:" "$out/log" | sed 's/^.*error: //' >&2
  exit 1
fi
cp "$out/d/Build/Products/Debug/Profile.app/Contents/embedded.provisionprofile" moon.provisionprofile
echo "好了，有效期到 $(security cms -D -i moon.provisionprofile | plutil -extract ExpirationDate raw -)"
