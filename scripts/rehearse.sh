#!/bin/zsh
# 演练一次更新：打一个编号更低的旧版，让它在后台从 GitHub 更新，看换上的是不是这一版。
# 发布时 release.sh 会调，也可以单独跑：scripts/rehearse.sh 0.1.0
# 旧版在临时文件夹里，数据、设置、密钥都是假的，不弹窗口，不碰装着的应用。
set -e
cd "${0:A:h}/.."
want=${1:?用法：scripts/rehearse.sh 版本}
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
app="$root/build/darwin-universal/Moon Workspace.app"
unset MOON_PROFILE MOON_RELEASE
GOFLAGS=-tags=moon_production,e2e ./node_modules/.bin/mygo build -skip-dmg -platform darwin/universal -version 0.0.1 -o "$root/build" -sign - > "$root/log" 2>&1 || { cat "$root/log" >&2; exit 1 }

# 旧版只在启动后查一次，GitHub 的公开接口要一分钟才刷新，看得到这一版了再开
list="https://api.github.com/repos/simonwong/moon-workspace/releases?per_page=100&page=1"
for i in {1..12}; do
  curl -fsSL "$list" 2> /dev/null | grep -q "\"tag_name\": *\"v$want\"" && break
  (( i < 12 )) || { echo "GitHub 上还看不到 v$want。" >&2; exit 1 }
  sleep 10
done

home=$root/home
mkdir -p "$home/Library/Application Support/Moon Workspace"
echo '{"automaticDownloads":true}' > "$home/Library/Application Support/Moon Workspace/updater.json"
# 装好会自己退出，见 e2e.go。启动 10 秒后才查，再加上下载
HOME=$home CFFIXED_USER_HOME=$home WORKBENCH_DB=$home/w.db WORKBENCH_RENEW=1 "$app/Contents/MacOS/Moon Workspace" > "$root/log" 2>&1 &
old=$!
( sleep 120; kill $old ) > /dev/null 2>&1 &
timer=$!
wait $old || true
kill $timer 2> /dev/null || true

# 退出以后才换
for i in {1..20}; do
  got=$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist" 2> /dev/null || true)
  [[ $got == $want ]] && break
  sleep 1
done
if [[ $got != $want ]]; then
  echo "没有更新成 $want，现在是 $got：" >&2
  cat "$root/log" "$home/Library/Logs/Moon Workspace/"*(N) >&2
  exit 1
fi
codesign --verify --deep --strict "$app"
xcrun stapler validate -q "$app"
echo "演练过了：0.0.1 更新成了 $got。"
