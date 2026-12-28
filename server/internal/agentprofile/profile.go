// Package agentprofile validates self-reported external controller labels.
package agentprofile

import (
	"errors"
	"regexp"
	"strings"
)

var valid = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$`)

// Empty means an ordinary connection. Labels never select a server bot policy.
func Normalize(declared bool, profile string) (string, error) {
	if !declared {
		if profile != "" {
			return "", errors.New("bot_profile requires is_bot=true")
		}
		return "", nil
	}
	if profile == "" {
		return "external", nil
	}
	if !valid.MatchString(profile) {
		return "", errors.New("bot_profile must be 1-32 ASCII letters, digits, _ or -, starting with a letter or digit")
	}
	return strings.ToLower(profile), nil
}
