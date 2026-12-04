package mailstream

// CompactGrantDecision reports an admission decision without exposing credentials.
type CompactGrantDecision struct {
	AtUS int64 `json:"at_us"`
	Account string `json:"account,omitempty"`
	Reason string `json:"reason"`
	Demand bool `json:"demand"`
	Configured int `json:"configured"`
	Granted int `json:"granted"`
	Goal int `json:"goal"`
	ServerMaximum int `json:"server_maximum"`
	SessionMaximum int `json:"session_maximum"`
	EndpointUsed int `json:"endpoint_used"`
	EndpointLimit int `json:"endpoint_limit"`
	AccountSessionLimit int `json:"account_session_limit"`
	PhysicalDenials int `json:"physical_denials"`
}

// CompactRosterTrace is a bounded session-owner snapshot, not an event log.
type CompactRosterTrace struct {
	Configured int `json:"configured"`
	Granted int `json:"granted"`
	RequestedMaximum int `json:"requested_maximum"`
	NegotiatedMaximum int `json:"negotiated_maximum"`
	Epoch uint64 `json:"epoch"`
	Pending string `json:"pending,omitempty"`
	Opening bool `json:"opening"`
	RemoteDemandActive bool `json:"remote_demand_active"`
	DemandSent uint64 `json:"demand_sent"`
	DemandReceived uint64 `json:"demand_received"`
	Decisions uint64 `json:"decisions"`
	LastDecision CompactGrantDecision `json:"last_decision"`
	OpenAttempts uint64 `json:"open_attempts"`
	OpenFailures uint64 `json:"open_failures"`
	Opened uint64 `json:"opened"`
	OffersSent uint64 `json:"offers_sent"`
	OffersReceived uint64 `json:"offers_received"`
	AcksSent uint64 `json:"acks_sent"`
	AcksReceived uint64 `json:"acks_received"`
}
