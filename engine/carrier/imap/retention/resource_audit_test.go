package retention

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"sync"
	"testing"
)

func TestAuditRetirementIsIdempotent(t *testing.T) {
	writes := 0
	fail := false
	l, err := New("fixture-account", lim, func(Snapshot) error {
		writes++
		if fail {
			return errors.New("unexpected redundant persistence")
		}
		return nil
	})
	must(t, err)
	must(t, l.Open(slot))
	complete(t, l, slot, false)
	before := l.Snapshot()
	n := writes
	fail = true
	for i := 0; i < 100; i++ {
		must(t, l.Retire(slot))
	}
	if n != writes || l.fenced || !reflect.DeepEqual(before, l.Snapshot()) {
		t.Fatal("duplicate retirement mutated or fenced confirmed state")
	}
}

func legacyV2(s Snapshot) ([]byte, error) {
	state, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(state)
	return json.Marshal(diskEnvelope{Version: 2, StateSHA256: hex.EncodeToString(digest[:]), State: s})
}

func TestAuditCanonicalEncodingEquivalence(t *testing.T) {
	for _, account := range []string{"fixture-account", "a<>&", "字\u2028\u2029", "a\t\n\\\""} {
		l, err := New(account, lim, noop)
		must(t, err)
		for i:=0; i<4; i++ {
			s:=slot
			s.Generation=uint64(i+1)
			s.Folder=fmt.Sprintf("fixture<%d>", i)
			must(t,l.Open(s))
			for j:=0;j<20;j++ {
				reserve(t,l,s,uint64(j+1),j%3==0)
			}
			state:=l.Snapshot()
			want,err:=legacyV2(state)
			must(t,err)
			got,err:=encodeSnapshot(state)
			must(t,err)
			if !bytes.Equal(got,want) {t.Fatal("canonical representation changed")}
			roundtrip,err:=decodeSnapshot(got)
			must(t,err)
			if !reflect.DeepEqual(roundtrip,state){t.Fatal("round-trip changed state")}
		}
	}
	// Distinguish nil from a nonnil, empty slice in canonical JSON.
	for _,g:=range [][]Generation{nil,{}} {
		state:=Snapshot{Account:"fixture",Limits:lim,Next:1,Generations:g}
		want,err:=legacyV2(state)
		must(t,err)
		got,err:=encodeSnapshot(state)
		must(t,err)
		if !bytes.Equal(want,got){t.Fatal("empty representation changed")}
	}
}

func TestAuditCapacityAgainstIndependentTotals(t *testing.T) {
	seeds:=128
	if testing.Short(){seeds=16}
	for seed:=0;seed<seeds;seed++{
		rng:=rand.New(rand.NewSource(int64(seed+1)))
		limits:=Limits{Bytes:2048,Reserve:512,Slots:4,Records:128+seed%129}
		var durable Snapshot
		writes:=0
		persist:=func(s Snapshot)error{durable=clone(s);writes++;return nil}
		l,err:=New("fixture",limits,persist)
		must(t,err)
		slots:=make([]Slot,4)
		for i:=range slots{
			s:=slot
			s.Generation=uint64(i+1)
			s.Folder=fmt.Sprintf("fixture-%d",i)
			slots[i]=s
			must(t,l.Open(s))
		}
		var all,data uint64
		var records int
		counts:=[4]int{}
		next:=uint64(1)
		for step:=0;step<512;step++{
			i:=rng.Intn(4)
			n:=uint64(rng.Intn(41))
			control:=rng.Intn(4)==0
			before:=writes
			var want error
			switch{
			case n==0||counts[i]>=GenerationMessages:want=ErrState
			case all+n>limits.Bytes||(!control&&data+n>limits.Bytes-limits.Reserve)||records>=limits.Records:want=ErrCapacity
			}
			id,err:=l.Reserve(slots[i],n,control)
			if err!=want{t.Fatalf("seed=%d step=%d got %v want %v",seed,step,err,want)}
			if want==nil{
				if id!=next||writes!=before+1{t.Fatal("reservation sequence or commit mismatch",id,next,writes,before)}
				next++
				counts[i]++
				records++
				all+=n
				if !control{data+=n}
			}else if id!=0||writes!=before{
				t.Fatal("rejected reservation issued ID or wrote state")
			}
			s:=l.Snapshot()
			var sum,ordinary uint64
			var total int
			for _,g:=range s.Generations{
				for _,r:=range g.Records{
					sum+=r.Bytes
					if !r.Control{ordinary+=r.Bytes}
					total++
				}
			}
			if sum!=all||ordinary!=data||total!=records||s.Next!=next||!reflect.DeepEqual(s,durable){
				t.Fatal("accounting differs from independent model")
			}
			if step%67==0{
				l,err=Restore(durable,durable.Account,limits,persist)
				must(t,err)
			}
		}
	}
}

func TestAuditCapacityUint64Boundaries(t *testing.T){
	limits:=Limits{Bytes:math.MaxUint64,Reserve:1,Slots:1,Records:128}
	l:=open(t,limits)
	reserve(t,l,slot,math.MaxUint64-1,false)
	if _,err:=l.Reserve(slot,1,false);err!=ErrCapacity{t.Fatal(err)}
	reserve(t,l,slot,1,true)
	if _,err:=l.Reserve(slot,1,true);err!=ErrCapacity{t.Fatal(err)}
	s:=l.Snapshot()
	l,err:=Restore(s,s.Account,limits,noop)
	must(t,err)
	if _,err:=l.Reserve(slot,1,true);err!=ErrCapacity{t.Fatal(err)}
	s=Snapshot{Account:"fixture",Limits:limits,Next:math.MaxUint64,LastGeneration:1,Generations:[]Generation{{Slot:slot}}}
	l,err=Restore(s,s.Account,limits,noop)
	must(t,err)
	if id,err:=l.Reserve(slot,1,false);id!=0||err!=ErrState{t.Fatal(id,err)}
}

func TestAuditConcurrentSnapshotIsolation(t *testing.T){
	l:=open(t,lim)
	var wg sync.WaitGroup
	for i:=0;i<8;i++{
		wg.Add(1)
		go func(){
			defer wg.Done()
			for j:=0;j<100;j++{
				s:=l.Snapshot()
				if len(s.Generations[0].Records)>0{s.Generations[0].Records[0].Bytes=0}
			}
		}()
	}
	for i:=0;i<128;i++{
		reserve(t,l,slot,1,false)
	}
	wg.Wait()
	s:=l.Snapshot()
	if len(s.Generations[0].Records)!=128{t.Fatal("record count")}
	for _,r:=range s.Generations[0].Records{if r.Bytes!=1{t.Fatal("snapshot alias")}}
}

func FuzzAuditCanonicalSnapshot(f *testing.F){
	s:=Snapshot{Account:"fixture",Limits:lim,Next:1}
	raw,err:=encodeSnapshot(s)
	must(f,err)
	f.Add(raw)
	f.Add([]byte("{}"))
	f.Fuzz(func(t *testing.T,raw []byte){
		if len(raw)>1<<16{return}
		s,err:=decodeSnapshot(raw)
		if err!=nil{return}
		must(t,validate(s))
		encoded,err:=encodeSnapshot(s)
		must(t,err)
		again,err:=decodeSnapshot(encoded)
		must(t,err)
		if !reflect.DeepEqual(s,again){t.Fatal("accepted snapshot fails canonical roundtrip")}
	})
}

func BenchmarkAuditSnapshotEncoding(b *testing.B){
	for _,slots:=range []int{1,8,64}{
		limits:=Limits{Bytes:1<<30,Reserve:1,Slots:slots,Records:slots*GenerationMessages}
		s:=Snapshot{Account:"fixture",Limits:limits,Next:1,LastGeneration:uint64(slots)}
		for i:=0;i<slots;i++{
			x:=slot
			x.Generation=uint64(i+1)
			x.Folder=fmt.Sprintf("fixture-%d",i)
			g:=Generation{Slot:x}
			for j:=0;j<GenerationMessages;j++{
				g.Records=append(g.Records,Record{ID:s.Next,Bytes:4096})
				s.Next++
			}
			s.Generations=append(s.Generations,g)
		}
		must(b,validate(s))
		for _,enc:=range []struct{name string;fn func(Snapshot)([]byte,error)}{{"legacy",legacyV2},{"single",encodeCanonicalState}}{
			b.Run(fmt.Sprintf("%d_records/%s",slots*GenerationMessages,enc.name),func(b *testing.B){
				b.ReportAllocs()
				for i:=0;i<b.N;i++{_,err:=enc.fn(s);if err!=nil{b.Fatal(err)}}
			})
		}
	}
}
