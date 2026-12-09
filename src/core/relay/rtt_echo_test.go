package relay
import (
 "bytes"
 "context"
 "io"
 "testing"
 "time"
)
func TestRTTEchoThroughAuthenticatedRelay(t *testing.T) {
 d,_:=testExit(t)
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second)
 defer cancel()
 c,err:=d.Connect(ctx,RTTTarget)
 if err!=nil {t.Fatal(err)}
 defer c.Close()
 _=c.SetDeadline(time.Now().Add(2*time.Second))
 for i:=range 3 {
  challenge:=bytes.Repeat([]byte{byte(i+1)},RTTNonceBytes)
  if _,err=c.Write(challenge);err!=nil {t.Fatal(err)}
  reply:=make([]byte,1+RTTNonceBytes)
  if _,err=io.ReadFull(c,reply);err!=nil || reply[0]!=RTTExit || !bytes.Equal(reply[1:],challenge) {t.Fatalf("exit echo %x %v",reply,err)}
 }
}
