package session

import (
	"bytes"
	"io"
	"math/rand"
	"testing"
)

// A byte-based model records each reserved position and independently marks
// publication, receipt and consumption. No implementation fields are read.
func runSendOracle(t *testing.T, window int, pattern []byte) {
	t.Helper()
	s := sender(t, uint64(window))
	type position struct{ published, received, consumed bool }
	var model []position
	terminal := false
	for i := 0; i+1 < len(pattern); i += 2 {
		op, value := int(pattern[i])%8, int(pattern[i+1])
		before := s.Status()
		available := window
		var published, received, consumed uint64
		for _, p := range model {
			if p.published { published++ }
			if p.received { received++ }
			if p.consumed { consumed++ } else { available-- }
		}
		switch op {
		case 0,1,2:
			n := value%(window+2)
			var want error
			switch {
			case terminal: want = ErrReset
			case n == 0: want = ErrWindow
			case n > available: want = ErrCredit
			}
			at, got := s.Reserve(uint64(n))
			if got != want { t.Fatalf("reserve %d: %v != %v",n,got,want) }
			if want == nil {
				if at != uint64(len(model)) { t.Fatal("wrong offset",at,len(model)) }
				model = append(model,make([]position,n)...)
			} else if s.Status()!=before { t.Fatal("rejected reservation mutated state") }
		case 3,4,5,6:
			end := value % (len(model)+2)
			var limit uint64
			var fn func(uint64)error
			switch op {
			case 3,4: limit,fn=uint64(len(model)),s.Published
			case 5: limit,fn=published,s.Received
			case 6: limit,fn=published,s.Consumed
			}
			var want error
			if terminal { want=ErrReset } else if uint64(end)>limit { want=ErrProgress }
			if got:=fn(uint64(end));got!=want{t.Fatalf("progress op=%d end=%d: %v != %v",op,end,got,want)}
			if want==nil {
				for j:=0;j<end;j++{
					switch op{
					case 3,4:model[j].published=true
					case 5:model[j].received=true
					case 6:model[j].consumed=true
					}
				}
			}else if s.Status()!=before{t.Fatal("rejected progress mutated state")}
		case 7:
			// Rare reset, then exercise the terminal contract.
			if value==0{s.Reset();s.Reset();terminal=true}
		}
		expected:=SendStatus{Reserved:uint64(len(model)),Available:uint64(window),Reset:terminal}
		for _,p:=range model{
			if p.published{expected.Published++}
			if p.received{expected.Received++}
			if p.consumed{expected.Consumed++}else{expected.Available--}
		}
		if terminal{expected.Available=0}
		if got:=s.Status();got!=expected{t.Fatalf("op %d got %+v want %+v",i/2,got,expected)}
	}
	s.Reset()
	for _,fn:=range []func(uint64)error{s.Published,s.Received,s.Consumed}{
		if err:=fn(0);err!=ErrReset{t.Fatal(err)}
	}
	if _,err:=s.Reserve(1);err!=ErrReset{t.Fatal(err)}
}

func TestDataAuditSendOracle(t *testing.T){
	seeds:=256
	if testing.Short(){seeds=32}
	for seed:=0;seed<seeds;seed++{
		rng:=rand.New(rand.NewSource(int64(10000+seed)))
		pattern:=make([]byte,2048)
		_,_=rng.Read(pattern)
		runSendOracle(t,1+seed%64,pattern)
	}
}

func FuzzDataAuditSendOracle(f *testing.F){
	f.Add(uint8(7),[]byte{0,8,3,8,5,8,6,3,0,3,7,0,4,4})
	f.Add(uint8(0),[]byte{0,1,3,1,6,1,0,1,3,2})
	f.Fuzz(func(t *testing.T,raw uint8,pattern []byte){
		if len(pattern)>2048{pattern=pattern[:2048]}
		runSendOracle(t,1+int(raw)%64,pattern)
	})
}

// Prescribed input schedules only; no network, retransmission implementation
// or transport throughput is modeled. The fixture withholds bytes, later
// supplies the known reference data, and checks exact reconstruction.
func TestDataAuditPairedReconstruction(t *testing.T){
	const window=1024
	const piece=64
	const blocks=128
	profiles:=[]struct{name string;cap int;reverse,gap,duplicate bool}{
		{"ordered",32,false,false,false},
		{"reordered",32,true,false,true},
		{"fragmented",8,true,true,true},
		{"minimal_slots",1,true,true,true},
	}
	seeds:=16
	if testing.Short(){seeds=2}
	for _,p:=range profiles{
		t.Run(p.name,func(t *testing.T){
			var gaps,budgetRejects,duplicates int
			for seed:=0;seed<seeds;seed++{
				rng:=rand.New(rand.NewSource(int64(20000+seed)))
				want:=make([]byte,window*blocks)
				_,_=rng.Read(want)
				s:=sender(t,window)
				b,err:=NewReceiveBudget(window*2)
				if err!=nil{t.Fatal(err)}
				r,err:=NewReceiveBuffer(window,p.cap,b)
				if err!=nil{t.Fatal(err)}
				other,err:=NewReceiveBuffer(window,2,b)
				if err!=nil{t.Fatal(err)}
				// An unrelated full stream cannot consume the first stream's
				// reserved capacity.
				put(t,other,0,make([]byte,window),window)
				out:=make([]byte,0,len(want))
				for block:=0;block<blocks;block++{
					start:=uint64(block*window)
					end:=start+window
					for i:=0;i<4;i++{
						at,err:=s.Reserve(window/4)
						if err!=nil||at!=start+uint64(i*window/4){t.Fatal(at,err)}
					}
					if s.Status().Available!=0{t.Fatal("reservation did not exhaust window")}
					if err:=s.Published(end);err!=nil{t.Fatal(err)}
					if block==blocks-1{
						if err:=r.Finish(end);err!=nil{t.Fatal(err)}
					}
					order:=make([]int,window/piece)
					for i:=range order{order[i]=i}
					if p.reverse{order=rng.Perm(len(order))}
					if p.cap==8 && block==0{
						// Force eight disjoint occupied groups while the
						// leading slot is reserved. The eighth must fail,
						// independently of the randomized schedule.
						order=[]int{1,3,5,7,9,11,13,15,0,2,4,6,8,10,12,14}
					}
					for _,j:=range order{
						if p.gap && j==0{continue}
						at:=start+uint64(j*piece)
						data:=want[at:at+piece]
						n,err:=r.Insert(at,data)
						if err==ErrBudget{
							budgetRejects++
							continue
						}
						if err!=nil||n!=piece{t.Fatal(at,n,err)}
						if p.duplicate{
							put(t,r,at,data,0)
							duplicates++
						}
					}
					if p.gap{
						before:=r.Status()
						_,err:=r.Read(make([]byte,1))
						if err!=ErrGap||r.Status()!=before||s.Status().Available!=0{t.Fatal("gap changed progress",err)}
						gaps++
					}
					// Supply the known complete reference block, independently
					// of the earlier fragment outcomes.
					missing:=uint64(window)-r.Status().Queued
					put(t,r,start,want[start:end],missing)
					if b.Used()!=window*2{t.Fatal("budget mismatch",b.Used())}
					// Receipt order is deliberately alternated relative to
					// actual application consumption.
					if block%2==0{
						if err:=s.Received(end);err!=nil{t.Fatal(err)}
						if s.Status().Available!=0{t.Fatal("receipt returned credit")}
					}
					for r.Status().Consumed<end{
						dst:=make([]byte,1+rng.Intn(257))
						n,err:=r.Read(dst)
						if n==0||err!=nil{t.Fatal(n,err)}
						out=append(out,dst[:n]...)
						c:=r.Status().Consumed
						if err:=s.Consumed(c);err!=nil{t.Fatal(err)}
						if s.Status().Available!=c-start{t.Fatal("incorrect consumed credit",s.Status())}
						if b.Used()!=window+end-c{t.Fatal("incorrect shared payload budget",b.Used())}
					}
					if err:=s.Received(end);err!=nil{t.Fatal(err)}
					if err:=s.Received(start);err!=nil{t.Fatal(err)}
					if err:=s.Consumed(start);err!=nil{t.Fatal(err)}
					put(t,r,start,want[start:end],0)
					if s.Status().Available!=window{t.Fatal("duplicate or stale progress changed credit")}
				}
				if !bytes.Equal(out,want){t.Fatal("reconstruction mismatch")}
				if n,err:=r.Read(make([]byte,1));n!=0||err!=io.EOF{t.Fatal(n,err)}
				r.Reset();other.Reset();s.Reset()
				if b.Committed()!=0||b.Used()!=0{t.Fatal("leaked budget")}
			}
			if p.gap&&gaps==0{t.Fatal("no gap exercised")}
			if p.cap<16&&budgetRejects==0{t.Fatal("no segment pressure exercised")}
			t.Logf("LOCAL %s seeds=%d bytes=%d gaps=%d duplicate_inputs=%d budget_rejections=%d",p.name,seeds,seeds*blocks*window,gaps,duplicates,budgetRejects)
		})
	}
}
