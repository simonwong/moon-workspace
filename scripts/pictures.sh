#!/bin/sh
# 重画 README 里的图，放进 docs/images。画的是真的界面，用编的数据，不开窗口。要先装 webp（brew install webp）。
set -eu
cd "$(dirname "$0")/.."
command -v cwebp >/dev/null && command -v img2webp >/dev/null || { echo "没有 cwebp，先 brew install webp"; exit 1; }
raw=$(mktemp -d)
trap 'rm -rf "$raw"' EXIT
mkdir -p docs/images

SHOWCASE="$raw" go test -count=1 ./internal/screen -run '^TestShowcase$' &
SHOWCASE="$raw" go test -count=1 ./internal/screen -run '^TestShowcaseFilm$'
wait $!

for name in home plan tasks project chat; do
	for tint in light dark; do
		cwebp -quiet -q 88 -alpha_q 90 -m 6 -resize 1600 0 "$raw/$name-$tint.png" -o "docs/images/$name-$tint.webp"
	done
done

# 涨水一格 90 毫秒，退潮一格 100 毫秒，最后停两秒半
set --
i=0
for f in "$raw"/film-*.png; do
	sips --resampleWidth 1000 "$f" >/dev/null
	i=$((i + 1))
	if [ $i -le 46 ]; then set -- "$@" -d 90 "$f"; else set -- "$@" -d 100 "$f"; fi
done
last=$f
img2webp -loop 0 -lossy -q 72 -m 4 "$@" -d 2500 "$last" -o docs/images/pomo.webp >/dev/null
du -h docs/images/*
