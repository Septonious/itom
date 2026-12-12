package retention

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestAuditUncertainPersistenceBothOutcomes(t *testing.T) {
	for _, committed := range []bool{false,true} {
		t.Run(fmt.Sprint(committed),func(t *testing.T){
			var durable Snapshot
			fail:=false
			failure:=errors.New("fixture uncertain commit")
			persist:=func(s Snapshot)error{
				if !fail||committed{durable=clone(s)}
				if fail{return failure}
				return nil
			}
			l,err:=New("fixture-account",lim,persist)
			must(t,err)
			must(t,l.Open(slot))
			reserve(t,l,slot,123,false)
			before:=l.Snapshot()
			fail=true
			id,err:=l.Reserve(slot,456,true)
			if id!=0||!errors.Is(err,failure)||!l.fenced||!reflect.DeepEqual(before,l.Snapshot()){
				t.Fatal("uncertain result issued ID or changed confirmed state",id,err)
			}
			fail=false
			if id,err:=l.Reserve(slot,1,false);id!=0||err!=ErrState{t.Fatal("old owner not fenced",id,err)}
			restored,err:=Restore(durable,durable.Account,lim,persist)
			must(t,err)
			wantID:=uint64(2)
			wantRecords:=1
			if committed{wantID++;wantRecords++}
			got:=restored.Snapshot()
			if got.Next!=wantID||len(got.Generations[0].Records)!=wantRecords{t.Fatal("restore invented or discarded state",got)}
			if committed&&got.Generations[0].Records[1].Bytes!=456{t.Fatal("committed charge lost")}
			if id:=reserve(t,restored,slot,1,false);id!=wantID{t.Fatal("unexpected durable sequence",id)}
		})
	}
}

func TestAuditDiskReopenStress(t *testing.T){
	path:=filepath.Join(t.TempDir(),"fixture.db")
	limits:=Limits{Bytes:64<<20,Reserve:1<<20,Slots:4,Records:512}
	s,err:=OpenDiskStore(path,"fixture",limits,true,time.Second)
	must(t,err)
	slots:=make([]Slot,4)
	for i:=range slots{
		slots[i]=slot
		slots[i].Generation=uint64(i+1)
		slots[i].Folder=fmt.Sprintf("fixture-%d",i)
		must(t,s.Ledger().Open(slots[i]))
	}
	cycles:=32
	if testing.Short(){cycles=4}
	expected:=s.Ledger().Snapshot()
	for cycle:=0;cycle<cycles;cycle++{
		l:=s.Ledger()
		for j:=0;j<16;j++{
			i:=j%4
			n:=uint64(1+(cycle*16+j)*17)
			control:=j%3==0
			id:=reserve(t,l,slots[i],n,control)
			if id!=expected.Next{t.Fatal("sequence mismatch",id,expected.Next)}
			expected.Next++
			expected.Generations[i].Records=append(expected.Generations[i].Records,Record{ID:id,Bytes:n,Control:control})
		}
		if !reflect.DeepEqual(expected,l.Snapshot()){t.Fatal("state differs from reference")}
		must(t,s.Close())
		if _,err:=l.Reserve(slots[0],1,false);err!=ErrState{t.Fatal("closed owner not fenced",err)}
		s,err=OpenDiskStore(path,"fixture",limits,false,time.Second)
		must(t,err)
		if !reflect.DeepEqual(expected,s.Ledger().Snapshot()){t.Fatal("restart changed confirmed state")}
	}
	must(t,s.Close())
	info,err:=os.Stat(path)
	must(t,err)
	raw:=readRawSnapshot(t,path)
	t.Logf("LOCAL reopen cycles=%d records=%d file_bytes=%d canonical_bytes=%d",cycles,cycles*16,info.Size(),len(raw))
	if info.Size()>64<<20{t.Fatal("fixture database unexpectedly large",info.Size())}
}

func TestAuditConcurrentDiskClose(t *testing.T){
	cycles:=16
	if testing.Short(){cycles=4}
	var total int
	for cycle:=0;cycle<cycles;cycle++{
		path:=filepath.Join(t.TempDir(),"close.db")
		s,err:=OpenDiskStore(path,"fixture-account",lim,true,time.Second)
		must(t,err)
		l:=s.Ledger()
		must(t,l.Open(slot))
		// Commit one record before the race so persistence is always exercised.
		reserve(t,l,slot,1,false)
		ids:=make(chan uint64,32)
		start:=make(chan struct{})
		var wg sync.WaitGroup
		for i:=0;i<32;i++{
			wg.Add(1)
			go func(){
				defer wg.Done()
				<-start
				id,err:=l.Reserve(slot,1,false)
				if err==nil{ids<-id}else if err!=ErrState{t.Error(err)}
			}()
		}
		closeResult:=make(chan error,1)
		go func(){<-start;closeResult<-s.Close()}()
		close(start)
		wg.Wait()
		close(ids)
		must(t,<-closeResult)
		accepted:=[]uint64{1}
		for id:=range ids{accepted=append(accepted,id)}
		sort.Slice(accepted,func(i,j int)bool{return accepted[i]<accepted[j]})
		for i,id:=range accepted{if id!=uint64(i+1){t.Fatal("noncontiguous accepted IDs",accepted)}}
		restored,err:=OpenDiskStore(path,"fixture-account",lim,false,time.Second)
		must(t,err)
		state:=restored.Ledger().Snapshot()
		if state.Next!=uint64(len(accepted)+1)||len(state.Generations[0].Records)!=len(accepted){t.Fatal("close lost or invented a commit")}
		for i,r:=range state.Generations[0].Records{if r.ID!=accepted[i]||r.Bytes!=1{t.Fatal("durable record mismatch",r)}}
		must(t,restored.Close())
		total+=len(accepted)
	}
	t.Logf("LOCAL concurrent_close cycles=%d attempted=%d durable=%d",cycles,cycles*32+cycles,total)
}

func TestAuditMaximumMetadataShape(t *testing.T){
	if testing.Short(){t.Skip("maximum metadata fixture")}
	const slots=1024
	const records=slots*GenerationMessages
	limits:=Limits{Bytes:1<<30,Reserve:1,Slots:slots,Records:1<<20}
	state:=Snapshot{Account:"fixture",Limits:limits,Next:1,LastGeneration:slots,Generations:make([]Generation,0,slots)}
	for i:=0;i<slots;i++{
		x:=slot
		x.Generation=uint64(i+1)
		x.Folder=fmt.Sprintf("fixture-%d",i)
		g:=Generation{Slot:x,Records:make([]Record,GenerationMessages)}
		for j:=range g.Records{
			g.Records[j]=Record{ID:state.Next,Bytes:1}
			state.Next++
		}
		state.Generations=append(state.Generations,g)
	}
	raw,err:=encodeSnapshot(state)
	must(t,err)
	got,err:=decodeSnapshot(raw)
	must(t,err)
	if !reflect.DeepEqual(got,state){t.Fatal("maximum supported metadata did not round-trip")}
	t.Logf("LOCAL max_metadata slots=%d records=%d canonical_bytes=%d",slots,records,len(raw))
}

func TestAuditLocalRemovalClearsMetadata(t *testing.T) {
	l := open(t, lim)
	complete(t, l, slot, false)
	second := slot
	second.Generation++
	second.Folder = "fixture-second"
	must(t, l.Open(second))
	complete(t, l, second, false)
	// Exercise the existing in-memory fixture contract only; no external I/O.
	c, err := l.Eligible(second)
	must(t, err)
	must(t, l.Release(EmptyAudit{c, second.Validity, 0, true}))
	if len(l.s.Generations) != 1 || l.s.Generations[0].Slot != slot {
		t.Fatal("unrelated generation changed")
	}
	backing := l.s.Generations[:cap(l.s.Generations)]
	for _, g := range backing[1:] {
		if g.Slot != (Slot{}) || g.Records != nil || g.Retired {
			t.Fatal("obsolete generation metadata still reachable")
		}
	}
	c, err = l.Eligible(slot)
	must(t, err)
	must(t, l.Release(EmptyAudit{c, slot.Validity, 0, true}))
	if l.s.Generations != nil || l.Snapshot().Generations != nil {
		t.Fatal("empty generation storage retained")
	}
}
