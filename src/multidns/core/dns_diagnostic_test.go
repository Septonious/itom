package core

import (
	"encoding/binary"
	"testing"
)

func TestDNSDiagnosticFixedPayload(t *testing.T) {
	for _, direction := range []string{"idle", "upload", "download"} {
		shape, err := diagnosticShape(Profile{Domain: "t.atmosl.ink", ProtocolVersion: 4}, direction)
		if err != nil {
			t.Fatal(direction, err)
		}
		if shape.QueryCharge > EmbeddedMaxResponseCharge || shape.ReplyCharge > EmbeddedMaxResponseCharge || shape.MaxQPS <= 0 {
			t.Fatal(shape)
		}
		body := make([]byte, dnsDiagnosticHeader+shape.UploadPayload)
		binary.BigEndian.PutUint64(body, 42)
		binary.BigEndian.PutUint16(body[16:], uint16(shape.DownloadPayload))
		f, err := decodeRev4RPC(encodeRev4RPC(frame{Op: opDNSDiagnostic, Data: body}), 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		r := dnsDiagnosticReply(f.Data)
		if len(r) != 1+dnsDiagnosticReplyHeader+shape.DownloadPayload || r[0] != statusOK {
			t.Fatal("bad diagnostic reply")
		}
		body[8] = 1
		if r = dnsDiagnosticReply(body); len(r) != 1 || r[0] != statusError {
			t.Fatal("accepted arbitrary data")
		}
	}
}
