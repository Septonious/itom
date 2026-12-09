package mailstream

import "testing"

func TestRC35BackgroundReceiptClassification(t *testing.T) {
 for _,kind:=range []byte{frameWindow,frameCapacityReport,frameAccountHealth,frameControlRead,frameControlCollected}{
  if rc35BackgroundReceipt(kind)!=rc35BackgroundReceiptsEnabled {t.Fatalf("background classification %d",kind)}
 }
 for _,kind:=range []byte{frameData,frameOpen,frameOpenOK,framePing,framePong,frameFIN,frameReset,frameGrantUpdate,frameGrantAck,frameStorageRecovered,frameStoragePressure,frameSegment,frameRetired,frameCollect,frameCollected}{
  if rc35BackgroundReceipt(kind){t.Fatalf("urgent frame classified as background %d",kind)}
 }
}
