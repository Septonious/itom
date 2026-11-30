package measure

import "time"

type kernelTCP struct{ RTTus, VariationUS, RTOus, CongestionWindowSegments, Unacked, MSS, PathMTU, Retransmissions uint32 }
type SocketSample struct {
	ID                        uint64
	Account, Worker, Parallel int
	Remote, When, TCPStatus   string
	EndMS                     float64
	TX, RX                    uint64
	TCP                       *kernelTCP
}

func (c *counted) snapshot(when string) {
	q, e := readTCP(c.Conn)
	row := SocketSample{ID: c.id, Account: c.account, Worker: c.worker, Parallel: c.parallel, Remote: c.RemoteAddr().String(), When: when, TCPStatus: outcome(e), TCP: q, EndMS: ms(time.Since(c.collector.start)), TX: c.tx.Load(), RX: c.rx.Load()}
	c.collector.mu.Lock()
	c.collector.r.Sockets = append(c.collector.r.Sockets, row)
	c.collector.mu.Unlock()
}
func (c *counted) Close() error {
	c.once.Do(func() { c.snapshot("close"); c.closeErr = c.Conn.Close() })
	return c.closeErr
}
