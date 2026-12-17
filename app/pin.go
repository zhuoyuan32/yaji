package main

// readPin reports whether the note at path carries the original's pin
// attribute; either its current bundle-id key or the legacy one counts.
func readPin(path string) bool {
	for _, key := range []string{pinKey, legacyPinKey} {
		buf := make([]byte, 1)
		n, err := getxattr(path, key, buf)
		if err == nil && n >= 1 {
			return buf[0] != 0
		}
	}
	return false
}

// writePin sets or clears the pin attribute, as Note.addPin/removePin do.
func writePin(path string, pinned bool) error {
	if pinned {
		return setxattr(path, pinKey, []byte{1})
	}
	// The original leaves the attribute at false; clearing it keeps the file
	// tidy and still reads as unpinned.
	if err := removexattr(path, pinKey); err != nil && !isNoAttr(err) {
		return err
	}
	if err := removexattr(path, legacyPinKey); err != nil && !isNoAttr(err) {
		return err
	}
	return nil
}
