package tunnel

import "testing"

func TestDistributionAccountLimits(t *testing.T) {
	for _, test := range []struct {
		distribution Distribution
		revision     string
		want         int
	}{
		{EngineBuild, "itom-2-0-rc9", 8}, {EngineBuild, "itom-2-0", 0},
		{StandardBuild, "itom-2-0-rc9", 0}, {FieldBuild, "itom-2-0", 8},
	} {
		if got := test.distribution.accountLimit(test.revision); got != test.want {
			t.Fatal(test, got)
		}
	}
	for _, test := range []struct{ available, profile, field, release int }{
		{2, 0, 2, 2}, {6, 0, 6, 6}, {8, 0, 8, 8}, {15, 0, 8, 15}, {20, 16, 8, 16}, {15, 2, 2, 2}, {15, 7, 7, 7},
	} {
		if got := FieldBuild.requestedAccounts(test.available, test.profile); got != test.field {
			t.Fatal(test, got)
		}
		if got := StandardBuild.requestedAccounts(test.available, test.profile); got != test.release {
			t.Fatal(test, got)
		}
	}
}
