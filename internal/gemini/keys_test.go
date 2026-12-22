package gemini

import (
	"errors"
	"testing"
)

type broken struct{ err error }

func (b broken) Get() (string, error) { return "", b.err }
func (b broken) Set(string) error     { return b.err }
func (b broken) Delete() error        { return b.err }

func want(t *testing.T, k Keys, key string, err error) {
	t.Helper()
	if got, e := k.Get(); got != key || !errors.Is(e, err) {
		t.Fatalf("得到 %q %v，应为 %q %v", got, e, key, err)
	}
}

func TestSyncedKeyIsSharedAndRemovedEverywhere(t *testing.T) {
	cloud := &memory{}
	a, b := &Synced{Cloud: cloud, Local: &memory{}}, &Synced{Cloud: cloud, Local: &memory{"旧的"}}
	if err := a.Set("新的"); err != nil {
		t.Fatal(err)
	}
	want(t, b, "新的", nil)
	if err := a.Delete(); err != nil {
		t.Fatal(err)
	}
	want(t, b, "", ErrNoKey) // 本机旧的没有冒出来
}

func TestLocalKeyMovesUp(t *testing.T) {
	cloud, local := &memory{}, &memory{"本机的"}
	want(t, &Synced{Cloud: cloud, Local: local}, "本机的", nil)
	if cloud.key != "本机的" || local.key != "" {
		t.Fatalf("云端 %q 本机 %q", cloud.key, local.key)
	}
}

func TestWithoutCloudStaysLocal(t *testing.T) {
	s := &Synced{Cloud: broken{ErrNoCloud}, Local: &memory{}}
	if err := s.Set("本机的"); err != nil {
		t.Fatal(err)
	}
	want(t, s, "本机的", nil)
	if s.Shared() {
		t.Fatal("不该说会同步")
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	want(t, s, "", ErrNoKey)
}

func TestCloudTroubleIsReported(t *testing.T) {
	bad := errors.New("锁着")
	local := &memory{"本机的"}
	s := &Synced{Cloud: broken{bad}, Local: local}
	want(t, s, "", bad)
	if err := s.Set("新的"); !errors.Is(err, bad) || local.key != "本机的" {
		t.Fatalf("%v，本机 %q", err, local.key)
	}
}
