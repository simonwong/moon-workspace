#!/bin/zsh
# 全部检查，都在后台跑，不弹窗：bun run check
# 互不相干的同时跑；界面检查里要量速度，放在最后单独跑。
cd "${0:A:h}/.."
logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
typeset -A pids
step() {
  local name=$1; shift
  "$@" > "$logs/$name" 2>&1 &
  pids[$name]=${!}
}
step 类型 ./node_modules/.bin/tsc --noEmit
step 规则和存取 bun test ./tests/domain.test.ts ./tests/upgrade.test.ts ./tests/turn.test.ts ./tests/plan.test.ts ./tests/today.test.ts ./tests/memo.test.ts ./tests/store.test.ts
step 对话 bun test --timeout 6000 ./tests/ai.test.ts ./tests/look.test.ts
for i in 1 2 3; do step 随机操作-$i env RUNS=${RUNS:-2000} PART=$i/3 bun test ./tests/properties.test.ts; done
step Go-vet sh -c 'go vet ./... && go vet -tags e2e . && go vet -tags moon_production . && test -z "$(gofmt -l .)"'
step Go-test go test -count=1 -race -timeout 60s ./...
bad=0
for name in ${(k)pids}; do
  if wait $pids[$name]; then echo "过了  $name"
  else bad=1; echo "没过  $name"; tail -40 "$logs/$name"; fi
done
bun tests/ui/run.ts || bad=1
exit $bad
