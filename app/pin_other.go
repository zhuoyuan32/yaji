//go:build !darwin

package main

import "errors"

// Extended attributes are a macOS convention here, as the original's pins are;
// other platforms have no pin attribute to read or write.
const (
	pinKey       = "com.zhuozhirong.yaji.pin"
	legacyPinKey = "com.tw93.miaoyan.pin"
)

var errNoXattr = errors.New("此平台尚未启用扩展属性")

func isNoAttr(err error) bool { return false }

func getxattr(path, name string, dest []byte) (int, error) { return 0, errNoXattr }
func setxattr(path, name string, value []byte) error       { return errNoXattr }
func removexattr(path, name string) error                  { return errNoXattr }
