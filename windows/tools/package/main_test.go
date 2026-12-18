package main

import "testing"

func TestWindowsVersion(t *testing.T) {
	for _, version := range []string{"1.3.0", "0.0.1", "65535.23.123"} {
		if got, err := windowsVersion(version); err != nil || got != version+".0" {
			t.Fatalf("%q: got %q, %v", version, got, err)
		}
	}
	for _, version := range []string{"", "1.3", "v1.3.0", "1.3.0.0", "1.3.0-beta", "1.03.0", "65536.0.0", "1.-2.3", "1.2.3\n4.5.6"} {
		if _, err := windowsVersion(version); err == nil {
			t.Errorf("accepted %q", version)
		}
	}
}
