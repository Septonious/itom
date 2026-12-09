package mailstream

import "testing"

func TestRC35PiggybackReadyPreservesQueueOrderAndBudget(t *testing.T) {
 var id SessionID
 id[0]=1
 p,q:=&mailPipe{},&mailPipe{}
 work:=func(i uint64,target *mailPipe,feedback bool,n int)mailWork {
  return mailWork{body:append(header(sealed,id,i),make([]byte,n)...),target:target,feedback:feedback}
 }
 u:=work(1,p,false,100)
 one:=work(2,p,true,100)
 two:=work(3,p,true,100)
 three:=work(4,q,true,100)
 four:=work(5,p,true,100)
 queue:=make(chan mailWork,4)
 queue<-three
 queue<-four
 batch,rest,carry:=rc35PiggybackReady([]mailWork{u},[]mailWork{one},&two,queue)
 if len(batch)!=3||len(rest)!=0||carry==nil||carry.target!=q||len(queue)!=1{t.Fatal("carry or queue order changed")}
 // An incompatible held item must not be bypassed.
 batch,rest,carry=rc35PiggybackReady([]mailWork{u},nil,carry,queue)
 if len(batch)!=1||len(rest)!=0||carry==nil||len(queue)!=1{t.Fatal("overtook incompatible carry")}
 queue=make(chan mailWork,4)
 big:=work(6,p,true,4500)
 queue<-big
 batch,rest,carry=rc35PiggybackReady([]mailWork{u},[]mailWork{big},nil,queue)
 if len(batch)!=2||len(rest)!=0||carry==nil{t.Fatal("8 KiB total incremental bound lost")}
}
