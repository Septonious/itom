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
