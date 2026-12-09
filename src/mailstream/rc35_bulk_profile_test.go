package mailstream

import "testing"

func TestRC35BulkProfileBounds(t *testing.T) {
 if maxBulkMailPlain*segmentAppends != maxMailPlain*128 {t.Fatal("segment byte ceiling changed")}
 if maxBulkMailPackets>255 {t.Fatal("packMail count overflow")}
 var packets [][]byte
 var id SessionID
 id[0]=1
 for i:=0;i<24;i++ {
  b:=header(sealed,id,uint64(i+1))
  b=append(b,make([]byte,16<<10)...)
  packets=append(packets,b)
 }
 raw:=encodeMail(packMail(packets))
 if _,err:=decodeMail(raw);err==nil {t.Fatal("large bundle accepted by control decoder")}
 got,err:=decodeMailLimit(raw,maxBulkMailPlain,maxBulkMailPackets)
 if maxBulkMailPlain>maxMailPlain {
  if err!=nil||len(got)!=len(packets) {t.Fatalf("bulk decode %d %v",len(got),err)}
 } else if err==nil {t.Fatal("legacy geometry accepted oversized bundle")}
}

func TestRC35BulkProfileMaximumContainer(t *testing.T) {
 var packets [][]byte
 var id SessionID
 id[0]=1
 used:=6
 for i:=0;i<maxBulkMailPackets;i++ {
  b:=header(sealed,id,uint64(i+1))
  b=append(b,make([]byte,16<<10)...)
  if used+4+len(b)>maxBulkMailPlain {break}
  used+=4+len(b)
  packets=append(packets,b)
 }
 raw:=encodeMail(packMail(packets))
 decoded,err:=decodeMailLimit(raw,maxBulkMailPlain,maxBulkMailPackets)
 if err!=nil||len(decoded)!=len(packets){t.Fatalf("maximum profile container decode: %d %v",len(decoded),err)}
 if maxBulkMailPlain>maxMailPlain {
  if _,err:=decodeMail(raw);err==nil{t.Fatal("bulk profile leaked into control decoder")}
 }
}
