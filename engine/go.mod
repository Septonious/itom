module itom.local/engine

go 1.27.1

require github.com/emersion/go-imap/v2 v2.0.0-beta.8

require (
	github.com/emersion/go-message v0.18.2 // indirect
	github.com/emersion/go-sasl v0.0.0-20241020182733-b788ff22d5a6 // indirect
	go.etcd.io/bbolt v1.4.3
	golang.org/x/sys v0.48.0
)

replace github.com/emersion/go-imap/v2 => ../src/core/third_party/go-imap
