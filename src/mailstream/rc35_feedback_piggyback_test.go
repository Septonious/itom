package mailstream

import "testing"

func TestRC35PiggybackOnlyCompatibleAlreadyAcceptedPrefix(t *testing.T) {
 var id,other SessionID
 id[0],other[0]=1,2
 p,q:=&mailPipe{},&mailPipe{}
 work:=func(i uint64,id SessionID,target *mailPipe,feedback bool,n int)mailWork {
  return mailWork{body:append(header(sealed,id,i),make([]byte,n)...),target:target,feedback:feedback,charge:n+512}
 }
 u:=work(1,id,p,false,100)
 one:=work(2,id,p,true,100)
 two:=work(3,id,q,true,100)
 three:=work(4,id,p,true,100)
 batch,rest:=rc35PiggybackAccepted([]mailWork{u},[]mailWork{one,two,three})
 if len(batch)!=2||len(rest)!=2||rest[0].target!=q||batch[0].feedback||!batch[1].feedback{t.Fatal("reordered or crossed writer boundary")}
 batch,rest=rc35PiggybackAccepted([]mailWork{u},[]mailWork{work(5,other,p,true,100)})
 if len(batch)!=1||len(rest)!=1{t.Fatal("crossed session boundary")}
 batch,rest=rc35PiggybackAccepted([]mailWork{u},[]mailWork{work(6,id,p,true,8192)})
 if len(batch)!=1||len(rest)!=1{t.Fatal("incremental serialization bound lost")}
 urgent:=make([]mailWork,16)
 for i:=range urgent{urgent[i]=u}
 batch,rest=rc35PiggybackAccepted(urgent,[]mailWork{one})
 if len(batch)!=16||len(rest)!=1{t.Fatal("control packet bound lost")}
}
