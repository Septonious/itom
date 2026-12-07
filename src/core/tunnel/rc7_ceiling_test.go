package tunnel

import (
	"fmt"
	"testing"
)

func TestRC7SessionCeilingAdmission(t *testing.T) {
	for _, n := range []int{8, 15} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			a := &sessionAdmission{limit: 3, owners: map[string]int{}}
			for i := 0; i < n; i++ {
				a.accounts = append(a.accounts, fmt.Sprintf("a%02d", i))
			}
			r, err := a.acquire("u")
			if err != nil {
				t.Fatal(err)
			}
			defer r()
			a.setCeiling("u", 3)
			if len(a.grant("u")) != 3 {
				t.Fatal(a.grant("u"))
			}
			other, err := a.acquire("v")
			if err != nil {
				t.Fatal(err)
			}
			defer other()
			if len(a.grant("u")) != 3 {
				t.Fatal("rebalancing ignored cap")
			}
			next, err := a.acquire("u")
			if err != nil {
				t.Fatal(err)
			}
			defer next()
			if len(a.grant("u")) != 3 {
				t.Fatal("candidate modified live cap")
			}
			r()
			a.setCeiling("u", 4)
			if len(a.grant("u")) != 4 {
				t.Fatal("replacement cap not applied")
			}
			next()
			other()
			fresh, err := a.acquire("u")
			if err != nil {
				t.Fatal(err)
			}
			defer fresh()
			if len(a.grant("u")) != (n+1)/2 {
				t.Fatal("stale ceiling")
			}
		})
	}
}
