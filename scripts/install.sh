#!/bin/zsh
# 打包并装进“应用程序”：
#   bun run install:mac    生产版 Moon Workspace，用真的数据
#   bun run install:test   测试版 Moon Workspace Test，数据、密钥、设置都是另一份，两个可以同时开
# 每次都用同一张证书签名，重装以后系统才认得是同一个应用，不会再问钥匙串和 iCloud 的权限。
set -e
cd "${0:A:h}/.."
case "${1:-production}" in
  production) name="Moon Workspace" bundle=app.moonunder.workspace tags=moon_production ;;
  test) name="Moon Workspace Test" bundle=app.moonunder.workspace.test tags= ;;
  *) echo "用法：scripts/install.sh [production|test]" >&2; exit 2 ;;
esac
app="$name.app"
# 后面带 mcp 的是别的 AI 启动的，没有窗口也不碰数据，不算开着；它用着旧的，等那个 AI 重开才换新的
if [[ -z $MOON_BUILD_ONLY ]] && pgrep -qf "/Applications/$app/Contents/MacOS/$name\$"; then
  echo "$name 正开着，先退出再装。" >&2
  exit 1
fi
# 描述文件过期后系统不让应用打开，所以剩不到 30 天就先停下。测试版不同步密钥，用不着
profile=signing/moon.provisionprofile
if [[ -z $tags ]]; then
  unset MOON_PROFILE
elif [[ -f $profile ]]; then
  until=$(security cms -D -i $profile | plutil -extract ExpirationDate raw -)
  if (( $(date -juf "%Y-%m-%dT%H:%M:%SZ" "$until" +%s) - $(date +%s) < 30 * 86400 )); then
    echo "描述文件 $until 到期，先运行 scripts/profile.sh 换一份。" >&2
    exit 1
  fi
  export MOON_PROFILE=$profile
  # 钥匙串分组前面要带团队编号，从描述文件里读
  team=$(security cms -D -i $profile | plutil -extract TeamIdentifier.0 raw -)
  mkdir -p build
  sed "s/\$(AppIdentifierPrefix)/$team./" signing/keychain.entitlements > build/keychain.entitlements
else
  echo "没有描述文件：密钥只存在这台 Mac。要同步就先运行 scripts/profile.sh。"
fi
id=$(security find-identity -v -p codesigning | grep "Apple Development" | grep -v REVOKED | awk 'NR==1 {print $2}')
if [[ -z $id ]]; then
  echo "没有找到开发证书，用临时签名：重装后系统会再问一次权限。"
  unset MOON_PROFILE
fi
# 只认这里定的标签，外面设过的不算
export GOFLAGS=${tags:+-tags=$tags}
./node_modules/.bin/mygo build -skip-dmg -sign "${id:--}"
built="build/${1:-production}/darwin-$(uname -m | sed s/x86_64/amd64/)/$app"

# 装之前再对一次：名字、标识和编译标签要是同一个版本的，不然会用错数据
[[ $(plutil -extract CFBundleIdentifier raw "$built/Contents/Info.plist") == $bundle ]] || { echo "应用标识不是 $bundle，没有装。" >&2; exit 1; }
marked=$(go version -m "$built/Contents/MacOS/$name" | grep -c "[=,]moon_production" || true)
[[ $marked == ${${tags:+1}:-0} ]] || { echo "编译标签和 $name 对不上，没有装。" >&2; exit 1; }
codesign --verify --deep --strict "$built"
if [[ -n $MOON_BUILD_ONLY ]]; then
  echo "只打包：$built"
  exit
fi

new="/Applications/.$app.new"
rm -rf "$new"
ditto "$built" "$new"
codesign --verify --deep --strict "$new"
rm -rf "/Applications/$app"
mv "$new" "/Applications/$app"
echo "装好了：/Applications/$app"
