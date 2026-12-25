// Build-time helper only. Private key bytes travel over pipes, never argv or disk.
import Foundation
import Security

let arguments = CommandLine.arguments
guard arguments.count == 2, ["read", "store"].contains(arguments[1]) else {
    fputs("Usage: mac-signing-keychain.swift read|store\n", stderr)
    exit(2)
}

var query: [String: Any] = [
    kSecClass as String: kSecClassGenericPassword,
    kSecAttrService as String: "com.yifeeeeei.eraofarcane.mac-update-signing",
    kSecAttrAccount as String: "release-v1"
]

let status: OSStatus
if arguments[1] == "store" {
    let data = FileHandle.standardInput.readDataToEndOfFile()
    guard !data.isEmpty else { exit(2) }
    query[kSecValueData as String] = data
    query[kSecAttrLabel as String] = "EraOfArcane Mac update signing key"
    query[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    status = SecItemAdd(query as CFDictionary, nil)
} else {
    query[kSecReturnData as String] = true
    query[kSecMatchLimit as String] = kSecMatchLimitOne
    var result: CFTypeRef?
    status = SecItemCopyMatching(query as CFDictionary, &result)
    if status == errSecSuccess, let data = result as? Data {
        FileHandle.standardOutput.write(data)
    }
}

if status == errSecItemNotFound { exit(44) }
guard status == errSecSuccess else {
    let message = SecCopyErrorMessageString(status, nil) as String? ?? "Keychain operation failed"
    fputs(message + "\n", stderr)
    exit(1)
}
