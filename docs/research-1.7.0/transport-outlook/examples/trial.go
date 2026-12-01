package outlook

type Window struct {
	SinkBytes                          uint64
	Seconds, SmallP95MS                float64
	EnoughSamples, Backlogged, Stalled bool
}

// Compare one direction and one traffic class with its pre-trial baseline.
// The caller supplies hysteresis margins derived from baseline variation.
func KeepExtraWorker(base, trial Window, gainFraction, tailSlackMS float64) bool {
	if !base.EnoughSamples || !trial.EnoughSamples ||
		!base.Backlogged || !trial.Backlogged || trial.Stalled ||
		base.Seconds <= 0 || trial.Seconds <= 0 ||
		gainFraction < 0 || tailSlackMS < 0 {
		return false
	}
	before := float64(base.SinkBytes) / base.Seconds
	after := float64(trial.SinkBytes) / trial.Seconds
	return after > before*(1+gainFraction) &&
		trial.SmallP95MS <= base.SmallP95MS+tailSlackMS
}
