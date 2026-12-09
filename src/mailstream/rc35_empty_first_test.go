package mailstream

import "testing"

func TestRC35UrgentWriterEmptyFirst(t *testing.T) {
 if !rc35UrgentWriterAvailable(0,0,2,true){t.Fatal("empty writer rejected")}
 if rc35UrgentWriterAvailable(0,1,2,true){t.Fatal("occupied writer selected in empty pass")}
 if !rc35UrgentWriterAvailable(0,1,2,false){t.Fatal("available tag fallback lost")}
 if rc35UrgentWriterAvailable(1,0,2,true)||rc35UrgentWriterAvailable(0,2,2,false){t.Fatal("busy writer admitted as idle")}
}
