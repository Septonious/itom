package strictjson

import (
	"strings"
	"testing"
)

type sample struct {
	Count uint64
	Items []struct{ ID uint64 }
}

func TestDecodeValid(t *testing.T) {
	var v sample
	raw := `{"Count":18446744073709551615,"Items":[{"ID":1},{"ID":2}]}`
	if err := Decode(strings.NewReader(raw), int64(len(raw)), &v); err != nil || v.Count != ^uint64(0) || len(v.Items) != 2 {
		t.Fatal(v, err)
	}
}
func TestDecodeAmbiguousAndInvalid(t *testing.T) {
	cases := []string{`{"Count":1,"count":2}`, `{"Count":1,"\u0043ount":2}`, `{"Items":[{"ID":1,"id":2}]}`, `{"Count":1,"Unknown":2}`, `{"Count":1} {}`, `null`, `[]`, `{"Count":-1}`, `{"Count":1`, `{"Count":"x"}`, `{"Items":[`, `{"Count":1,"Ｃount":2}`, `{"Count":1,"Items":` + strings.Repeat("[", 65) + strings.Repeat("]", 65) + `}`, "{\"Count\":1,\"\xff\":2}"}
	for _, raw := range cases {
		var v sample
		if err := Decode(strings.NewReader(raw), 4096, &v); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
func TestDecodeByteBound(t *testing.T) {
	var v sample
	if err := Decode(strings.NewReader(`{"Count":1}`), 10, &v); err == nil {
		t.Fatal("oversize accepted")
	}
	if err := Decode(strings.NewReader(`{}`), 0, &v); err == nil {
		t.Fatal("invalid limit accepted")
	}
}

func TestDecodeDoesNotMutateDestinationOnFailure(t *testing.T) {
	v := sample{Count: 9}
	for _, raw := range []string{`{"Count":2,"Unknown":3}`, `{"Count":2,"Items":[{"ID":"bad"}]}`} {
		if err := Decode(strings.NewReader(raw), 4096, &v); err == nil || v.Count != 9 || v.Items != nil {
			t.Fatal(v, err)
		}
	}
	if err := Decode(strings.NewReader(`{}`), 4096, &v); err != nil || v.Count != 0 {
		t.Fatal(v, err)
	}
}

func TestDecodeUnicodeEscapes(t *testing.T) {
	var v struct{ Name string }
	for _, raw := range []string{`{"Name":"\uD800"}`, `{"Name":"\uDC00"}`, `{"Name":"\uD800\u0041"}`, `{"Name":"\uD800\\uDC00"}`, `{"Name":"\u00X0"}`} {
		if err := Decode(strings.NewReader(raw), 4096, &v); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	for _, tc := range []struct{ raw, want string }{
		{`{"Name":"\uD83D\uDE00"}`, "😀"},
		{`{"Name":"\\uD800"}`, `\uD800`},
		{`{"Name":"\"\u0061"}`, `"a`},
		{`{"Name":"\uFFFD"}`, "�"},
	} {
		if err := Decode(strings.NewReader(tc.raw), 4096, &v); err != nil || v.Name != tc.want {
			t.Fatal(tc, v, err)
		}
	}
}

func TestDecodeDestinationContract(t *testing.T) {
	var v *sample
	for _, dst := range []any{nil, v, sample{}} {
		if err := Decode(strings.NewReader(`{}`), 4096, dst); err == nil {
			t.Fatal("invalid destination accepted")
		}
	}
}
