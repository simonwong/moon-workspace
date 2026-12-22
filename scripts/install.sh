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
id=$(security find-identity -v -p codesigning | grep "Apple Development" | grep -v REVOKED | awk 'NR==1 {print $2}')
[[ -n $id ]] || echo "没有找到开发证书，用临时签名：重装后系统会再问一次权限。"
./node_modules/.bin/mygo build -skip-dmg -sign "${id:--}"
new="/Applications/.$app.new"
rm -rf "$new"
ditto "build/darwin-$(uname -m | sed s/x86_64/amd64/)/$app" "$new"
codesign --verify --deep --strict "$new"
rm -rf "/Applications/$app"
mv "$new" "/Applications/$app"
echo "装好了：/Applications/$app"
