// Package measure measures authorized IMAP infrastructure without ITOM transport code.
package measure

import (
 "bytes"
 "context"
 "crypto/rand"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "math"
 "net"
 "sort"
 "strings"
 "sync"
 "sync/atomic"
 "time"

 "github.com/emersion/go-imap/v2"
 "github.com/emersion/go-imap/v2/imapclient"
)

const Version = "raw-infra-1.0"
type Account struct { User string; Password string }
type Config struct {
 Address string
 Accounts []Account
 Sizes []int
 Parallel []int
 Samples int
 Messages int
 BudgetMB int64
 MaxConnections int
 PollMS int
 TimeoutSec int
 Encoding string
 Mode string
 Token string
 CAPem string
}
func DefaultConfig() Config {
 return Config{Sizes:[]int{64,512,1400,4096,16384,49152,262144},Parallel:[]int{1,2,4,8},Samples:5,Messages:8,BudgetMB:256,MaxConnections:32,PollMS:20,TimeoutSec:900,Encoding:"base64",Mode:"bench"}
}
func Parse(s string) (Config,error) {
 c:=DefaultConfig()
 if err:=json.Unmarshal([]byte(s),&c);err!=nil{return c,errors.New("invalid configuration JSON")}
 return c,c.Validate()
}
func NewToken() string { b:=make([]byte,16); if _,err:=rand.Read(b);err!=nil{panic("random source unavailable")};return hex.EncodeToString(b) }
func (c Config) Validate() error {
 h,p,err:=net.SplitHostPort(c.Address);if err!=nil||h==""||p==""{return errors.New("address must be a TLS IMAP host:port")}
 if len(c.Accounts)==0{return errors.New("at least one authorized test account required")}
 for _,a:=range c.Accounts{if a.User==""||a.Password==""{return errors.New("empty account credentials")}}
 if c.BudgetMB<1||c.BudgetMB>16000||c.MaxConnections<2||c.MaxConnections>256||c.TimeoutSec<5||c.TimeoutSec>14400||c.PollMS<1||c.PollMS>10000||c.Samples<1||c.Samples>1000||c.Messages<1||c.Messages>100000{return errors.New("invalid explicit safety budget, duration, poll interval or sample count")}
 if c.Encoding!="base64"&&c.Encoding!="ascii"{return errors.New("encoding must be base64 or ascii")}
 if c.Mode!="bench"&&c.Mode!="peer"&&c.Mode!="echo"{return errors.New("mode must be bench, peer or echo")}
 if c.Mode!="bench"{if b,e:=hex.DecodeString(c.Token);e!=nil||len(b)!=16{return errors.New("peer/echo token must be exactly 32 hex characters")};if len(c.Accounts)!=1{return errors.New("paired echo requires one dedicated shared test account")}}
 if len(c.Sizes)==0||len(c.Sizes)>64||len(c.Parallel)==0||len(c.Parallel)>64{return errors.New("empty or excessive sweep configuration")}
 var sum float64
 for _,s:=range c.Sizes{if s<1||s>32_000_000{return errors.New("payload size outside 1..32000000 explicit safety range")};sum+=float64(s)}
 var workers float64
 for _,n:=range c.Parallel{if n<1||n>c.MaxConnections/2{return errors.New("parallel workers exceed explicitly selected connection budget")};workers+=float64(n)}
 need:=sum*float64(c.Samples)*5
 if c.Mode=="bench"{need=sum*(float64(c.Samples)*4+workers*float64(c.Messages)*5)}
 if need>float64(c.BudgetMB)*1e6{return fmt.Errorf("planned payload %.2f MB exceeds selected payload budget %d MB",need/1e6,c.BudgetMB)}
 return nil
}
type Sample struct {
 Phase string
 Parallel int
 Worker int
 Account int
 PayloadBytes int64
 MessageBytes int64
 MS float64
 WireTX uint64
 WireRX uint64
 Result string
}
type Group struct {
 Phase string
 Parallel int
 Size int
 PayloadTX int64
 PayloadRX int64
 WallMS float64
 TXMbps float64
 RXMbps float64
 Result string
}
type Stats struct{ N int; Failures int; Min float64; Median float64; P95 float64; Max float64 }
type Report struct {
 Version string
 Mode string
 StartedUTC string
 EndedUTC string
 Configuration map[string]any
 Capabilities map[int][]string
 Samples []Sample
 Groups []Group
 Summaries map[string]Stats
 Warnings []string
 Result string
}
type collector struct{mu sync.Mutex;r Report}
func (l *collector) add(s Sample){l.mu.Lock();defer l.mu.Unlock();l.r.Samples=append(l.r.Samples,s)}
func (l *collector) warn(s string){l.mu.Lock();defer l.mu.Unlock();l.r.Warnings=append(l.r.Warnings,s)}
func (l *collector) cap(i int,caps imap.CapSet){l.mu.Lock();defer l.mu.Unlock();a:=[]string{};for c:=range caps{a=append(a,string(c))};sort.Strings(a);l.r.Capabilities[i]=a}
func ms(d time.Duration)float64{return float64(d)/float64(time.Millisecond)}
func outcome(err error)string{if err==nil{return "ok"};if errors.Is(err,context.Canceled){return "cancelled"};if errors.Is(err,context.DeadlineExceeded){return "timeout"};return fmt.Sprintf("failed:%T",err)}
func quantile(v []float64,p float64)float64{if len(v)==0{return 0};return v[int(math.Ceil(p*float64(len(v))))-1]}
func (l *collector) finalize(){
 l.r.EndedUTC=time.Now().UTC().Format(time.RFC3339Nano)
 v:=map[string][]float64{};failed:=map[string]int{}
 for _,s:=range l.r.Samples{k:=fmt.Sprintf("%s/p%d/bytes%d",s.Phase,s.Parallel,s.PayloadBytes);if s.Result=="ok"{v[k]=append(v[k],s.MS)}else{failed[k]++}}
 for k,a:=range v{sort.Float64s(a);l.r.Summaries[k]=Stats{N:len(a),Failures:failed[k],Min:a[0],Median:quantile(a,.5),P95:quantile(a,.95),Max:a[len(a)-1]}}
 for k,n:=range failed{if _,ok:=l.r.Summaries[k];!ok{l.r.Summaries[k]=Stats{Failures:n}}}
}
type counted struct{net.Conn;tx,rx atomic.Uint64}
func(c *counted)Read(p []byte)(int,error){n,e:=c.Conn.Read(p);c.rx.Add(uint64(n));return n,e}
func(c *counted)Write(p []byte)(int,error){n,e:=c.Conn.Write(p);c.tx.Add(uint64(n));return n,e}
type link struct{c *imapclient.Client;raw *counted;stop func()bool;events chan uint32;caps imap.CapSet}
func (x *link)close(){if x==nil{return};x.stop();_ = x.raw.Close();_ = x.c.Close()}
func open(ctx context.Context,c Config,idx,w,n int,l *collector)(*link,error){
 host,_,_:=net.SplitHostPort(c.Address);a:=c.Accounts[idx]
 st:=time.Now();_,err:=net.DefaultResolver.LookupHost(ctx,host);l.add(Sample{Phase:"dns",Parallel:n,Worker:w,Account:idx,MS:ms(time.Since(st)),Result:outcome(err)});if err!=nil{return nil,err}
 st=time.Now();conn,err:=(&net.Dialer{Timeout:30*time.Second}).DialContext(ctx,"tcp",c.Address)
 l.add(Sample{Phase:"tcp-connect",Parallel:n,Worker:w,Account:idx,MS:ms(time.Since(st)),Result:outcome(err)});if err!=nil{return nil,err}
 raw:=&counted{Conn:conn};stop:=context.AfterFunc(ctx,func(){_ = raw.Close()})
 tlsCfg:=&tls.Config{ServerName:host,MinVersion:tls.VersionTLS12}
 if c.CAPem!=""{roots,er:=x509.SystemCertPool();if er!=nil||roots==nil{roots=x509.NewCertPool()};if !roots.AppendCertsFromPEM([]byte(c.CAPem)){stop();raw.Close();return nil,errors.New("invalid CA PEM")};tlsCfg.RootCAs=roots}
 tc:=tls.Client(raw,tlsCfg);st=time.Now();err=tc.HandshakeContext(ctx)
 l.add(Sample{Phase:"tls",Parallel:n,Worker:w,Account:idx,MS:ms(time.Since(st)),WireTX:raw.tx.Load(),WireRX:raw.rx.Load(),Result:outcome(err)})
 if err!=nil{stop();raw.Close();return nil,err}
 ev:=make(chan uint32,16)
 cli:=imapclient.New(tc,&imapclient.Options{UnilateralDataHandler:&imapclient.UnilateralDataHandler{Mailbox:func(d *imapclient.UnilateralDataMailbox){if d.NumMessages!=nil{select{case ev<-*d.NumMessages:default:}}}}})
 x:=&link{c:cli,raw:raw,stop:stop,events:ev}
 err=x.timed(l,"greeting",n,w,idx,0,0,func()error{return cli.WaitGreeting()})
 if err==nil{err=x.timed(l,"login",n,w,idx,0,0,func()error{return cli.Login(a.User,a.Password).Wait()})}
 if err!=nil{x.close();return nil,err}
 x.caps=cli.Caps();l.cap(idx,x.caps)
 return x,nil
}
func(x *link)timed(l *collector,phase string,n,w,a int,payload,msg int,fn func()error)error{
 tx,rx:=x.raw.tx.Load(),x.raw.rx.Load();st:=time.Now();err:=fn()
 l.add(Sample{Phase:phase,Parallel:n,Worker:w,Account:a,PayloadBytes:int64(payload),MessageBytes:int64(msg),MS:ms(time.Since(st)),WireTX:x.raw.tx.Load()-tx,WireRX:x.raw.rx.Load()-rx,Result:outcome(err)})
 return err
}
// Generate deterministic, unique synthetic contents. No application traffic is accepted.
func message(seed string,seq,size int,encoding string)[]byte{
 b:=make([]byte,size)
 for i:=0;i<len(b);i+=32{h:=sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d",seed,seq,i)));copy(b[i:],h[:])}
 var enc string
 if encoding=="ascii"{for i:=range b{b[i]=33+b[i]%90};enc="7bit"}else{enc="base64";b=[]byte(base64.StdEncoding.EncodeToString(b))}
 var buf bytes.Buffer
 fmt.Fprintf(&buf,"From: probe@example.invalid\r\nTo: probe@example.invalid\r\nSubject: infrastructure probe\r\nMIME-Version: 1.0\r\nContent-Type: application/octet-stream\r\nContent-Transfer-Encoding: %s\r\n\r\n",enc)
 for len(b)>0{n:=76;if n>len(b){n=len(b)};buf.Write(b[:n]);buf.WriteString("\r\n");b=b[n:]}
 return buf.Bytes()
}
func appendMsg(x *link,folder string,b []byte)error{
 cmd:=x.c.Append(folder,int64(len(b)),nil)
 n,err:=cmd.Write(b);if err==nil&&n!=len(b){err=errors.New("short literal write")}
 ce:=cmd.Close();if err!=nil{return err};if ce!=nil{return ce};_,err=cmd.Wait();return err
}
func fetchMsg(x *link,seq uint32,expected []byte)error{
 res,err:=x.c.Fetch(imap.SeqSetNum(seq),&imap.FetchOptions{BodySection:[]*imap.FetchItemBodySection{{Peek:true}}}).Collect()
 if err!=nil{return err}
 if len(res)!=1||len(res[0].BodySection)!=1||!bytes.Equal(res[0].BodySection[0].Bytes,expected){return errors.New("body integrity mismatch")}
 return nil
}
func selectBox(x *link,folder string)error{_,e:=x.c.Select(folder,&imap.SelectOptions{ReadOnly:true}).Wait();return e}
func (x *link)waitPoll(ctx context.Context,seq uint32,c Config)(error){
 for {
  s,err:=x.c.Search(&imap.SearchCriteria{},nil).Wait();if err!=nil{return err}
  a:=s.AllSeqNums();if len(a)>=int(seq){return nil}
  t:=time.NewTimer(time.Duration(c.PollMS)*time.Millisecond)
  select{case <-ctx.Done():t.Stop();return ctx.Err();case <-t.C:}
 }
}
func (x *link)drainEvents(){for{select{case <-x.events:default:return}}}
type pair struct{wr,rd *link;folder string;idx,w,n int;owned bool}
func newPair(ctx context.Context,c Config,l *collector,idx,w,n int,folder string,create bool)(p *pair,err error){
 p=&pair{idx:idx,w:w,n:n,folder:folder}
 defer func(){if err!=nil{p.close(l)}}()
 p.wr,err=open(ctx,c,idx,w,n,l);if err!=nil{return}
 if create{err=p.wr.timed(l,"create",n,w,idx,0,0,func()error{return p.wr.c.Create(folder,nil).Wait()});if err!=nil{return};p.owned=true}
 p.rd,err=open(ctx,c,idx,w,n,l);if err!=nil{return}
 err=p.rd.timed(l,"select",n,w,idx,0,0,func()error{return selectBox(p.rd,folder)})
 return
}
func(p *pair)close(l *collector){if p==nil{return};p.rd.close();if p.owned&&p.wr!=nil{
 e:=p.wr.timed(l,"delete-owned-folder",p.n,p.w,p.idx,0,0,func()error{return p.wr.c.Delete(p.folder).Wait()})
 if e!=nil{l.warn("cleanup incomplete; inspect only owned test folder "+p.folder)}
 };p.wr.close()}
func(p *pair)append(l *collector,phase string,b []byte,size int)error{return p.wr.timed(l,phase,p.n,p.w,p.idx,size,len(b),func()error{return appendMsg(p.wr,p.folder,b)})}
func(p *pair)fetch(l *collector,phase string,seq uint32,b []byte,size int)error{return p.rd.timed(l,phase,p.n,p.w,p.idx,size,len(b),func()error{return fetchMsg(p.rd,seq,b)})}
func visibility(ctx context.Context,c Config,l *collector,size int,idle bool)error{
 p,e:=newPair(ctx,c,l,0,0,1,"RAWINFRA-"+NewToken(),true);if e!=nil{return e};defer p.close(l)
 phase:="visibility-search";if idle{phase="visibility-idle";if !p.rd.caps.Has(imap.CapIdle){l.warn("IDLE not advertised; IDLE measurement skipped");return nil}}
 for j:=1;j<=c.Samples;j++{
  b:=message(p.folder,j,size,c.Encoding)
  var cmd *imapclient.IdleCommand
  if idle{p.rd.drainEvents();cmd,e=p.rd.c.Idle();if e!=nil{return e}}
  st:=time.Now();done:=make(chan error,1)
  go func(){done<-p.append(l,"visibility-append-tag",b,size)}()
  if idle{
   waiting:=true
   for waiting{select{case <-ctx.Done():e=ctx.Err();waiting=false;case count:=<-p.rd.events:if count>=uint32(j){waiting=false}}}
   elapsed:=ms(time.Since(st));l.add(Sample{Phase:phase,Parallel:1,PayloadBytes:int64(size),MS:elapsed,Result:outcome(e)})
   if ce:=cmd.Close();e==nil{e=ce};if ce:=cmd.Wait();e==nil{e=ce}
  }else{
   e=p.rd.waitPoll(ctx,uint32(j),c);l.add(Sample{Phase:phase,Parallel:1,PayloadBytes:int64(size),MS:ms(time.Since(st)),Result:outcome(e)})
  }
  ae:=<-done;if e!=nil{return e};if ae!=nil{return ae}
  if e=p.fetch(l,"visibility-verify",uint32(j),b,size);e!=nil{return e}
 }
 return nil
}
func parallel(n int,fn func(int)error)error{
 var wg sync.WaitGroup;errs:=make([]error,n)
 for i:=0;i<n;i++{wg.Add(1);go func(i int){defer wg.Done();errs[i]=fn(i)}(i)};wg.Wait()
 for _,e:=range errs{if e!=nil{return e}};return nil
}
func phaseGroup(l *collector,phase string,n,size int,tx,rx int64,fn func()error)error{
 st:=time.Now();e:=fn();d:=time.Since(st)
 // Do not credit an incomplete or unverified phase as achieved goodput.
 g:=Group{Phase:phase,Parallel:n,Size:size,WallMS:ms(d),Result:outcome(e)}
 if e==nil{g.PayloadTX=tx;g.PayloadRX=rx;g.TXMbps=float64(tx)*8/d.Seconds()/1e6;g.RXMbps=float64(rx)*8/d.Seconds()/1e6}
 l.r.Groups=append(l.r.Groups,g);return e
}
func group(ctx context.Context,c Config,l *collector,n,size int)error{
 pairs:=make([]*pair,n)
 defer func(){for _,p:=range pairs{p.close(l)}}()
 e:=parallel(n,func(i int)error{p,er:=newPair(ctx,c,l,i%len(c.Accounts),i,n,"RAWINFRA-"+NewToken(),true);if er==nil{pairs[i]=p};return er});if e!=nil{return e}
 total:=int64(n)*int64(size)*int64(c.Messages)
 // Separate APPEND/FETCH baselines and a concurrent read/write phase. Each
 // worker has an isolated folder; independent workers may share a login.
 up:=func(i,offset int,phase string)error{p:=pairs[i];for j:=1;j<=c.Messages;j++{if e:=ctx.Err();e!=nil{return e};b:=message(p.folder,j+offset,size,c.Encoding);if e:=p.append(l,phase,b,size);e!=nil{return e}};return nil}
 down:=func(i,offset int,phase string)error{p:=pairs[i];for j:=1;j<=c.Messages;j++{if e:=ctx.Err();e!=nil{return e};b:=message(p.folder,j+offset,size,c.Encoding);if e:=p.fetch(l,phase,uint32(j+offset),b,size);e!=nil{return e}};return nil}
 if e=phaseGroup(l,"append-only",n,size,total,0,func()error{return parallel(n,func(i int)error{return up(i,0,"bulk-append")})});e!=nil{return e}
 if e=phaseGroup(l,"fetch-only",n,size,0,total,func()error{return parallel(n,func(i int)error{return down(i,0,"bulk-fetch")})});e!=nil{return e}
 if e=phaseGroup(l,"simultaneous-append-fetch",n,size,total,total,func()error{return parallel(2*n,func(i int)error{if i<n{return up(i,c.Messages,"duplex-append")};return down(i-n,0,"duplex-fetch")})});e!=nil{return e}
 // Verify all newly appended duplex bodies separately; group results are invalid
 // when this audit fails.
 e=parallel(n,func(i int)error{return down(i,c.Messages,"duplex-verify")})
 if e!=nil{last:=&l.r.Groups[len(l.r.Groups)-1];last.Result="integrity-audit-failed";last.PayloadTX=0;last.PayloadRX=0;last.TXMbps=0;last.RXMbps=0}
 return e
}
func benchmark(ctx context.Context,c Config,l *collector,progress func(string))error{
 // Measure setup and serial commands on every supplied account, even if the
 // smallest concurrency sweep does not use all of them.
 for i:=range c.Accounts{
  p,e:=newPair(ctx,c,l,i,0,1,"RAWINFRA-"+NewToken(),true);if e!=nil{return e}
  for j:=0;j<c.Samples&&e==nil;j++{
   e=p.wr.timed(l,"noop",1,0,i,0,0,func()error{return p.wr.c.Noop().Wait()})
   if e==nil{e=p.wr.timed(l,"status",1,0,i,0,0,func()error{_,er:=p.wr.c.Status(p.folder,&imap.StatusOptions{NumMessages:true,UIDNext:true,UIDValidity:true}).Wait();return er})}
   if e==nil{e=p.rd.timed(l,"empty-search",1,0,i,0,0,func()error{_,er:=p.rd.c.Search(&imap.SearchCriteria{},nil).Wait();return er})}
  }
  p.close(l);if e!=nil{return e}
 }
 for _,s:=range c.Sizes{
  progress(fmt.Sprintf("Visibility %d B",s))
  if e:=visibility(ctx,c,l,s,false);e!=nil{return e}
  if e:=visibility(ctx,c,l,s,true);e!=nil{return e}
 }
 for _,n:=range c.Parallel{for _,s:=range c.Sizes{
  progress(fmt.Sprintf("Transfers %d workers / %d B",n,s))
  if e:=group(ctx,c,l,n,s);e!=nil{return e}
 }}
 return nil
}
func echoRun(ctx context.Context,c Config,l *collector,progress func(string))(err error){
 // The peer creates both unique folders; only the peer is permitted to delete
 // them. Client and peer must agree on the selected sizes/samples/encoding.
 req:="RAWINFRA-"+c.Token+"-REQUEST";rep:="RAWINFRA-"+c.Token+"-REPLY"
 w,e:=open(ctx,c,0,0,1,l);if e!=nil{return e};defer w.close()
 var owned []string
 defer func(){for _,f:=range owned{if e:=w.timed(l,"delete-owned-folder",1,0,0,0,0,func()error{return w.c.Delete(f).Wait()});e!=nil{l.warn("cleanup incomplete; inspect only owned test folder "+f)}}}()
 if c.Mode=="peer"{for _,f:=range []string{req,rep}{if e=w.c.Create(f,nil).Wait();e!=nil{return e};owned=append(owned,f)}}
 rd,e:=open(ctx,c,0,0,1,l);if e!=nil{return e};defer rd.close()
 incoming,outgoing:=rep,req;if c.Mode=="peer"{incoming,outgoing=req,rep}
 if e=selectBox(rd,incoming);e!=nil{return e}
 if c.Mode=="peer"{progress("READY: paired echo test folders created")}
 seq:=0
 for _,size:=range c.Sizes{for j:=0;j<c.Samples;j++{
  seq++;b:=message(c.Token,seq,size,c.Encoding)
  if c.Mode=="echo"{
   st:=time.Now()
   e=w.timed(l,"echo-request-append",1,0,0,size,len(b),func()error{return appendMsg(w,outgoing,b)})
   if e==nil{e=rd.waitPoll(ctx,uint32(seq),c)};if e==nil{e=fetchMsg(rd,uint32(seq),b)}
   l.add(Sample{Phase:"paired-echo-rtt",Parallel:1,PayloadBytes:int64(size),MS:ms(time.Since(st)),Result:outcome(e)})
  }else{
   e=rd.waitPoll(ctx,uint32(seq),c);if e==nil{e=fetchMsg(rd,uint32(seq),b)}
   if e==nil{e=w.timed(l,"echo-reply-append",1,0,0,size,len(b),func()error{return appendMsg(w,outgoing,b)})}
  }
  if e!=nil{return e}
 }}
 // Final explicit completion acknowledgment prevents deleting the reply
 // mailbox before the client has fetched the last response.
 ack:=message(c.Token,seq+1,32,c.Encoding)
 if c.Mode=="echo"{return appendMsg(w,req,ack)}
 if e=rd.waitPoll(ctx,uint32(seq+1),c);e!=nil{return e};return fetchMsg(rd,uint32(seq+1),ack)
}
func Run(parent context.Context,c Config,progress func(string))Report{
 if progress==nil{progress=func(string){}}
 l:=&collector{r:Report{Version:Version,Mode:c.Mode,StartedUTC:time.Now().UTC().Format(time.RFC3339Nano),Capabilities:map[int][]string{},Summaries:map[string]Stats{},Configuration:map[string]any{"account_count":len(c.Accounts),"sizes":c.Sizes,"parallel":c.Parallel,"samples":c.Samples,"messages":c.Messages,"budget_mb":c.BudgetMB,"max_connections":c.MaxConnections,"poll_ms":c.PollMS,"timeout_sec":c.TimeoutSec,"encoding":c.Encoding}}}
 if e:=c.Validate();e!=nil{l.r.Result="invalid configuration";l.warn(e.Error());l.finalize();return l.r}
 ctx,cancel:=context.WithTimeout(parent,time.Duration(c.TimeoutSec)*time.Second);defer cancel()
 var e error;if c.Mode=="bench"{e=benchmark(ctx,c,l,progress)}else{e=echoRun(ctx,c,l,progress)}
 l.r.Result=outcome(e);if ctx.Err()!=nil{l.r.Result=outcome(ctx.Err())}
 if len(l.r.Warnings)>0&&l.r.Result=="ok"{l.r.Result="completed-with-warnings"}
 l.finalize();progress("Finished: "+l.r.Result);return l.r
}
func JSON(r Report)string{b,e:=json.MarshalIndent(r,"","  ");if e!=nil{return "{\"Result\":\"report encoding failed\"}"};return string(b)}
