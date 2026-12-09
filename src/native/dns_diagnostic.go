package mobile

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"itom.local/mailstream"
)

// DNSDiagnostic owns an explicit, cancellable foreground-only test. No native
// VPN Client, TUN stack, SOCKS listener, IMAP account or routing policy is built.
type DNSDiagnostic struct {
	mu sync.Mutex
	report mailstream.DNSDiagnosticReport
	stop context.CancelFunc
	done chan struct{}
}

var dnsDiagnosticGate struct {
	sync.Mutex
	active *DNSDiagnostic
}

func StartDNSDiagnostic(raw string) (*DNSDiagnostic,error) {
	if len(raw)>32768 {return nil,errors.New("DNS_DIAGNOSTIC_CONFIG")}
	var cfg struct{
		DNS mailstream.DNSConfig `json:"dns_transport"`
		UID string `json:"uid"`
		Key string `json:"key"`
	}
	if json.Unmarshal([]byte(raw),&cfg)!=nil || cfg.DNS.Validate()!=nil {return nil,errors.New("DNS_DIAGNOSTIC_CONFIG")}
	key,err:=hex.DecodeString(cfg.Key)
	if err!=nil || len(key)!=32 {clear(key);return nil,errors.New("DNS_DIAGNOSTIC_CONFIG")}
	// Diagnostic configuration must contain literal resolver addresses.
	// Validation in mailstream/core owns canonical DNS profile validation.
	uid:=cfg.UID
	config:=cfg.DNS
	cfg.Key=""
	dnsDiagnosticGate.Lock()
	defer dnsDiagnosticGate.Unlock()
	if dnsDiagnosticGate.active!=nil {clear(key);return nil,errors.New("DNS_DIAGNOSTIC_BUSY")}
	ctx,cancel:=context.WithTimeout(context.Background(),4*time.Minute)
	d:=&DNSDiagnostic{report:mailstream.DNSDiagnosticReport{State:"discovering"},stop:cancel,done:make(chan struct{})}
	dnsDiagnosticGate.active=d
	go func(){
		defer clear(key)
		defer cancel()
		defer func(){
			dnsDiagnosticGate.Lock()
			if dnsDiagnosticGate.active==d {dnsDiagnosticGate.active=nil}
			close(d.done)
			dnsDiagnosticGate.Unlock()
		}()
		err:=mailstream.RunDNSDiagnostic(ctx,config,uid,key,func(report mailstream.DNSDiagnosticReport){
			d.mu.Lock()
			d.report=report
			d.mu.Unlock()
		})
		d.mu.Lock()
		if err!=nil {
			if errors.Is(ctx.Err(),context.Canceled) {d.report.State="cancelled"} else {
				d.report.State="failed"
				d.report.Error="DNS test unavailable, interrupted, or rejected by server"
			}
		} else {d.report.State="complete"}
		d.mu.Unlock()
	}()
	return d,nil
}

func (d *DNSDiagnostic) Cancel() {if d!=nil {d.stop()}}
func (d *DNSDiagnostic) Snapshot() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	b,_:=json.Marshal(d.report)
	return string(b)
}

// A normal native startup preempts any outstanding diagnostic run, including
// startup via Quick Settings. Join before starting provider/VPN resources.
func cancelActiveDNSDiagnostic() {
	dnsDiagnosticGate.Lock()
	d:=dnsDiagnosticGate.active
	if d!=nil {d.Cancel()}
	dnsDiagnosticGate.Unlock()
	if d!=nil {<-d.done}
}
