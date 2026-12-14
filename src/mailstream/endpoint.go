package mailstream

import (
	"bytes"
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"
)

// Connect completes a fresh two-flight Noise handshake, prepares the fresh
// DATA namespace, and requires an authenticated bidirectional readiness exchange.
// Selected IMAP sockets alone never become a connected VPN state.
func Connect(ctx context.Context, link Link, identity string, psk []byte) (*Session, error) {
	return ConnectWithAccountCeiling(ctx, link, identity, psk, 0)
}

// ConnectWithAccountCeiling negotiates a maximum committed account grant inside authenticated READY.
func ConnectWithAccountCeiling(ctx context.Context, link Link, identity string, psk []byte, ceiling int) (*Session, error) {
	return connectWithController(ctx, link, identity, psk, ceiling, false, nil)
}

// ConnectAdaptive requires the matched controller capability. The full
// profile ceiling is explicit, including when the UI uses its default.
func ConnectAdaptive(ctx context.Context, link Link, identity string, psk []byte, ceiling int) (*Session, error) {
	return ConnectAdaptiveWithProgress(ctx, link, identity, psk, ceiling, nil)
}

// Progress reports only local, allowlisted handshake phases. It is not a readiness signal.
func ConnectAdaptiveWithProgress(ctx context.Context, link Link, identity string, psk []byte, ceiling int, progress func(string)) (*Session, error) {
	return connectWithController(ctx, link, identity, psk, ceiling, true, progress)
}

func connectWithController(ctx context.Context, link Link, identity string, psk []byte, ceiling int, adaptive bool, progress func(string)) (*Session, error) {
	stage := func(name string) {
		if progress != nil {
			progress(name)
		}
	}
	stage("CONTROL_BOOTSTRAP")
	if ceiling < 0 || ceiling > 20 {
		return nil, ErrProtocol
	}
	var readyData []byte
	if adaptive {
		carrier, ok := link.(*IMAPLink)
		if !ok || len(carrier.accounts) < 2 {
			return nil, ErrCapacity
		}
		if ceiling == 0 {
			ceiling = len(carrier.accounts)
		}
		if ceiling < 2 || ceiling > len(carrier.accounts) {
			return nil, ErrProtocol
		}
		carrier.adaptiveAccounts.Store(true)
		carrier.accountCeiling.Store(int32(ceiling))
		ids := make([]string, 0, len(carrier.accounts))
		for _, a := range carrier.accounts {
			ids = append(ids, a.config.ID)
		}
		readyData = append([]byte{4, byte(ceiling)}, []byte(strings.Join(ids, ","))...)
	} else if ceiling != 0 {
		carrier, ok := link.(*IMAPLink)
		if !ok || ceiling > len(carrier.accounts) || ceiling < min(3, len(carrier.accounts)) {
			return nil, ErrProtocol
		}
		carrier.accountCeiling.Store(int32(ceiling))
		readyData = []byte{1, byte(ceiling)}
	}
	h, request, err := initiate(psk, identity)
	if err != nil {
		return nil, err
	}
	var cipher *cipherPair
	var ready []byte
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			packet := request
			if cipher != nil {
				packet = ready
			}
			if err = link.Send(ctx, packet, true); err != nil && !errors.Is(err, ErrCapacity) {
				return nil, err
			}
			timer.Reset(time.Second)
		case packet, ok := <-link.Receive():
			if !ok {
				return nil, ErrClosed
			}
			kind, id, _, parseErr := parseHeader(packet)
			if parseErr != nil || id != h.id {
				continue
			}
			if kind == accept && cipher == nil {
				stage("NOISE")
				cipher, err = h.finish(packet)
				if err != nil {
					return nil, err
				}
				stage("GRANT")
				body, _ := (frame{kind: frameReady, data: readyData}).encode()
				ready, _, err = cipher.seal(body)
				if err != nil {
					return nil, err
				}
				if err = link.Send(ctx, ready, true); err != nil && !errors.Is(err, ErrCapacity) {
					return nil, err
				}
			}
			if kind == sealed && cipher != nil {
				body, seq, err := cipher.open(packet)
				if err != nil {
					continue
				}
				f, err := decodeFrame(body)
				if err != nil || seq != 0 || f.stream != 0 || f.offset != 0 {
					continue
				}
				if f.kind == frameBusy && len(f.data) == 0 {
					return nil, ErrBusy
				}
				if f.kind != frameReadyAck {
					continue
				}
				if adaptive {
					// A legacy peer must not silently negotiate a different policy.
					if len(f.data) < 3 || f.data[0] != 4 || int(f.data[1]) < 2 || int(f.data[1]) > ceiling {
						return nil, ErrProtocol
					}
					ceiling = int(f.data[1])
					link.(*IMAPLink).accountCeiling.Store(int32(ceiling))
					f.data = f.data[2:]
					accounts, dnsConfig, decodeErr := decodeDNSGrant(f.data)
					if decodeErr != nil {
						return nil, decodeErr
					}
					f.data = accounts
					if hook := link.(*IMAPLink).dnsStartup; hook != nil {
						stage("DNS")
						hook(ctx, dnsConfig)
					}
				}
				if ceiling != 0 && len(f.data) == 0 {
					return nil, ErrProtocol
				}
				if len(f.data) != 0 {
					carrier, ok := link.(*IMAPLink)
					if !ok {
						return nil, ErrProtocol
					}
					if err = carrier.installInitialGrant(ctx, h.id, strings.Split(string(f.data), ",")); err != nil {
						return nil, err
					}
				}
				if !adaptive {
					if confirmed, ok := link.(interface{ ConfirmPeer([]byte) }); ok {
						confirmed.ConfirmPeer(packet)
					}
				}
				stage("ROLE_ATTACH")
				// Admission is authenticated before either endpoint's extra
				// DATA reader can consume the provider's connection allowance.
				if err = link.Attach(ctx, h.id); err != nil {
					return nil, err
				}
				// Startup's caller deadline is not the established connection's
				// lifetime. The owner closes Session/Link explicitly.
				s := newSession(context.WithoutCancel(ctx), link, cipher, false, nil)
				s.wg.Add(1)
				go func() { defer s.wg.Done(); routeSession(s, link.Receive()) }()
				// The first authenticated READY_ACK may arrive on only one account.
				// Start the receive loop before waiting for the second peer's
				// authenticated announcement, otherwise Attach deadlocks.
				if adaptive {
					carrier := link.(*IMAPLink)
					stage("PEER_VERIFY")
					for {
						if carrier.verifiedReadyCount(h.id) >= 2 {
							break
						}
						select {
						case <-ctx.Done():
							s.Close()
							return nil, ctx.Err()
						case <-s.Done():
							// Preserve the receive owner's actual terminal cause, not
							// a generic closure. Only genuine closure is retryable.
							s.Close()
							return nil, s.Err()
						case <-time.After(25 * time.Millisecond):
						}
					}
				}
				return s, nil
			}
		}
	}
}

func routeSession(s *Session, incoming <-chan []byte) {
	for {
		select {
		case <-s.ctx.Done():
			return
		case packet, ok := <-incoming:
			if !ok {
				s.fail(ErrClosed)
				return
			}
			_, id, _, err := parseHeader(packet)
			if err != nil || id != s.cipher.id {
				continue
			}
			select {
			case s.input <- packet:
			case <-s.ctx.Done():
				return
			}
		}
	}
}

type candidateSession struct {
	cipher       *cipherPair
	hello, reply []byte
	readyData    []byte
	denied       []byte
	created      time.Time
}

// Serve owns the standing control receiver across user VPN restarts. A replayed
// HELLO cannot replace an established session: the new ephemeral Noise split
// key must authenticate READY before Attach selects its DATA namespace.
// The prototype serves one configured client identity per Link.
func Serve(ctx context.Context, link Link, identity string, psk []byte, dial func(context.Context, string, string) (net.Conn, error), connected func(*Session)) error {
	return ServeWithOptions(ctx, link, identity, psk, dial, ServerOptions{Connected: connected})
}

type ServerOptions struct {
	DNS              *DNSConfig          // authenticated server-owned settings
	AdaptiveAccounts bool // require encrypted startup capability v4
	// AdaptiveAccountLimit bounds the authenticated grant and live replacement
	// union per user. Zero leaves policy to the profile and peer.
	AdaptiveAccountLimit int
	AccountScope     func(int, []string) // called after authenticated replacement
	Connected        func(*Session)
	// Disconnected runs after DATA owners join and live admission is released.
	Disconnected func(*Session)
	// HandshakeFailure observes bounded, authenticated startup failures.
	HandshakeFailure func(stage string, err error)
	// AttachTimeout bounds one candidate without killing standing discovery.
	// Zero uses the ordinary 15-second attempt budget.
	AttachTimeout time.Duration
	// Admit reserves a physical DATA socket pair only after peer authentication.
	// Its release must not run until the previous DATA readers have joined.
	Admit func() (release func(), err error)
	// AccountCeiling applies a new authenticated session limit after the old generation has joined.
	AccountCeiling func(int)
	IdleTimeout    time.Duration
	// InitialAccountGrant runs after authenticated admission. Nil preserves legacy behavior.
	InitialAccountGrant func() []string
	// LiveAccountGrant supplies a current balanced grant; nil disables live redistribution.
	LiveAccountGrant func() []string
}

func ServeWithOptions(ctx context.Context, link Link, identity string, psk []byte, dial func(context.Context, string, string) (net.Conn, error), options ServerOptions) error {
	if len(psk) != 32 || len(identity) == 0 || len(identity) > 64 {
		return ErrProtocol
	}
	// A fully disjoint rotation needs two live lanes and room to prepare
	// two replacements. A smaller profile still negotiates as few as two.
	if limit := options.AdaptiveAccountLimit; limit != 0 && (!options.AdaptiveAccounts || limit < 4 || limit > 20) {
		return ErrProtocol
	}
	attachTimeout := options.AttachTimeout
	if attachTimeout <= 0 {
		attachTimeout = 15 * time.Second
		if options.AdaptiveAccounts {
			attachTimeout = 30 * time.Second
		}
	}
	lastFailure := make(map[string]time.Time)
	reportFailure := func(stage string, err error) {
		if err != nil && options.HandshakeFailure != nil && time.Since(lastFailure[stage]) >= time.Second {
			lastFailure[stage] = time.Now()
			options.HandshakeFailure(stage, err)
		}
	}
	var active *Session
	var current *candidateSession
	var release func()
	var activeDone <-chan struct{}
	closeActive := func() {
		if active == nil {
			return
		}
		ended := active
		active.Close()
		if carrier, ok := link.(interface{ Detach(SessionID) }); ok {
			carrier.Detach(active.cipher.id)
		}
		active, activeDone, current = nil, nil, nil
		if release != nil {
			release()
			release = nil
		}
		if options.Disconnected != nil {
			options.Disconnected(ended)
		}
	}
	pending := map[SessionID]*candidateSession{}
	defer closeActive()
	defer func() {
		if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
			for id := range pending {
				tracker.trackHandshake(id, false)
			}
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-activeDone:
			closeActive()
		case <-ticker.C:
			for old, candidate := range pending {
				if time.Since(candidate.created) > 30*time.Second {
					delete(pending, old)
					if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
						tracker.trackHandshake(old, false)
					}
				}
			}
			if active != nil && options.IdleTimeout > 0 && time.Since(time.Unix(0, active.lastInbound.Load())) > options.IdleTimeout {
				closeActive()
			}
		case packet, ok := <-link.Receive():
			if !ok {
				return ErrClosed
			}
			kind, id, sequence, err := parseHeader(packet)
			if err != nil {
				continue
			}
			if kind == hello {
				c := pending[id]
				if active != nil && active.cipher.id == id {
					c = current
				}
				if c != nil {
					if bytes.Equal(c.hello, packet) {
						_ = link.Send(ctx, c.reply, true)
					}
					continue
				}
				for old, candidate := range pending {
					if time.Since(candidate.created) > 30*time.Second {
						delete(pending, old)
						if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
							tracker.trackHandshake(old, false)
						}
					}
				}
				if len(pending) >= 16 {
					continue
				}
				cipher, reply, err := respond(psk, identity, packet)
				if err != nil {
					continue
				}
				if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
					tracker.trackHandshake(id, true)
				}
				pending[id] = &candidateSession{cipher: cipher, hello: bytes.Clone(packet), reply: reply, created: time.Now()}
				if err = link.Send(ctx, reply, true); err != nil {
					reportFailure("HELLO_REPLY", err)
					if !errors.Is(err, ErrCapacity) {
						return err
					}
				}
				continue
			}
			if kind != sealed {
				continue
			}
			if active != nil && active.cipher.id == id {
				if sequence == 0 {
					body, _, err := active.cipher.open(packet)
					if err != nil {
						continue
					}
					f, err := decodeFrame(body)
					if err == nil && f.kind == frameReady && f.stream == 0 && f.offset == 0 && current != nil && bytes.Equal(f.data, current.readyData) {
						// READY_ACK must repeat the original ciphertext/nonce. A
						// retransmitted handshake does not create a new session.
						if current != nil {
							_ = link.Send(ctx, current.reply, true)
						}
						continue
					}
				}
				select {
				case active.input <- packet:
				case <-active.ctx.Done():
				case <-ctx.Done():
					return ctx.Err()
				}
				continue
			}
			candidate := pending[id]
			if candidate == nil {
				continue
			}
			body, seq, err := candidate.cipher.open(packet)
			if err != nil {
				continue
			}
			f, err := decodeFrame(body)
			if err != nil || seq != 0 || f.kind != frameReady || f.stream != 0 || f.offset != 0 {
				continue
			}
			ceiling := 0
			var scope []string
			if options.AdaptiveAccounts {
				carrier, ok := link.(*IMAPLink)
				if !ok || len(f.data) < 3 || f.data[0] != 4 || options.AccountCeiling == nil || options.InitialAccountGrant == nil || int(f.data[1]) < 2 || int(f.data[1]) > 20 {
					reportFailure("CONTROLLER_CAPABILITY", ErrProtocol)
					continue
				}
				ceiling = int(f.data[1])
				seen := map[string]bool{}
				for _, name := range strings.Split(string(f.data[2:]), ",") {
					if !validIdentity(name) || seen[name] {
						scope = nil
						break
					}
					seen[name] = true
					if carrier.account(name) != nil {
						scope = append(scope, name)
					}
				}
				if len(scope) < 2 {
					reportFailure("ACCOUNT_SCOPE", ErrProtocol)
					continue
				}
				ceiling = min(ceiling, len(scope))
				if options.AdaptiveAccountLimit > 0 {
					ceiling = min(ceiling, options.AdaptiveAccountLimit)
				}
			} else if len(f.data) != 0 {
				carrier, ok := link.(*IMAPLink)
				if len(f.data) != 2 || f.data[0] != 1 || !ok || options.AccountCeiling == nil || options.InitialAccountGrant == nil || int(f.data[1]) < min(3, len(carrier.accounts)) || int(f.data[1]) > len(carrier.accounts) {
					reportFailure("ACCOUNT_CEILING", ErrProtocol)
					continue
				}
				ceiling = int(f.data[1])
			}
			if candidate.denied != nil {
				_ = link.Send(ctx, candidate.denied, true)
				continue
			}
			var nextRelease func()
			if options.Admit != nil {
				nextRelease, err = options.Admit()
				if err != nil {
					reportFailure("ADMISSION", err)
					if !errors.Is(err, ErrBusy) {
						return err
					}
					plain, _ := (frame{kind: frameBusy}).encode()
					candidate.denied, _, err = candidate.cipher.seal(plain)
					if err != nil {
						return err
					}
					_ = link.Send(ctx, candidate.denied, true)
					continue
				}
			}
			closeActive()
			if carrier, ok := link.(*IMAPLink); ok {
				carrier.accountCeiling.Store(int32(ceiling))
				carrier.adaptiveAccounts.Store(options.AdaptiveAccounts)
			}
			if options.AdaptiveAccounts && options.AccountScope != nil {
				options.AccountScope(ceiling, scope)
			} else if options.AccountCeiling != nil {
				options.AccountCeiling(ceiling)
			}
			var grant []string
			if options.InitialAccountGrant != nil {
				grant = options.InitialAccountGrant()
			}
			invalidScope := false
			if options.AdaptiveAccounts {
				for _, name := range grant {
					if !slices.Contains(scope, name) {
						invalidScope = true
					}
				}
			}
			if invalidScope || (options.AdaptiveAccounts && len(grant) < 2) || ceiling != 0 && (len(grant) == 0 || len(grant) > ceiling) {
				reportFailure("ACCOUNT_CEILING", ErrProtocol)
				if nextRelease != nil {
					nextRelease()
				}
				delete(pending, id)
				if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
					tracker.trackHandshake(id, false)
				}
				continue
			}
			if len(grant) != 0 {
				carrier, ok := link.(*IMAPLink)
				if !ok {
					if nextRelease != nil {
						nextRelease()
					}
					return ErrProtocol
				}
				if err = carrier.installInitialGrant(ctx, id, grant); err != nil {
					reportFailure("INITIAL_GRANT", err)
					if nextRelease != nil {
						nextRelease()
					}
					return err
				}
			}
			grantData := []byte(strings.Join(grant, ","))
			if options.AdaptiveAccounts {
				grantData, err = encodeDNSGrant(grantData, options.DNS)
				if err != nil {
					if nextRelease != nil {
						nextRelease()
					}
					return err
				}
				grantData = append([]byte{4, byte(ceiling)}, grantData...)
			}
			plain, _ := (frame{kind: frameReadyAck, data: grantData}).encode()
			reply, _, err := candidate.cipher.seal(plain)
			if err != nil {
				if nextRelease != nil {
					nextRelease()
				}
				return err
			}
			attempt, stopAttempt := context.WithTimeout(ctx, attachTimeout)
			if options.AdaptiveAccounts {
				// Grant authorizes preparation; it is not a route proof.
				for {
					err = link.Send(attempt, reply, true)
					if !errors.Is(err, ErrCapacity) {
						break
					}
					select {
					case <-attempt.Done():
						err = attempt.Err()
					case <-time.After(25 * time.Millisecond):
					}
					if attempt.Err() != nil {
						break
					}
				}
			}
			if err == nil {
				err = link.Attach(attempt, id)
			}
			stopAttempt()
			if err != nil {
				stage := "ATTACH"
				if options.AdaptiveAccounts {
					stage = "ROLE_ATTACH"
				}
				reportFailure(stage, err)
				if carrier, ok := link.(interface{ Detach(SessionID) }); ok {
					carrier.Detach(id)
				}
				if nextRelease != nil {
					nextRelease()
				}
				delete(pending, id)
				if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
					tracker.trackHandshake(id, false)
				}
				continue
			}
			release = nextRelease
			// Reserve nonce zero for READY_ACK before any session worker can seal.
			active = newSession(ctx, link, candidate.cipher, true, dial)
			if options.LiveAccountGrant != nil && len(grant) > 0 {
				active.startGrantUpdates(options.AdaptiveAccountLimit, func() []string {
					ids := options.LiveAccountGrant()
					if options.AdaptiveAccounts {
						filtered := make([]string, 0, len(ids))
						for _, name := range ids {
							if slices.Contains(scope, name) {
								filtered = append(filtered, name)
							}
						}
						ids = filtered
					}
					if ceiling > 0 && len(ids) > ceiling {
						return ids[:ceiling]
					}
					return ids
				})
			}
			activeDone = active.Done()
			current = &candidateSession{cipher: candidate.cipher, hello: candidate.hello, reply: reply, readyData: bytes.Clone(f.data), created: candidate.created}
			delete(pending, id)
			if tracker, ok := link.(interface{ trackHandshake(SessionID, bool) }); ok {
				tracker.trackHandshake(id, false)
			}
			if err = link.Send(ctx, reply, true); err != nil {
				reportFailure("READY_ACK", err)
				if !errors.Is(err, ErrCapacity) {
					return err
				}
			}
			if options.Connected != nil {
				options.Connected(active)
			}
		}
	}
}
