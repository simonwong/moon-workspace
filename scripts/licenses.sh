#!/bin/zsh
# 把编进应用的别人的代码和各自的许可证抄成一份，跟着发布的应用一起给出去：scripts/licenses.sh 写到哪
set -e
out=${1:A}
cd "${0:A:h}/.."
{
  cat LICENSE
  print "\n----\n"
  cat THIRD_PARTY.md
  print "\n----\n\nGo\n"
  # Homebrew 把它放在上一级
  root=$(go env GOROOT)
  cat "$root/LICENSE" 2> /dev/null || cat "$root/../LICENSE"
  go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' . | sort -u | while read -r name version dir; do
    files=($dir/(LICENSE|COPYING|NOTICE)*(N))
    (( $#files )) || { echo "$name 没有许可证，看看能不能带。" >&2; exit 1 }
    print "\n----\n\n$name $version\n"
    cat $files
  done
} > "$out"
