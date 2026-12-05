package mailstream

import (
	"testing"
	"time"
)

func TestRC3IdleControlCarrier(t *testing.T) {
	tune := compactDefaultTuning()
	tune.idleControl = true
	tune.useCurrentRuntime = true
	runCompactCarrierWithSkew(t, tune, 2<<20, 3*time.Millisecond, 15*time.Millisecond, true, 4, "duplex", rc11CarrierConfig{idle: true})
}
