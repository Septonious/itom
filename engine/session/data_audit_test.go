package session

import (
	"bytes"
	"errors"
	"io"
	"math"
	"math/rand"
	"sync"
	"testing"
)

func TestDataAuditSendOffsetExhaustion(t *testing.T) {
	s := sender(t, 16)
	// Reach the boundary without iterating through 2^64 bytes. All four
	// frontiers are consistent with a fully consumed stream.
	s.next, s.published, s.received, s.consumed = math.MaxUint64-2, math.MaxUint64-2, math.MaxUint64-2, math.MaxUint64-2
	if got := s.Status().Available; got != 2 {
		t.Fatalf("advertised impossible credit: %d", got)
	}
	before := s.Status()
	if _, err := s.Reserve(3); !errors.Is(err, ErrWindow) || s.Status() != before {
		t.Fatal("overflowing reservation modified state", err)
	}
	if at, err := s.Reserve(2); err != nil || at != math.MaxUint64-2 {
		t.Fatal(at, err)
	}
	if err := s.Published(math.MaxUint64); err != nil { t.Fatal(err) }
	if err := s.Consumed(math.MaxUint64); err != nil { t.Fatal(err) }
	if err := s.Received(math.MaxUint64); err != nil { t.Fatal(err) }
	if got := s.Status(); got.Available != 0 || got.Reserved != math.MaxUint64 {
		t.Fatal(got)
	}
	if _, err := s.Reserve(1); !errors.Is(err, ErrWindow) { t.Fatal(err) }
}

func TestDataAuditReceiveOffsetExhaustion(t *testing.T) {
	r,b := buffer(t, 16, 2)
	r.consumed=math.MaxUint64-3
	if got:=r.Status().WindowLimit; got!=math.MaxUint64 { t.Fatal(got) }
	put(t,r,math.MaxUint64-3,[]byte("abc"),3)
	if _,err:=r.Insert(math.MaxUint64-1,[]byte("xy"));!errors.Is(err,ErrWindow){t.Fatal(err)}
	if err:=r.Finish(math.MaxUint64);err!=nil{t.Fatal(err)}
	dst:=make([]byte,4)
	if n,err:=r.Read(dst);n!=3||err!=nil||string(dst[:n])!="abc"{t.Fatal(n,err,dst)}
	if n,err:=r.Read(dst);n!=0||err!=io.EOF{t.Fatal(n,err)}
	if r.Status().Consumed!=math.MaxUint64||b.Used()!=0{t.Fatal(r.Status(),b.Used())}
}

// The oracle stores individual bytes, not segments. It independently counts
// contiguous occupied ranges to decide whether a segment-cap rejection is
// necessary, including the reserved missing-prefix slot.
type byteOracle struct {
	data [128]byte
	present [128]bool
	consumed, final int
	finished bool
}
func (o *byteOracle) occupancy() (queued, contiguous, groups int) {
	for i:=o.consumed;i<len(o.present);i++ {
		if o.present[i] {
			queued++
			if i==o.consumed||!o.present[i-1]{groups++}
		}
	}
	for i:=o.consumed;i<len(o.present)&&o.present[i];i++{contiguous++}
	return
}
func (o *byteOracle) insert(offset int, data []byte, window, cap int) (uint64,error) {
	end:=offset+len(data)
	if len(data)==0{return 0,ErrWindow}
	if o.finished&&end>o.final{return 0,ErrConflict}
	if end<=o.consumed{return 0,nil}
	if end-o.consumed>window{return 0,ErrWindow}
	next:=*o
	var unique uint64
	for i:=max(offset,o.consumed);i<end;i++ {
		v:=data[i-offset]
		if next.present[i] {
			if next.data[i]!=v{return 0,ErrConflict}
		}else{
			next.present[i]=true
			next.data[i]=v
			unique++
		}
	}
	_,contiguous,groups:=next.occupancy()
	if contiguous==0{cap--}
	if unique!=0&&groups>cap{return 0,ErrBudget}
	*o=next
	return unique,nil
}
func (o *byteOracle) read(n int) ([]byte,error) {
	if n==0{return nil,nil}
	if o.finished&&o.consumed==o.final{return nil,io.EOF}
	out:=[]byte{}
	for len(out)<n&&o.consumed<len(o.present)&&o.present[o.consumed]{
		out=append(out,o.data[o.consumed])
		o.present[o.consumed]=false
		o.consumed++
	}
	if len(out)==0{return nil,ErrGap}
	return out,nil
}
func (o *byteOracle) finish(end,window int) error {
	if o.finished{if end!=o.final{return ErrConflict};return nil}
	if end<o.consumed{return ErrConflict}
	if end-o.consumed>window{return ErrWindow}
	for i:=end;i<len(o.present);i++{if o.present[i]{return ErrConflict}}
	o.finished=true
	o.final=end
	return nil
}
func checkByteOracle(t *testing.T,r *ReceiveBuffer,b *ReceiveBudget,o *byteOracle,window,cap int){
	t.Helper()
	q,c,g:=o.occupancy()
	s:=r.Status()
	if s.Consumed!=uint64(o.consumed)||s.Queued!=uint64(q)||s.Contiguous!=uint64(c)||s.Final!=uint64(o.final)||s.Finished!=o.finished||s.WindowLimit!=uint64(o.consumed+window)||s.Segments<g||s.Segments>cap||b.Used()!=uint64(q)||b.Committed()!=uint64(window){
		t.Fatalf("oracle mismatch: status=%+v queued=%d contiguous=%d groups=%d consumed=%d final=%d finished=%v",s,q,c,g,o.consumed,o.final,o.finished)
	}
	if q>0&&c==0&&s.Segments>=cap{t.Fatal("missing-prefix slot consumed",s)}
}

func runByteOracle(t *testing.T,cap int,pattern []byte) {
	t.Helper()
	const window=32
	b,err:=NewReceiveBudget(window)
	if err!=nil{t.Fatal(err)}
	r,err:=NewReceiveBuffer(window,cap,b)
	if err!=nil{t.Fatal(err)}
	defer r.Reset()
	var o byteOracle
	for i:=0;i+3<len(pattern);i+=4{
		a,x,y,z:=pattern[i],pattern[i+1],pattern[i+2],pattern[i+3]
		// Prefer inserts/reads; rarely set a final offset so long-running
		// traces exercise moving windows as well as closed streams.
		switch a%16 {
		case 0:
			end:=int(x)%129
			want:=o.finish(end,window)
			got:=r.Finish(uint64(end))
			if got!=want{t.Fatalf("finish %d: %v != %v",end,got,want)}
		case 1,2,3,4,5:
			n:=int(y)%48
			want,werr:=o.read(n)
			dst:=make([]byte,n)
			k,gerr:=r.Read(dst)
			if gerr!=werr||k!=len(want)||!bytes.Equal(dst[:k],want){t.Fatalf("read: %d %v != %d %v",k,gerr,len(want),werr)}
		default:
			offset:=min(127,max(0,o.consumed+int(x)%49-8))
			n:=min(128-offset,int(y)%18)
			data:=make([]byte,n)
			for j:=range data{data[j]=byte((offset+j)*17+31)}
			if z%5==0&&n>0{data[int(z)%n]^=0x5a}
			want,werr:=o.insert(offset,data,window,cap)
			got,gerr:=r.Insert(uint64(offset),data)
			if got!=want||gerr!=werr{t.Fatalf("cap=%d step=%d insert %d+%d: %d %v != %d %v",cap,i/4,offset,n,got,gerr,want,werr)}
			// A caller can reuse its input after Insert returns.
			for j:=range data{data[j]^=0xff}
		}
		checkByteOracle(t,r,b,&o,window,cap)
	}
	r.Reset()
	r.Reset()
	if b.Used()!=0||b.Committed()!=0{t.Fatal("reset leaked budget")}
	if _,err:=r.Insert(0,[]byte{1});err!=ErrReset{t.Fatal(err)}
	if _,err:=r.Read(nil);err!=ErrReset{t.Fatal(err)}
	if err:=r.Finish(0);err!=ErrReset{t.Fatal(err)}
}

func TestDataAuditByteOracle(t *testing.T){
	seeds:=256
	if testing.Short(){seeds=32}
	for seed:=0;seed<seeds;seed++{
		rng:=rand.New(rand.NewSource(int64(seed+1)))
		pattern:=make([]byte,2048)
		_,_=rng.Read(pattern)
		runByteOracle(t,1+seed%8,pattern)
	}
}
func FuzzDataAuditByteOracle(f *testing.F){
	f.Add(uint8(1),[]byte{8,8,4,1,8,12,4,2,1,0,9,0})
	f.Add(uint8(3),[]byte{8,12,1,1,8,16,1,1,8,8,6,1,1,0,8,0})
	f.Fuzz(func(t *testing.T,raw uint8,pattern []byte){
		if len(pattern)>2048{pattern=pattern[:2048]}
		runByteOracle(t,1+int(raw)%8,pattern)
	})
}

func TestDataAuditConcurrentBudgetRetirement(t *testing.T){
	const streams=32
	const window=256
	b,err:=NewReceiveBudget(streams*window)
	if err!=nil{t.Fatal(err)}
	var wg sync.WaitGroup
	for i:=0;i<streams;i++{
		r,err:=NewReceiveBuffer(window,8,b)
		if err!=nil{t.Fatal(err)}
		wg.Add(3)
		go func(){
			defer wg.Done()
			for j:=0;j<16;j++{
				_,e:=r.Insert(uint64(j*16),make([]byte,16))
				if e!=nil&&e!=ErrReset&&e!=ErrBudget{t.Error(e)}
			}
		}()
		go func(){
			defer wg.Done()
			for j:=0;j<16;j++{
				_,e:=r.Read(make([]byte,16))
				if e!=nil&&e!=ErrReset&&e!=ErrGap{t.Error(e)}
			}
		}()
		go func(){
			defer wg.Done()
			r.Reset()
			r.Reset()
		}()
	}
	wg.Wait()
	if b.Used()!=0||b.Committed()!=0{t.Fatal("budget leaked",b.Used(),b.Committed())}
	r,err:=NewReceiveBuffer(window,1,b)
	if err!=nil{t.Fatal("retired capacity not reusable",err)}
	r.Reset()
}
