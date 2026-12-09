package mailstream

import "testing"

func TestRC35UrgentReceiptClass(t *testing.T) {
 for _, tc := range []struct {
  requests []receiptRequest
  urgent bool
 }{
  {nil,false},
  {[]receiptRequest{{sequence:1}},true},
  {[]receiptRequest{{sequence:1},{sequence:2}},true},
  {[]receiptRequest{{sequence:1,bulk:true}},false},
  {[]receiptRequest{{sequence:1,background:true}},false},
  {[]receiptRequest{{sequence:1},{sequence:2,bulk:true}},false},
  {[]receiptRequest{{sequence:1,background:true},{sequence:2}},false},
 } {
  var c rc35ReceiptClass
  for _, r := range tc.requests { c.add(r) }
  if c.urgentOnly()!=tc.urgent {t.Fatalf("class %+v = %v, want %v",tc.requests,c.urgentOnly(),tc.urgent)}
 }
}
