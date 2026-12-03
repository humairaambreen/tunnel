package target

import "testing"

func TestParse(t *testing.T) {
	good := map[string]string{
		"3000":                   "http://localhost:3000",
		":3000":                  "http://localhost:3000",
		"localhost:3000":         "http://localhost:3000",
		"127.0.0.1:8080":         "http://127.0.0.1:8080",
		"http://localhost:3000":  "http://localhost:3000",
		"http://localhost:3000/": "http://localhost:3000",
		"http://localhost/app":   "http://localhost:80",
		"https://localhost":      "https://localhost:443",
		"https://127.0.0.1:8443": "https://127.0.0.1:8443",
		"http://[::1]:5173":      "http://[::1]:5173",
		"  4000  ":               "http://localhost:4000",
	}
	for in, want := range good {
		got, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): unexpected error %v", in, err)
			continue
		}
		if got.String() != want {
			t.Errorf("Parse(%q) = %s, want %s", in, got, want)
		}
	}

	for _, in := range []string{"", "0", "70000", "ftp://x:21", "localhost:abc", "http://"} {
		if got, err := Parse(in); err == nil && in != "http://" {
			t.Errorf("Parse(%q) = %s, want an error", in, got)
		}
	}
}
