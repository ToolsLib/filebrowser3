package cmd

import (
	"os"
	"os/user"
	"runtime"
	"strings"
	"unicode"
)

// Flag names are camelCase or dotted names. Keep the existing FB_* spelling,
// including acronym and number boundaries, without a general string library.
func environmentKey(name string) string {
	runes := []rune(name)
	var key strings.Builder
	separator := false
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			separator = key.Len() > 0
			continue
		}
		if i > 0 && !separator {
			previous := runes[i-1]
			separator = (unicode.IsDigit(r) != unicode.IsDigit(previous)) ||
				(unicode.IsUpper(r) && (unicode.IsLower(previous) ||
					(unicode.IsUpper(previous) && i+1 < len(runes) && unicode.IsLower(runes[i+1]))))
		}
		if separator && key.Len() > 0 {
			key.WriteByte('_')
		}
		separator = false
		key.WriteRune(unicode.ToUpper(r))
	}
	return key.String()
}

func homeDirectory() (string, error) {
	// Retain the old helper's HOME precedence, including on Windows.
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	home, err := os.UserHomeDir()
	if err == nil {
		return home, nil
	}
	if runtime.GOOS == "windows" {
		drive, path := os.Getenv("HOMEDRIVE"), os.Getenv("HOMEPATH")
		if drive != "" && path != "" {
			return drive + path, nil
		}
		return "", err
	}
	// Use the account database instead of spawning getent/dscl/a shell when
	// HOME is absent. This also works in containers without those commands.
	if current, lookupErr := user.Current(); lookupErr == nil && current.HomeDir != "" {
		return current.HomeDir, nil
	}
	return "", err
}
