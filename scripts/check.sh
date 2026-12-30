#!/bin/zsh
# 全部检查，都在后台跑，不弹窗：bun run check
# 互不相干的同时跑；要量速度的放在最后单独跑。
# 规则和对话照着录像逐步核对；有意改了规则要重录，见 internal/recorded。
cd "${0:A:h}/.."
logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
typeset -A pids
bad=0
step() {
  local name=$1; shift
  "$@" > "$logs/$name" 2>&1 &
  pids[$name]=${!}
}
# finish 等这一批都跑完
finish() {
  local name
  for name in ${(k)pids}; do
    if wait $pids[$name]; then echo "过了  $name"
    else bad=1; echo "没过  $name"; tail -40 "$logs/$name"; fi
  done
  pids=()
}

step Go-vet sh -c 'go vet ./... && go vet -tags e2e . && go vet -tags moon_production . && test -z "$(gofmt -l .)"'
step Go-test go test -count=1 -race -timeout 90s $(go list ./... | grep -v internal/screen)
finish

# 第二批。一起跑会把机器占满，有的测试就等不及
# 界面的测试最多，分几份跑
step 界面-摆放 go test -count=1 -race -timeout 120s ./internal/screen -run 'Hard|OneScreen|MoonClear'
# 逐段量字压在海上看不看得清，一个就要一分钟，单独跑
step 界面-看得清 go test -count=1 -race -timeout 150s ./internal/screen -run SeaRead
step 界面-别的 go test -count=1 -race -timeout 120s ./internal/screen -skip 'Hard|OneScreen|MoonClear|SeaRead'
finish
SPEED=1 go test -count=1 ./internal/screen -run Speed || bad=1
exit $bad
