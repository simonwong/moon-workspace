#!/bin/zsh
# 打包并装进“应用程序”：bun run install:mac
# 每次都用同一张证书签名，重装以后系统才认得是同一个应用，不会再问钥匙串和 iCloud 的权限。
set -e
cd "${0:A:h}/.."
app="Moon Workspace.app"
if pgrep -qf "/Applications/$app/Contents/MacOS/"; then
  echo "Moon Workspace 正开着，先退出再装。" >&2
  exit 1
fi
# 描述文件过期后系统不让应用打开，所以剩不到 30 天就先停下
profile=signing/moon.provisionprofile
if [[ -f $profile ]]; then
  until=$(security cms -D -i $profile | plutil -extract ExpirationDate raw -)
  if (( $(date -juf "%Y-%m-%dT%H:%M:%SZ" "$until" +%s) - $(date +%s) < 30 * 86400 )); then
    echo "描述文件 $until 到期，先运行 scripts/profile.sh 换一份。" >&2
    exit 1
  fi
  export MOON_PROFILE=$profile
else
  echo "没有描述文件：密钥只存在这台 Mac。要同步就先运行 scripts/profile.sh。"
fi
id=$(security find-identity -v -p codesigning | grep "Apple Development" | grep -v REVOKED | awk 'NR==1 {print $2}')
if [[ -z $id ]]; then
  echo "没有找到开发证书，用临时签名：重装后系统会再问一次权限。"
  unset MOON_PROFILE
fi
./node_modules/.bin/mygo build -skip-dmg -sign "${id:--}"
new="/Applications/.$app.new"
rm -rf "$new"
ditto "build/darwin-$(uname -m | sed s/x86_64/amd64/)/$app" "$new"
codesign --verify --deep --strict "$new"
rm -rf "/Applications/$app"
mv "$new" "/Applications/$app"
echo "装好了：/Applications/$app"
