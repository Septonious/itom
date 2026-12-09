package mailstream

import (
 "testing"
 "time"
)

func TestRC35FeedbackCostAvoidsOccupiedSlowTags(t *testing.T){
 service:=180*time.Millisecond
 free:=rc35FeedbackCost(service,0,0,0)
 coalesce:=rc35FeedbackCost(service,0,0,4)
 occupied:=rc35FeedbackCost(service,1,0,0)
 urgent:=rc35FeedbackCost(service,0,2,0)
 if free!=coalesce || occupied<=free || urgent<=occupied {t.Fatal(free,coalesce,occupied,urgent)}
 if rc35FeedbackCost(service,0,0,16)<=free {t.Fatal("full batch queue preferred")}
}
