package mailstream

import "context"

const maxControlReceiveBurst = 8

// The physical mailbox class is only a scheduling hint. All records still go
// through the same authenticated session decoder, with no additional trust.
func (l *IMAPLink) readerInput(data bool) chan []byte {
	if data && l.dataIncoming != nil {
		return l.dataIncoming
	}
	if !data && l.controlIncoming != nil {
		return l.controlIncoming
	}
	return l.incoming
}

// mergeIncoming retains at most one unsent DATA record locally. CONTROL may
// overtake that record while the output is blocked. After a bounded CONTROL
// burst, a waiting DATA record wins, preventing feedback-induced starvation.
// Channels belong to the link and are closed only after cancellation/join.
func mergeIncoming(ctx context.Context, control, data <-chan []byte, out chan<- []byte) {
	var pending []byte
	burst := 0
	for ctx.Err() == nil {
		if pending == nil {
			select {
			case pending = <-data:
			default:
			}
		}
		if burst < maxControlReceiveBurst || pending == nil {
			select {
			case c := <-control:
				select {
				case out <- c:
					burst++
				case <-ctx.Done():
					return
				}
				continue
			default:
			}
		}
		if pending == nil {
			select {
			case <-ctx.Done():
				return
			case pending = <-data:
			case c := <-control:
				select {
				case out <- c:
					burst++
				case <-ctx.Done():
					return
				}
			}
			continue
		}
		// A full burst guarantees one DATA handoff. Otherwise a new CONTROL
		// record can preempt the pending DATA even while the consumer waits.
		if burst >= maxControlReceiveBurst {
			select {
			case out <- pending:
				pending = nil
				burst = 0
			case <-ctx.Done():
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case out <- pending:
			pending = nil
			burst = 0
		case c := <-control:
			select {
			case out <- c:
				burst++
			case <-ctx.Done():
				return
			}
		}
	}
}
