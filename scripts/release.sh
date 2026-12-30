#!/bin/zsh
# 发布 package.json 里写的那个版本到 GitHub：bun run release
# 先改好版本和 CHANGELOG.md，提交并推送。步骤和原因见 docs/release.md。
set -e
cd "${0:A:h}/.."
repo=simonwong/moon-workspace
version=$(plutil -extract version raw package.json)
tag=v$version
stop() { echo "$1" >&2; exit 1 }

[[ -z $(git status --porcelain) ]] || stop "还有没提交的改动。"
git fetch -q origin main
[[ $(git rev-parse HEAD) == $(git rev-parse origin/main) ]] || stop "现在的提交不是 GitHub 上 main 的最新一个，先推送。"
notes=$(awk -v v="$version" '/^## /{on = $2 == v; next} on' CHANGELOG.md)
[[ -n ${notes//[[:space:]]/} ]] || stop "CHANGELOG.md 里没有 $version 这一节。"
[[ -f "$HOME/Library/Application Support/mygo/update-keys/mygo-update.key" ]] || stop "没有给更新签名的私钥，从密码管理器里取回来，见 docs/release.md。"
source scripts/signing.sh
[[ -n $MOON_PROFILE && -n $id ]] || stop "没有描述文件或开发证书，先运行 scripts/profile.sh。"
# 上次没发完的留着草稿或预发布，重来就先删掉；正式发过的不能动
state=$(gh release view $tag --repo $repo --json isDraft,isPrerelease --jq '.isDraft or .isPrerelease' 2> /dev/null || true)
[[ $state != false ]] || stop "$tag 已经发过了，换一个版本。"

scripts/check.sh

mkdir -p build
rm -rf build/release
scripts/licenses.sh build/THIRD_PARTY_LICENSES.txt
if [[ $state == true ]]; then
  gh release delete $tag --repo $repo --yes
  # 草稿还没有标签，预发布的有
  [[ -z $(git ls-remote origin refs/tags/$tag) ]] || git push -q origin ":refs/tags/$tag"
fi
gh release create $tag --repo $repo --draft --target "$(git rev-parse HEAD)" --title "Moon Workspace $version" --notes "$notes"
# 签名和公证在打包中间做，见 scripts/notarize.sh
MOON_RELEASE=1 GOFLAGS=-tags=moon_production ./node_modules/.bin/mygo build -platform darwin/universal -sign - -upload

app="build/release/darwin-universal/Moon Workspace.app"
[[ $(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist") == $version ]] || stop "打出来的不是 $version。"
[[ $(go version -m "$app/Contents/MacOS/Moon Workspace") == *moon_production* ]] || stop "打出来的不是生产版。"
archs=$(lipo -archs "$app/Contents/MacOS/Moon Workspace")
[[ $archs == *arm64* && $archs == *x86_64* ]] || stop "少了一种芯片。"
codesign --verify --deep --strict "$app"
spctl --assess --type execute "$app"

# 预发布的不会推给装着的应用。演练更新成功了再转正
gh release edit $tag --repo $repo --draft=false --prerelease > /dev/null
scripts/rehearse.sh $version
gh release edit $tag --repo $repo --prerelease=false --latest > /dev/null

# 从外面看一遍，GitHub 换过来要一会儿
feed=https://github.com/$repo/releases/latest/download/update-darwin-universal.json
for i in {1..12}; do
  live=$(curl -fsSL "$feed" 2> /dev/null | plutil -extract version raw - 2> /dev/null || true)
  [[ $live == $version ]] && break
  sleep 5
done
[[ $live == $version ]] || stop "发布了，但更新地址给出的还是“$live”，过一会儿再看：$feed"
git fetch -q --tags origin
echo "发布好了：https://github.com/$repo/releases/tag/$tag"
