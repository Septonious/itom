package mailstream

// Attach a prefix of feedback already held by this publisher to an urgent
// publication. Never read a channel, start a timer, use a second slot, or
// move a record across a pipe or session boundary. The original signed
// records keep their individual charges until writeInteractiveBatch.
func foldFeedback(urgent, pending []mailWork) ([]mailWork, []mailWork) {
	if len(urgent) == 0 || len(urgent) >= 16 || len(pending) == 0 {
		return urgent, pending
	}
	first := urgent[0]
	kind, id, _, err := parseHeader(first.body)
	if err != nil || kind != sealed || first.target == nil {
		return urgent, pending
	}
	// Bound added serialization on a slow uplink, independently of the
	// much larger hard MIME limit. Leave oversized records on their queue.
	room := maxMailPlain - 6
	for _, w := range urgent {
		room -= len(w.body) + 4
	}
	room = min(room, 4096)
	for len(urgent) < 16 && len(pending) > 0 {
		w := pending[0]
		if !w.feedback || w.target != first.target || len(w.body)+4 > room {
			break
		}
		k, sid, _, err := parseHeader(w.body)
		if err != nil || k != sealed || sid != id {
			break
		}
		room -= len(w.body) + 4
		urgent = append(urgent, w)
		pending = pending[1:]
	}
	return urgent, pending
}

// readyFeedback is owned exclusively by publishInteractive. Keep a single
// FIFO prefix across preemption. A different writer or session is a barrier,
// even when more records are immediately available beyond that barrier.
func readyFeedback(pending []mailWork, carry *mailWork, queue <-chan mailWork) ([]mailWork, *mailWork) {
	if len(pending) == 0 {
		if carry != nil {
			pending, carry = append(pending, *carry), nil
		} else {
			select {
			case w := <-queue:
				pending = append(pending, w)
			default:
				return pending, nil
			}
		}
	}
	if carry != nil || len(pending) >= 16 || len(queue) == 0 {
		return pending, carry
	}
	_, id, _, err := parseHeader(pending[0].body)
	if err != nil {
		return pending, nil
	}
	size := 6
	for _, w := range pending {
		size += 4 + len(w.body)
	}
	for len(pending) < 16 {
		select {
		case w := <-queue:
			_, next, _, err := parseHeader(w.body)
			size += 4 + len(w.body)
			if err != nil || w.target != pending[0].target || id != next || size > maxMailPlain {
				return pending, &w
			}
			pending = append(pending, w)
		default:
			return pending, nil
		}
	}
	return pending, nil
}
