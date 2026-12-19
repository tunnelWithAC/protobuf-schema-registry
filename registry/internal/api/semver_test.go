package api

import "testing"

func TestCompareVersions(t *testing.T) {
	// Each version is lower than the next (semver.org precedence example plus extras).
	ordered := []string{
		"0.1.0", "0.1.1", "0.2.0", "0.10.0",
		"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta",
		"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "2.0.0",
	}
	for i := 0; i < len(ordered)-1; i++ {
		a, b := ordered[i], ordered[i+1]
		if compareVersions(a, b) != -1 || compareVersions(b, a) != 1 {
			t.Errorf("expected %s < %s", a, b)
		}
	}
	if compareVersions("1.0.0+build.1", "1.0.0+build.2") != 0 {
		t.Error("build metadata must not affect precedence")
	}
}
