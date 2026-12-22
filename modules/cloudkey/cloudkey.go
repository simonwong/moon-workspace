// Package cloudkey 把密钥存进 iCloud 钥匙串，由系统加密后同步到同一个 Apple 账号的其他 Mac。
// MyGo 自带的 Secrets 只存本机。实现在 swift/。
package cloudkey

import "github.com/egoist/mygo/native"

var (
	// ErrNotFound 表示没有存过。
	ErrNotFound = native.NewError("notFound")
	// ErrNotAllowed 表示这个版本没有用 iCloud 钥匙串的权限：没带描述文件，例如开发版。
	ErrNotAllowed = native.NewError("notAllowed")
)

// Keychain 是会同步的那部分钥匙串，按 service 和 account 找。
//
//mygo:native
type Keychain interface {
	Get(service, account string) (string, error)
	Set(service, account, value string) error
	// Delete 会把其他 Mac 上的也删掉。没有存过不算错。
	Delete(service, account string) error
}
