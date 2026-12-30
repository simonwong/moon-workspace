#!/bin/zsh
# 给要发布的应用换上 Developer ID 签名，送 Apple 公证，把票据钉上去。
# mygo build 打包到一半时调它，见 mygo.config.ts，平时不单独跑。
# Developer ID 证书在 Apple 那边，由 Xcode 登录的账号云签名，这台 Mac 上不存。公证也用这个账号，不另设密码。
set -e
app=${1:A}
cd "${0:A:h}/.."
source scripts/signing.sh
if [[ -z $MOON_PROFILE || -z $id ]]; then
  echo "没有描述文件或开发证书，先运行 scripts/profile.sh。" >&2
  exit 1
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# 先用开发证书签一遍，Xcode 从这份签名里读要哪些权限，再换成 Developer ID
codesign --force --sign "$id" --options runtime "$app"/Contents/Frameworks/*.dylib
codesign --force --sign "$id" --options runtime --entitlements build/keychain.entitlements "$app"

# 装成 Xcode 认得的归档
archive=$work/app.xcarchive
mkdir -p "$archive/Products/Applications"
ditto "$app" "$archive/Products/Applications/${app:t}"
info=$archive/Info.plist
bundle=$(plutil -extract CFBundleIdentifier raw "$app/Contents/Info.plist")
version=$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")
plutil -create xml1 "$info"
plutil -insert ArchiveVersion -integer 2 "$info"
plutil -insert CreationDate -date "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$info"
plutil -insert Name -string "${app:t:r}" "$info"
plutil -insert SchemeName -string "${app:t:r}" "$info"
plutil -insert ApplicationProperties -dictionary "$info"
plutil -insert ApplicationProperties.ApplicationPath -string "Applications/${app:t}" "$info"
plutil -insert ApplicationProperties.CFBundleIdentifier -string "$bundle" "$info"
plutil -insert ApplicationProperties.CFBundleShortVersionString -string "$version" "$info"
plutil -insert ApplicationProperties.CFBundleVersion -string "$version" "$info"
plutil -insert ApplicationProperties.SigningIdentity -string "Apple Development" "$info"
plutil -insert ApplicationProperties.Team -string "$team" "$info"

options=$work/options.plist
plutil -create xml1 "$options"
plutil -insert method -string developer-id "$options"
plutil -insert destination -string upload "$options"
plutil -insert signingStyle -string automatic "$options"
plutil -insert teamID -string "$team" "$options"

echo "签名并送去公证…"
if ! xcodebuild -exportArchive -archivePath "$archive" -exportPath "$work/up" \
  -exportOptionsPlist "$options" -allowProvisioningUpdates > "$work/log" 2>&1; then
  grep "error:" "$work/log" >&2 || tail -20 "$work/log" >&2
  echo "没有签成。写着 No Accounts 的话，先在 Xcode 的“设置 → Accounts”里登录。" >&2
  exit 1
fi

# 公证一般几分钟，最多等一小时。还在处理就接着等，别的错马上停
echo "等 Apple 公证，一般几分钟…"
waited=$SECONDS
until xcodebuild -exportNotarizedApp -archivePath "$archive" -exportPath "$work/out" > "$work/log" 2>&1; do
  if ! grep -q "is processing" "$work/log" || (( SECONDS - waited > 3600 )); then
    grep "error:" "$work/log" >&2 || tail -20 "$work/log" >&2
    exit 1
  fi
  rm -rf "$work/out"
  sleep 15
done

signed=$work/out/${app:t}
xcrun stapler validate -q "$signed"
rm -rf "$app"
ditto "$signed" "$app"
echo "公证过了。"
