//go:build darwin

package main

import (
	"errors"
	"os/exec"
	"strings"
)

// keychainPassword reads the WebDAV password from the login keychain, under the
// service and account the original writes (WebDAVSyncManager's writeKeychain).
func keychainPassword(service, account string) (string, error) {
	out, err := exec.Command("/usr/bin/security",
		"find-generic-password", "-s", service, "-a", account, "-w").Output()
	if err != nil {
		return "", errors.New("钥匙串里没有已保存的密码")
	}
	return strings.TrimSpace(string(out)), nil
}

// setKeychainPassword stores or replaces the password, as SecItemUpdate then
// SecItemAdd do, without printing it anywhere.
func setKeychainPassword(service, account, password string) error {
	// -U updates an existing item instead of adding a duplicate.
	cmd := exec.Command("/usr/bin/security",
		"add-generic-password", "-U", "-s", service, "-a", account, "-w", password)
	cmd.Stdin = nil
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New("无法写入钥匙串：" + strings.TrimSpace(string(out)))
	}
	return nil
}
