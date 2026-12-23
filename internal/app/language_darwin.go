package app

import (
	"github.com/ebitengine/purego/objc"
)

// ownLanguage is the language System Settings has for this app alone, or
// "" to follow the system's: AppleLanguages in the app's own defaults,
// apart from the global one, which reading the defaults as usual would
// give in its place.
func ownLanguage() string {
	str := func(s string) objc.ID {
		return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	id := objc.ID(objc.GetClass("NSBundle")).Send(objc.RegisterName("mainBundle")).Send(objc.RegisterName("bundleIdentifier"))
	if id == 0 {
		return "" // run from the command line, not from a bundle
	}
	defaults := objc.ID(objc.GetClass("NSUserDefaults")).Send(objc.RegisterName("standardUserDefaults"))
	langs := defaults.Send(objc.RegisterName("persistentDomainForName:"), id).Send(objc.RegisterName("objectForKey:"), str("AppleLanguages"))
	if langs == 0 || !objc.Send[bool](langs, objc.RegisterName("isKindOfClass:"), objc.ID(objc.GetClass("NSArray"))) {
		return ""
	}
	first := langs.Send(objc.RegisterName("firstObject"))
	if first == 0 || !objc.Send[bool](first, objc.RegisterName("isKindOfClass:"), objc.ID(objc.GetClass("NSString"))) {
		return ""
	}
	return objc.Send[string](first, objc.RegisterName("UTF8String"))
}
