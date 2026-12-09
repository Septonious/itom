package mailstream

import "testing"

func TestRC35SharedWriterOccupancy(t *testing.T) {
 p:=&mailPipe{interactiveTags:make(chan struct{},2)}
 p.actorControlActive.Store(1)
 want:=0
 if rc35SharedOccupancyEnabled {want=1}
 if got:=p.rc35WriterUsed();got!=want{t.Fatal(got,want)}
 p.interactiveTags<-struct{}{}
 if got:=p.rc35WriterUsed();got!=want+1{t.Fatal(got,want+1)}
 if rc35SharedOccupancyEnabled&&rc35UrgentWriterAvailable(0,p.rc35WriterUsed(),2,false){t.Fatal("actor-owned control command invisible")}
 p.actorControlActive.Add(-1)
 if p.rc35WriterUsed()!=1 {t.Fatal("completed actor command remained occupied")}
}
