package gemini

import (
	"errors"
	"sync/atomic"
)

// ErrNoCloud 表示这个版本用不了 iCloud 钥匙串。
var ErrNoCloud = errors.New("用不了 iCloud 钥匙串")

// Synced 把密钥存在 Cloud 里，和其他 Mac 共用一份；用不了时退回只存本机的 Local。
type Synced struct {
	Cloud, Local Keys
	tidied       atomic.Bool
}

func (s *Synced) Get() (string, error) {
	key, err := s.Cloud.Get()
	switch {
	case err == nil:
		// 本机留着旧的，别的 Mac 移除密钥以后它会冒出来
		if !s.tidied.Swap(true) {
			_ = s.Local.Delete()
		}
		return key, nil
	case errors.Is(err, ErrNoCloud):
		return s.Local.Get()
	case !errors.Is(err, ErrNoKey):
		return "", err
	}
	// 以前只存在本机的，搬上去；没搬成就先用着，下次再搬
	if key, err = s.Local.Get(); err == nil && s.Cloud.Set(key) == nil {
		_ = s.Local.Delete()
	}
	return key, err
}

func (s *Synced) Set(key string) error {
	err := s.Cloud.Set(key)
	if errors.Is(err, ErrNoCloud) {
		return s.Local.Set(key)
	}
	if err == nil {
		_ = s.Local.Delete()
	}
	return err
}

// Delete 两处都删，其他 Mac 上的也会跟着没有。
func (s *Synced) Delete() error {
	err := s.Cloud.Delete()
	if errors.Is(err, ErrNoCloud) {
		err = nil
	}
	return errors.Join(err, s.Local.Delete())
}

// Shared 说明密钥会不会同步。
func (s *Synced) Shared() bool {
	_, err := s.Cloud.Get()
	return !errors.Is(err, ErrNoCloud)
}

// Shared 说明密钥会不会同步到其他 Mac。
func (g *Gemini) Shared() bool {
	s, ok := g.keys.(interface{ Shared() bool })
	return ok && s.Shared()
}
