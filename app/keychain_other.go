//go:build !darwin

package main

import "errors"

var errNoKeychain = errors.New("此平台尚未接入系统钥匙串")

func keychainPassword(service, account string) (string, error) { return "", errNoKeychain }
func setKeychainPassword(service, account, password string) error {
	return errNoKeychain
}
