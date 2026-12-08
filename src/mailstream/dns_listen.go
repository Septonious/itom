package mailstream

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// Listen starts both DNS transports on one explicitly configured local
// address. If either bind fails, neither listener is retained.
func (a *DNSAuthority) Listen(ctx context.Context, address string, report func(error)) (func(), error) {
	packet, err := net.ListenPacket("udp", address)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", packet.LocalAddr().String())
	if err != nil {
		packet.Close()
		return nil, err
	}
	udp := &dns.Server{PacketConn: packet, Handler: a.Handler(), UDPSize: 4096}
	tcp := &dns.Server{Listener: listener, Handler: a.Handler(), MaxTCPQueries: -1, IdleTimeout: func() time.Duration { return 30 * time.Second }}
	var wg sync.WaitGroup
	for _, server := range []*dns.Server{udp, tcp} {
		wg.Go(func() {
			if e := server.ActivateAndServe(); e != nil && ctx.Err() == nil && report != nil {
				report(e)
			}
		})
	}
	var once sync.Once
	closeAll := func() {
		once.Do(func() {
			deadline, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = udp.ShutdownContext(deadline)
			_ = tcp.ShutdownContext(deadline)
			_ = packet.Close()
			_ = listener.Close()
			wg.Wait()
		})
	}
	stop := context.AfterFunc(ctx, closeAll)
	return func() { stop(); closeAll() }, nil
}
