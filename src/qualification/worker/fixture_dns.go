package main

// Local-only diagnostic DNS network. Uses the production authority and native
// client; forwards unchanged DNS messages between loopback endpoints.
import (
    "context"
    "fmt"
    "net"
    "sync"
    "sync/atomic"
    "time"

    "github.com/miekg/dns"
    "itom.local/core/servercfg"
    "itom.local/mailstream"
)

type fixtureDNS struct {
    ctx context.Context
    cancel context.CancelFunc
    servers []*dns.Server
    group sync.WaitGroup
    once sync.Once
    delay time.Duration
    mode string
    authority string
    blocked atomic.Bool
    queries atomic.Uint64
    replies atomic.Uint64
    drops atomic.Uint64
    failures atomic.Uint64
    slots chan struct{}
}

func newFixtureDNS(parent context.Context, cfg *servercfg.Config, mode string, rtt time.Duration) (*fixtureDNS,error) {
    if mode=="off" { return nil,nil }
    if mode!="healthy" && mode!="slow" && mode!="outage" && mode!="parallel" {
        return nil,fmt.Errorf("unknown local DNS fixture mode: %s",mode)
    }
    if rtt<0 || rtt>time.Second { return nil,fmt.Errorf("invalid local DNS propagation RTT") }
    // Reserve a loopback high port for the actual server authority. The
    // worker exclusively owns the generated local fixture endpoints.
    pc,err:=net.ListenPacket("udp","127.0.0.1:0")
    if err!=nil { return nil,err }
    authority:=pc.LocalAddr().String()
    pc.Close()
    ctx,cancel:=context.WithCancel(parent)
    f:=&fixtureDNS{ctx:ctx,cancel:cancel,delay:rtt/2,mode:mode,authority:authority,slots:make(chan struct{},64)}
    config:=&servercfg.DNSTransport{Listen:authority,DNSConfig:mailstream.DNSConfig{
        Domain:"fixture-dns.test",ParallelFeedback:mode=="parallel"}}
    fail:=func(e error)(*fixtureDNS,error){f.Close();return nil,e}
    for i:=2;i<=21;i++ {
        host:=fmt.Sprintf("127.0.0.%d",i)
        address:=net.JoinHostPort(host,"53")
        udp,e:=net.ListenPacket("udp",address)
        if e!=nil {return fail(e)}
        tcp,e:=net.Listen("tcp",address)
        if e!=nil {udp.Close();return fail(e)}
        for _,srv:=range []*dns.Server{
            {PacketConn:udp,Handler:dns.HandlerFunc(f.forward),UDPSize:4096},
            {Listener:tcp,Handler:dns.HandlerFunc(f.forward),MaxTCPQueries:-1},
        } {
            ready:=make(chan struct{})
            srv.NotifyStartedFunc=func(){close(ready)}
            f.servers=append(f.servers,srv)
            f.group.Go(func(){if e:=srv.ActivateAndServe();e!=nil && f.ctx.Err()==nil {f.failures.Add(1)}})
            select {
            case <-ready:
            case <-ctx.Done():return fail(ctx.Err())
            case <-time.After(2*time.Second):return fail(fmt.Errorf("local DNS listener startup: %s",address))
            }
        }
        config.Resolvers=append(config.Resolvers,host)
    }
    if e:=config.Validate();e!=nil {return fail(e)}
    cfg.DNS=config
    return f,nil
}

func (f *fixtureDNS) wait() bool {
    if f.delay==0 {return f.ctx.Err()==nil}
    timer:=time.NewTimer(f.delay)
    defer timer.Stop()
    select {case <-timer.C:return !f.blocked.Load();case <-f.ctx.Done():return false}
}

func (f *fixtureDNS) forward(w dns.ResponseWriter,req *dns.Msg) {
    f.queries.Add(1)
    if f.blocked.Load() {f.drops.Add(1);return}
    select {case f.slots<-struct{}{}:defer func(){<-f.slots}();default:f.drops.Add(1);return}
    if !f.wait() {f.drops.Add(1);return}
    protocol:="udp"
    if w.RemoteAddr().Network()=="tcp" {protocol="tcp"}
    client:=&dns.Client{Net:protocol,Timeout:1500*time.Millisecond}
    reply,_,e:=client.ExchangeContext(f.ctx,req,f.authority)
    if e!=nil || reply==nil {f.failures.Add(1);return}
    if !f.wait() || f.blocked.Load() {f.drops.Add(1);return}
    if e=w.WriteMsg(reply);e!=nil {f.failures.Add(1);return}
    f.replies.Add(1)
}

func (f *fixtureDNS) phase(name string) {
    if f==nil || f.mode!="outage" {return}
    f.blocked.Store(name=="download" || name=="upload" || name=="duplex")
}
func (f *fixtureDNS) evidence() map[string]any {
    if f==nil {return map[string]any{"mode":"off"}}
    return map[string]any{"mode":f.mode,"propagation_rtt_ms":float64(f.delay*2)/float64(time.Millisecond),
        "queries":f.queries.Load(),"replies":f.replies.Load(),"drops":f.drops.Load(),"failures":f.failures.Load()}
}
func (f *fixtureDNS) Close() {
    if f==nil {return}
    f.once.Do(func(){
        f.cancel()
        deadline,cancel:=context.WithTimeout(context.Background(),3*time.Second)
        defer cancel()
        for _,srv:=range f.servers {_=srv.ShutdownContext(deadline)}
        f.group.Wait()
    })
}
