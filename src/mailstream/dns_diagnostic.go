package mailstream

import (
	"context"

	md "github.com/Septonious/multidns/core"
)

// DNSDiagnosticReport contains only measurement data. No mailbox accounts,
// destinations, credentials or application streams are used by this entrypoint.
type DNSDiagnosticReport = md.DNSDiagnosticReport

func RunDNSDiagnostic(ctx context.Context, config DNSConfig, uid string, key []byte, publish func(DNSDiagnosticReport)) error {
	p,err:=config.profile(uid,key)
	if err!=nil {return err}
	p.FeedbackOnly=true
	p.EmbeddedWireQPS=feedbackWireQPS
	engine,err:=md.NewClientContext(ctx,p,nil)
	if err!=nil {return err}
	defer engine.Close()
	return engine.RunDNSDiagnostic(ctx,publish)
}
