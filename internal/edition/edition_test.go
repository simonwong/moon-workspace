package edition

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func machine(t *testing.T, env map[string]string) Machine {
	t.Helper()
	home := t.TempDir()
	m := Machine{Home: home, AppData: filepath.Join(home, "Library", "Application Support"), Getenv: func(k string) string { return env[k] }}
	for _, d := range []string{filepath.Join(m.AppData, "Moon Workspace"), filepath.Join(m.AppData, "my-workspace"), filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs", "Moon Workspace")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func must(t *testing.T, production bool, m Machine) Edition {
	t.Helper()
	e, err := Of(production, m)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEditionsShareNothing(t *testing.T) {
	m := machine(t, nil)
	dev := m
	dev.Dev = true
	all := []Edition{must(t, true, m), must(t, false, m), must(t, false, dev)}
	seen := map[string]int{}
	for i, e := range all {
		for _, p := range []string{filepath.Dir(e.Database), e.CloudFolder} {
			if j, ok := seen[p]; ok && p != "" {
				t.Errorf("%d 和 %d 都用 %s", j, i, p)
			}
			seen[p] = i
		}
		if i > 0 && (e.Service == all[0].Service || e.Old != "" || e.CloudRoot != "" || e.Production) {
			t.Errorf("测试版碰到了生产的东西：%+v", e)
		}
	}
}

func TestProductionIgnoresOverrides(t *testing.T) {
	m := machine(t, map[string]string{"WORKBENCH_DB": "/tmp/a.db", "WORKBENCH_ICLOUD": "/tmp/icloud"})
	plain := m
	plain.Getenv = func(string) string { return "" }
	if got, want := must(t, true, m), must(t, true, plain); got != want {
		t.Errorf("得到 %+v，想要 %+v", got, want)
	}
	m.Dev = true
	if _, err := Of(true, m); err == nil {
		t.Error("生产版不该能用 mygo dev 打开")
	}
}

func TestTestEditionRefusesProductionData(t *testing.T) {
	env := map[string]string{}
	m := machine(t, env)
	real := filepath.Join(m.AppData, "Moon Workspace")
	drive := filepath.Join(m.Home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	link := filepath.Join(m.Home, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ key, path string }{
		{"WORKBENCH_DB", filepath.Join(real, "workbench.db")},
		{"WORKBENCH_DB", filepath.Join(real, "backups", "new", "a.db")},
		{"WORKBENCH_DB", filepath.Join(strings.ToUpper(real), "workbench.db")},
		{"WORKBENCH_DB", filepath.Join(link, "workbench.db")},
		{"WORKBENCH_DB", filepath.Join(m.AppData, "Moon Workspace Test", "..", "my-workspace", "workbench.db")},
		{"WORKBENCH_ICLOUD", drive},
	} {
		clear(env)
		env[c.key] = c.path
		if e, err := Of(false, m); err == nil {
			t.Errorf("%s=%s 应该拒绝，得到 %+v", c.key, c.path, e)
		}
	}
	clear(env)
	env["WORKBENCH_DB"], env["WORKBENCH_ICLOUD"] = filepath.Join(m.Home, "Moon Workspace 2", "a.db"), filepath.Join(m.Home, "icloud")
	if e := must(t, false, m); e.Database != env["WORKBENCH_DB"] || e.CloudRoot != env["WORKBENCH_ICLOUD"] {
		t.Errorf("别的地方应该能用：%+v", e)
	}
}
