// Package reportio writes complete JSON reports for offline tools.
package reportio

import (
	"encoding/json"
	"io"
)

// checkedWriter refuses a short write even if the underlying writer returns nil.
// json.Encoder alone does not enforce this contract.
type checkedWriter struct{ io.Writer }

func (w checkedWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

// Encode returns an error whenever the report cannot be completely written.
func Encode(out io.Writer, value any) error {
	return json.NewEncoder(checkedWriter{out}).Encode(value)
}
