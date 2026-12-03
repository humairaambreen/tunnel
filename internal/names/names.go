// Package names creates and checks tunnel names, the "love" in
// mytunnel.vercel.app/love.
package names

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
)

const (
	alphabet  = "abcdefghjkmnpqrstuvwxyz23456789" // no i, l, o, 0, 1: easy to misread
	randomLen = 8
)

var valid = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$`)

// Words that would collide with site pages or look official.
var reserved = map[string]bool{
	"admin": true, "api": true, "assets": true, "config": true, "favicon": true,
	"health": true, "install": true, "robots": true, "static": true, "status": true,
	"tunnel": true, "www": true, "relay": true, "login": true, "support": true,
}

// Validate reports why a name cannot be used, or nil if it can.
func Validate(name string) error {
	if !valid.MatchString(name) {
		return fmt.Errorf("name %q must be 3-32 characters: lowercase letters, digits and dashes, not starting or ending with a dash", name)
	}
	if reserved[name] {
		return fmt.Errorf("name %q is reserved", name)
	}
	return nil
}

// Random returns an unguessable-enough 8 character name such as "k7m2qx9d".
func Random() string {
	max := big.NewInt(int64(len(alphabet)))
	out := make([]byte, randomLen)
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err) // the OS random source failing is not recoverable
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out)
}
