package names

import "testing"

func TestValidate(t *testing.T) {
	for _, ok := range []string{"love", "my-app", "a1b", "abc", "k7m2qx9d"} {
		if err := Validate(ok); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "a", "ab", "-abc", "abc-", "Love", "has space", "a/b", "api", "admin", "dots.dots"} {
		if Validate(bad) == nil {
			t.Errorf("Validate(%q) = nil, want an error", bad)
		}
	}
}

func TestRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		n := Random()
		if err := Validate(n); err != nil {
			t.Fatalf("Random() gave invalid name %q: %v", n, err)
		}
		seen[n] = true
	}
	if len(seen) < 199 {
		t.Errorf("Random() repeated itself too often: %d unique of 200", len(seen))
	}
}
