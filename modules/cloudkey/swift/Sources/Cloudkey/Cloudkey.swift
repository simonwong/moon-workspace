import Foundation
import Security

func makeKeychain() throws -> any Keychain { CloudKeychain() }

final class CloudKeychain: Keychain {
    /// 没有权限时系统读不到也只说“没找到”，所以先自己看一眼
    private static let allowed: Bool = {
        guard let me = SecTaskCreateFromSelf(nil) else { return false }
        return SecTaskCopyValueForEntitlement(me, "keychain-access-groups" as CFString, nil) != nil
    }()

    /// 只找会同步的那些，不碰本机钥匙串里的同名条目
    private func query(_ service: String, _ account: String) throws -> [String: Any] {
        guard Self.allowed else { throw CloudkeyError.notAllowed }
        return [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecAttrSynchronizable as String: true,
            kSecUseDataProtectionKeychain as String: true,
        ]
    }

    private func check(_ status: OSStatus) throws {
        switch status {
        case errSecSuccess: return
        case errSecItemNotFound: throw CloudkeyError.notFound
        case errSecMissingEntitlement: throw CloudkeyError.notAllowed
        default:
            let why = SecCopyErrorMessageString(status, nil) as String? ?? "未知错误"
            throw NSError(domain: NSOSStatusErrorDomain, code: Int(status), userInfo: [NSLocalizedDescriptionKey: "iCloud 钥匙串：\(why)（\(status)）"])
        }
    }

    func get(service: String, account: String) throws -> String {
        var q = try query(service, account)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var found: CFTypeRef?
        try check(SecItemCopyMatching(q as CFDictionary, &found))
        guard let data = found as? Data, let value = String(data: data, encoding: .utf8) else { throw CloudkeyError.notFound }
        return value
    }

    func set(service: String, account: String, value: String) throws {
        let data: [String: Any] = [kSecValueData as String: Data(value.utf8)]
        var status = SecItemUpdate(try query(service, account) as CFDictionary, data as CFDictionary)
        if status == errSecItemNotFound {
            var item = try query(service, account).merging(data) { $1 }
            item[kSecAttrLabel as String] = service
            // 带 ThisDeviceOnly 的不会同步
            item[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
            status = SecItemAdd(item as CFDictionary, nil)
        }
        try check(status)
    }

    func delete(service: String, account: String) throws {
        let status = SecItemDelete(try query(service, account) as CFDictionary)
        if status != errSecItemNotFound { try check(status) }
    }
}
