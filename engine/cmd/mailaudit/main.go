// mailaudit validates ordinary local mailbox evidence; it never opens a network connection.
package main

import (
	"fmt"
	"io"
	"itom.local/engine/internal/reportio"
	"itom.local/engine/internal/strictjson"
	"itom.local/engine/qualification"
	"os"
)

const maxInput = 16 << 20

type response struct {
	Valid    bool                           `json:"valid"`
	Complete bool                           `json:"complete"`
	Error    string                         `json:"error,omitempty"`
	Report   *qualification.MailAuditReport `json:"report,omitempty"`
}

func check(in io.Reader, out io.Writer) int {
	r := response{}
	emit := func(code int) int {
		if reportio.Encode(out, r) != nil {
			return 2
		}
		return code
	}
	fail := func(err error) int { r.Error = err.Error(); return emit(2) }
	var a qualification.MailAudit
	if err := strictjson.Decode(in, maxInput, &a); err != nil {
		return fail(err)
	}
	report, err := qualification.InspectMailAudit(a)
	if err != nil {
		return fail(err)
	}
	r.Valid = true
	r.Complete = report.Complete
	r.Report = &report
	if !r.Complete {
		return emit(1)
	}
	return emit(0)
}
func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: mailaudit < local-mail-audit.json")
		os.Exit(2)
	}
	os.Exit(check(os.Stdin, os.Stdout))
}
