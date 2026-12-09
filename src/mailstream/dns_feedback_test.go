package mailstream

import (
	"bytes"
	"context"
	"testing"
)

func TestCompactDNSFeedbackPreservesAuthenticatedRecord(t *testing.T) {
	key:=bytes.Repeat([]byte{7},32)
	h,helloWire,err:=initiate(key,"feedback-codec")
	if err!=nil {t.Fatal(err)}
	receiver,acceptWire,err:=respond(key,"feedback-codec",helloWire)
	if err!=nil {t.Fatal(err)}
	sender,err:=h.finish(acceptWire)
	if err!=nil {t.Fatal(err)}
	// Sequence zero belongs to the existing READY transition.
	if _,_,err=sender.seal([]byte{frameReady});err!=nil {t.Fatal(err)}
	plain,err:=(frame{kind:framePing,offset:17}).encode()
	if err!=nil {t.Fatal(err)}
	record,_,err:=sender.seal(plain)
	if err!=nil {t.Fatal(err)}
	compact,err:=compactFeedback(sender.id,record)
	if err!=nil {t.Fatal(err)}
	if len(compact)!=len(record)-headerSize+1 {t.Fatal("redundant header retained")}
	restored,err:=restoreFeedback(sender.id,compact)
	if err!=nil || !bytes.Equal(restored,record) {t.Fatal("original wire not recovered",err)}
	s:=&Session{ctx:context.Background(),cipher:receiver,input:make(chan []byte,1)}
	if err=s.acceptDNSFeedback(compact);err!=nil {t.Fatal(err)}
	if got:=<-s.input;!bytes.Equal(got,record){t.Fatal("different authenticated record")}
	compact[len(compact)-1]^=1
	if err=s.acceptDNSFeedback(compact);err==nil {t.Fatal("accepted modified authentication tag")}
	dataPlain,err:=(frame{kind:frameData,stream:1,data:[]byte{7}}).encode()
	if err!=nil {t.Fatal(err)}
	dataWire,_,err:=sender.seal(dataPlain)
	if err!=nil {t.Fatal(err)}
	dataCopy,err:=compactFeedback(sender.id,dataWire)
	if err!=nil {t.Fatal(err)}
	if err=s.acceptDNSFeedback(dataCopy);err==nil {t.Fatal("accepted application DATA")}
}
