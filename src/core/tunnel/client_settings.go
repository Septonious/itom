package tunnel

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"time"

	"itom.local/core/servercfg"
)

// Port 2 belongs to the existing session-local path service. It has no
// external dial, admin permission or caller-supplied identity. Run once per
// authenticated mail session, including new sessions after a handover.
const settingsTarget = pathHost + ":2"
const settingsLimit = 16 << 10

func settingsPipe(ctx context.Context, settings servercfg.ClientSettings) net.Conn {
	local, peer := net.Pipe()
	go func() {
		defer peer.Close()
		stop := context.AfterFunc(ctx, func() { peer.Close() })
		defer stop()
		_ = peer.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = json.NewEncoder(peer).Encode(settings)
	}()
	return local
}

func readSettings(r io.Reader) *servercfg.ClientSettings {
	raw, err := io.ReadAll(io.LimitReader(r, settingsLimit+1))
	var v servercfg.ClientSettings
	if err != nil || len(raw) > settingsLimit || json.Unmarshal(raw, &v) != nil || !v.Valid() {
		return nil
	}
	return &v
}

func (c *Client) refreshSettings(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	conn, err := c.session.OpenTCP(ctx, settingsTarget)
	if err != nil {
		return
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	v := readSettings(conn)
	if v != nil && ctx.Err() == nil {
		c.mu.Lock()
		c.settings = v
		c.mu.Unlock()
	}
}
