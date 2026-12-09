package relay

import (
	"context"
	"io"
	"net"
	"time"
)

// RTTTarget is an authenticated in-process service, never a DNS name to
// resolve or an external destination to dial.
const RTTTarget = "rtt.exit.itom.invalid:1"
const RTTNonceBytes = 16
const RTTDirect byte = 1
const RTTExit byte = 2

// OpenRTTEcho returns a bounded synthetic echo stream. Each reply carries
// its actual termination scope and the exact challenge. No arbitrary egress.
func OpenRTTEcho(ctx context.Context, scope byte) net.Conn {
	local,peer:=net.Pipe()
	go func(){
		defer peer.Close()
		stop:=context.AfterFunc(ctx,func(){_ = peer.Close()})
		defer stop()
		_ = peer.SetDeadline(time.Now().Add(75*time.Second))
		var reply [1+RTTNonceBytes]byte
		reply[0]=scope
		for range 4096 {
			if _,err:=io.ReadFull(peer,reply[1:]);err!=nil {return}
			if n,err:=peer.Write(reply[:]);err!=nil || n!=len(reply) {return}
		}
	}()
	return local
}
