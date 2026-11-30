package measure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/emersion/go-imap/v2"
)

// Only the peer owns this token-scoped folder. Its manifest describes synthetic
// payloads. Endpoints, identities, timeouts and budgets always come from the client.
type peerParameters struct {
	Version  string
	Sizes    []int
	Samples  int
	Encoding string
}

// The wire format introduced in 1.1 remains compatible with its Linux peer.
const manifestVersion = "raw-infra-1.1"

func manifest(c Config) []byte {
	body, _ := json.Marshal(peerParameters{manifestVersion, c.Sizes, c.Samples, c.Encoding})
	return append([]byte("From: probe@example.invalid\r\nContent-Type: application/json\r\n\r\n"), body...)
}
func peerPlan(ctx context.Context, c Config, l *collector) (Config, error) {
	c.Mode = "echo"
	c.Accounts = c.Accounts[:1]
	rd, e := open(ctx, c, 0, 0, 1, l)
	if e != nil {
		return c, e
	}
	defer rd.close()
	if e = selectBox(rd, "RAWINFRA-"+c.Token+"-PARAMS"); e != nil {
		return c, e
	}
	if e = rd.waitPoll(ctx, 1, c); e != nil {
		return c, e
	}
	section := &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: 4097}}
	res, e := rd.c.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if e != nil {
		return c, e
	}
	if len(res) != 1 || len(res[0].BodySection) != 1 {
		return c, errors.New("missing peer plan")
	}
	b := res[0].BodySection[0].Bytes
	_, data, found := bytes.Cut(b, []byte("\r\n\r\n"))
	var m peerParameters
	if !found || len(b) > 4096 || json.Unmarshal(data, &m) != nil || m.Version != manifestVersion {
		return c, errors.New("incompatible peer plan")
	}
	c.Sizes, c.Samples, c.Encoding = m.Sizes, m.Samples, m.Encoding
	return c, c.Validate()
}
