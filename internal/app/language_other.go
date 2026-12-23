//go:build !darwin

package app

// ownLanguage is the language the system has for this app alone, which
// only macOS has.
func ownLanguage() string { return "" }
