package main

import "testing"

func TestEscape(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/BurntSushi/toml":         "github.com/!burnt!sushi/toml",
		"golang.org/x/net":                   "golang.org/x/net",
		"v0.0.0-20250503011706-39ed1f5ac29c": "v0.0.0-20250503011706-39ed1f5ac29c",
	} {
		if got := escape(in); got != want {
			t.Errorf("escape(%q) = %q, quería %q", in, got, want)
		}
	}
}

func TestAllows(t *testing.T) {
	cases := []struct {
		list []string
		v    string
		want bool
	}{
		{nil, "linux", true},
		{[]string{"linux"}, "linux", true},
		{[]string{"darwin", "win32"}, "linux", false},
		{[]string{"!win32"}, "linux", true},
		{[]string{"!linux"}, "linux", false},
		{[]string{"x64"}, "x64", true},
		{[]string{"arm64"}, "x64", false},
	}
	for _, c := range cases {
		if got := allows(c.list, c.v); got != c.want {
			t.Errorf("allows(%v, %q) = %v, quería %v", c.list, c.v, got, c.want)
		}
	}
}
