//go:build moon_production && !e2e

package main

// 只有 scripts/install.sh 和 scripts/release.sh 打包时带这个标签，见 internal/edition
const production = true
