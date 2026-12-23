package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/egoist/mygo"
)

const maxLog = 1 << 20

// keepLog 把日志写进 ~/Library/Logs/<应用名>/app.log。从访达打开的应用，标准错误没人看得见。
// 满 1 MB 换一份，只留上一份。Go 崩溃时的记录由 MyGo 写在旁边的 crash.log。
func keepLog() {
	if mygo.IsDev() || !mygo.App.IsPackaged() || os.Getenv("MYGO_GENERATE") != "" {
		return
	}
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return
	}
	f, err := openLog(filepath.Join(dir, "app.log"), maxLog)
	if err != nil {
		log.Print(err)
		return
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	log.Printf("打开 %s %s（%s）", mygo.App.Name(), mygo.App.Version(), build())
}

func openLog(path string, max int64) (*os.File, error) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > max {
		if err := os.Rename(path, path+".1"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
}

// build 说明这个应用是从哪次提交打包的，末尾的 + 表示还有没提交的改动。
func build() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return revision(info.Settings)
}

func revision(from []debug.BuildSetting) (at string) {
	dirty := ""
	for _, s := range from {
		switch {
		case s.Key == "vcs.revision":
			at = s.Value[:min(7, len(s.Value))]
		case s.Key == "vcs.modified" && s.Value == "true":
			dirty = "+"
		}
	}
	if at == "" {
		return ""
	}
	return at + dirty
}
