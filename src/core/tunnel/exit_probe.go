package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"time"

	"itom.local/core/relay"
)

const exitProbeFreshness = 8*time.Second

type ExitProbeSnapshot struct {
	ProbeSnapshot
	Route string
	SetupMillis int64
}

// A persistent ordinary DATA stream measures a round trip, not OPEN/TLS
// setup time. Periodically reopen it to pick up manager route changes.
// No arbitrary destination, and never substitute an ingress PING for failure.
func (c *Client) runExitProbe(ctx context.Context) {
	var conn net.Conn
	var opened time.Time
	var setupMillis int64
	defer func(){if conn!=nil {_=conn.Close()}}()
	ticker:=time.NewTicker(2*time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err()!=nil {return}
		if conn!=nil && time.Since(opened)>=60*time.Second {
			_ = conn.Close();conn=nil
		}
		call,stop:=context.WithTimeout(ctx,5*time.Second)
		var err error
		if conn==nil {
			at:=time.Now()
			conn,err=c.session.OpenTCP(call,relay.RTTTarget)
			setupMillis=time.Since(at).Milliseconds()
			opened=time.Now()
		}
		var rtt time.Duration
		var route string
		if err==nil {
			rtt,route,err=measureExitEcho(call,conn)
		}
		stop()
		if err!=nil && conn!=nil {_=conn.Close();conn=nil}
		if ctx.Err()!=nil {return}
		now:=time.Now()
		c.mu.Lock()
		p:=&c.exitProbe
		p.SampledAtMS=now.UnixMilli()
		p.SetupMillis=setupMillis
		p.Route=route
		if err!=nil {p.Failures++;p.RTTMillis=0;p.Failure=failureCode(err)} else {p.Samples++;p.RTTMillis=max(1,rtt.Milliseconds());p.Failure=""}
		copy:=*p
		c.mu.Unlock()
		if c.traceProbes && c.trace!=nil {
			_ = c.trace.record(map[string]any{"Event":"client_exit_probe","Revision":TransportRevision,"ProbeScope":"application_data_exit_echo","Route":copy.Route,"SampledAtMS":copy.SampledAtMS,"RTTUS":rtt.Microseconds(),"SetupMillis":setupMillis,"Failure":copy.Failure})
		}
		select {case <-ctx.Done():return;case <-c.session.Done():return;case <-ticker.C:}
	}
}

func measureExitEcho(ctx context.Context, conn net.Conn) (time.Duration,string,error) {
	if conn==nil {return 0,"",errors.New("EXIT_PROBE_UNAVAILABLE")}
	var nonce [relay.RTTNonceBytes]byte
	var reply [1+relay.RTTNonceBytes]byte
	if _,err:=rand.Read(nonce[:]);err!=nil {return 0,"",err}
	if deadline,ok:=ctx.Deadline();ok {_=conn.SetDeadline(deadline)}
	stop:=context.AfterFunc(ctx,func(){_ = conn.Close()})
	defer stop()
	at:=time.Now()
	if n,err:=conn.Write(nonce[:]);err!=nil || n!=len(nonce) {
		if err==nil {err=io.ErrShortWrite};return 0,"",err
	}
	if _,err:=io.ReadFull(conn,reply[:]);err!=nil {return 0,"",err}
	if !bytes.Equal(nonce[:],reply[1:]) {return 0,"",errors.New("EXIT_PROBE_MISMATCH")}
	var route string
	switch reply[0] {
	case relay.RTTDirect:route="direct"
	case relay.RTTExit:route="exit"
	default:return 0,"",errors.New("EXIT_PROBE_SCOPE")
	}
	if ctx.Err()!=nil {return 0,"",ctx.Err()}
	return time.Since(at),route,nil
}

func (c *Client) exitRTTLocked(now time.Time) int64 {
	p:=c.exitProbe
	if p.Failure!="" || p.SampledAtMS<=0 || now.Sub(time.UnixMilli(p.SampledAtMS))>exitProbeFreshness || now.UnixMilli()<p.SampledAtMS {return 0}
	return p.RTTMillis
}
