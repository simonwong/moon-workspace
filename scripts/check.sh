#!/bin/zsh
# 全部检查，都在后台跑，不弹窗：bun run check
# 互不相干的同时跑；要量速度的放在最后单独跑。
# 界面和规则都在 Go 里。src/ 是换之前的网页版，还留着当对照：两边做一样的事，结果要一样。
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

step 类型 ./node_modules/.bin/tsc --noEmit
step 规则和存取 bun test ./tests/domain.test.ts ./tests/upgrade.test.ts ./tests/turn.test.ts ./tests/plan.test.ts ./tests/today.test.ts ./tests/memo.test.ts ./tests/store.test.ts
step 对话 bun test --timeout 6000 ./tests/ai.test.ts ./tests/look.test.ts
for i in 1 2 3; do step 随机操作-$i env RUNS=${RUNS:-2000} PART=$i/3 bun test ./tests/properties.test.ts; done
step Go-vet sh -c 'go vet ./... && go vet -tags e2e . && go vet -tags moon_production . && test -z "$(gofmt -l .)"'
step Go-test go test -count=1 -race -timeout 90s $(go list ./... | grep -v internal/screen)
finish

# 第二批。一起跑会把机器占满，有的测试就等不及
# 界面的测试最多，分几份跑
step 界面-摆放 go test -count=1 -race -timeout 120s ./internal/screen -run 'Hard|OneScreen|MoonClear'
step 界面-别的 go test -count=1 -race -timeout 120s ./internal/screen -skip 'Hard|OneScreen|MoonClear'
step 对照-规则 sh -c "bun tests/parity/make.ts $logs/rules.jsonl ${PAIRS:-120} && PARITY=$logs/rules.jsonl go test -count=1 ./internal/domain -run Parity"
step 对照-AI sh -c "bun tests/parity/ai.ts $logs/ai.jsonl 40 && PARITY_AI=$logs/ai.jsonl go test -count=1 ./internal/assistant -run Parity"
finish
SPEED=1 go test -count=1 ./internal/screen -run Speed || bad=1
bun tests/ui/run.ts || bad=1
exit $bad
