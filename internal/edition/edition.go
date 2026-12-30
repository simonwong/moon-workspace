// Package edition 分生产和测试两个版本，决定各自的数据、iCloud 和密钥放在哪。
//
// 只有带 moon_production 标签编译的才是生产版，由 scripts/install.sh 和 scripts/release.sh 打包。
// 其余的都是测试版：mygo dev、直接 mygo build、go run。忘了设什么，也只会落到测试数据上。
package edition

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	production = "Moon Workspace"
	// 改名以前的文件夹，里面也是真数据
	renamed = "my-workspace"
	// Service 是生产版在 iCloud 钥匙串里的名字
	service = "app.moonunder.workspace"
)

// Edition 说明一个版本的东西都放在哪。
type Edition struct {
	Production bool
	// Database 是数据库，旁边是备份
	Database string
	// Old 是改名以前的数据库，只有生产版从那里搬；空的表示不搬
	Old string
	// CloudRoot 是 iCloud 云盘，空的表示不同步；CloudFolder 是里面放快照的文件夹
	CloudRoot, CloudFolder string
	// Service 是 iCloud 钥匙串里的名字。存在本机的那份由系统按应用标识分开
	Service string
}

// Machine 是决定位置要看的东西。
type Machine struct {
	// Dev 表示由 mygo dev 打开
	Dev bool
	// AppData 是 Application Support，Home 是用户文件夹
	AppData, Home string
	Getenv        func(string) string
}

// Of 给出一个版本的位置。测试版可以用 WORKBENCH_DB 和 WORKBENCH_ICLOUD 换地方，但不能指到生产数据上；
// 生产版不看这些变量，永远只有一个地方。
func Of(isProduction bool, m Machine) (Edition, error) {
	drive := filepath.Join(m.Home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	real := filepath.Join(m.AppData, production)
	if isProduction {
		if m.Dev {
			return Edition{}, errors.New("生产版不能用 mygo dev 打开")
		}
		return Edition{
			Production:  true,
			Database:    filepath.Join(real, "workbench.db"),
			Old:         filepath.Join(m.AppData, renamed, "workbench.db"),
			CloudRoot:   drive,
			CloudFolder: filepath.Join(drive, production),
			Service:     service,
		}, nil
	}

	folder := production + " Test"
	if m.Dev {
		folder = production + " Dev"
	}
	e := Edition{Database: filepath.Join(m.AppData, folder, "workbench.db"), Service: service + ".test"}
	if p := m.Getenv("WORKBENCH_DB"); p != "" {
		e.Database = p
	}
	if p := m.Getenv("WORKBENCH_ICLOUD"); p != "" {
		e.CloudRoot, e.CloudFolder = p, filepath.Join(p, production)
	}
	for _, p := range []string{e.Database, e.CloudFolder} {
		for _, keep := range []string{real, filepath.Join(m.AppData, renamed), filepath.Join(drive, production)} {
			if p != "" && within(p, keep) {
				return Edition{}, fmt.Errorf("测试版不能用生产数据：%s", p)
			}
		}
	}
	return e, nil
}

// within 说明 path 是不是 dir 或在它里面。替身照原来的位置算，大小写不分，和磁盘一样。
func within(path, dir string) bool {
	path, dir = strings.ToLower(resolve(path)), strings.ToLower(resolve(dir))
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// resolve 找到真正的位置。还不存在的那几级照写的算。
func resolve(p string) string {
	p, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	up := filepath.Dir(p)
	if up == p {
		return p
	}
	return filepath.Join(resolve(up), filepath.Base(p))
}
