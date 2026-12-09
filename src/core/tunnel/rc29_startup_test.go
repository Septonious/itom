package tunnel

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"itom.local/mailstream"
)

func TestPeerVerificationRetryIsBoundedToTransientClosure(t *testing.T) {
	for _,tc:=range []struct{stage string;cause error;want bool}{
		{"PEER_VERIFY",mailstream.ErrClosed,true},
		{"PEER_VERIFY",fmt.Errorf("closed: %w",mailstream.ErrClosed),true},
		{"PEER_VERIFY",mailstream.ErrAuth,false},
		{"PEER_VERIFY",mailstream.ErrProtocol,false},
		{"PEER_VERIFY",errors.Join(mailstream.ErrClosed,mailstream.ErrStorage),false},
		{"PATH",mailstream.ErrClosed,false},
		{"PEER_VERIFY",context.DeadlineExceeded,false},
	} {
		if got:=retryPeerVerification(context.Background(),&startupError{tc.stage,tc.cause});got!=tc.want {
			t.Fatalf("%s %v: got %v want %v",tc.stage,tc.cause,got,tc.want)
		}
	}
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	if retryPeerVerification(ctx,&startupError{"PEER_VERIFY",mailstream.ErrClosed}) {t.Fatal("retry after canceled startup")}
}
