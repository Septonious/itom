package mailstream

// The data actor also issues authenticated housekeeping APPENDs on the
// control writer. Its in-flight commands are not represented in the
// interactive publisher's semaphore. Include both owners in the routing
// estimate without changing either actor's actual admission or recovery
// reserve. This is intentionally a scheduling hint, not a shared lock.
func (p *mailPipe) rc35WriterUsed() int {
 n:=len(p.interactiveTags)
 if rc35SharedOccupancyEnabled {n+=max(0,int(p.actorControlActive.Load()))}
 return n
}
