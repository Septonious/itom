package mailstream

// MailEvent is bounded protocol metadata. It never contains credentials,
// provider response strings, destinations, MIME headers or application bytes.
type MailEvent struct {
	Operation  string    `json:"operation"`
	Account    string    `json:"account"`
	Session    SessionID `json:"session"`
	Sequence   uint64    `json:"sequence"`
	Generation uint32    `json:"generation"`
	Control    bool      `json:"control"`
}

func (l *IMAPLink) note(operation, account string, packet []byte, generation uint32, control bool) {
	kind, id, sequence, err := parseHeader(packet)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	// This bounded scheduling hint never establishes a peer or a grant.
	if !l.client && operation == "received" && control && kind == hello && sequence == 0 {
		l.helloSession, l.helloAccount = id, account
	}
	if operation == "received" && control && kind == sealed {
		key := receivedRoute{id, sequence}
		if _, exists := l.receivedRoutes[key]; !exists {
			if len(l.receivedRoutes) == len(l.routeKeys) {
				delete(l.receivedRoutes, l.routeKeys[l.routeNext])
			}
			l.routeKeys[l.routeNext] = key
			l.routeNext = (l.routeNext + 1) % len(l.routeKeys)
		}
		l.receivedRoutes[key] = account
	}
	event := MailEvent{operation, account, id, sequence, generation, control}
	if len(l.events) < 512 {
		l.events = append(l.events, event)
	} else {
		l.events[l.eventNext] = event
		l.eventNext = (l.eventNext + 1) % len(l.events)
	}
}
func (l *IMAPLink) Events() []MailEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	events := make([]MailEvent, 0, len(l.events))
	events = append(events, l.events[l.eventNext:]...)
	return append(events, l.events[:l.eventNext]...)
}
