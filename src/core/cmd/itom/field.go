package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
	"itom.local/core/mailbox"
	"itom.local/core/relay"
	"itom.local/core/servercfg"
)

const fieldState = "/var/lib/itom-rc5-field1"
const fieldMarker = "RC5-FIELD1-ISOLATED"

// A fresh field namespace must not silently open or mutate an installed
// production configuration or its retention databases. The only supported
// field pool has 15 configured accounts and one user (baseline grant: 8).
func fieldConfig(provider string, accounts []servercfg.Account) (servercfg.Config, error) {
	if len(accounts) != 15 {
		return servercfg.Config{}, errors.New("FIELD_REQUIRES_15_CONFIGURED_ACCOUNTS")
	}
	c, err := servercfg.New(provider)
	if err != nil {
		return c, err
	}
	c.Accounts = accounts
	c.DiagnosticsMode = "on"
	for _, a := range accounts {
		if a.Mail.TLS != "tls" {
			return c, errors.New("FIELD_REQUIRES_TLS")
		}
	}
	_, err = c.AddUser("RC5 field test")
	return c, err
}

// Import only the pool from a private export, not its server/user identity,
// negotiated cap, previous storage, or other release's configuration.
func fieldReadPool(path string) (string, []servercfg.Account, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return "", nil, errors.New("FIELD_POOL_FILE_MUST_BE_PRIVATE_REGULAR_FILE")
	}
	var raw []byte
	if filepath.Ext(path) == ".db" {
		// Read only the account config bucket. Never copy or open a retention
		// ledger for migration; never write the source DB.
		db, e := bolt.Open(path, 0600, &bolt.Options{ReadOnly: true, Timeout: time.Second})
		if e != nil {
			return "", nil, errors.New("FIELD_POOL_DB_NOT_READABLE_STOP_SOURCE_FIRST")
		}
		err = db.View(func(tx *bolt.Tx) error {
			b := tx.Bucket([]byte("config"))
			if b == nil {
				return servercfg.ErrConfig
			}
			value := b.Get([]byte("json"))
			if len(value) == 0 || len(value) > servercfg.MaxConfigBytes {
				return servercfg.ErrConfig
			}
			raw = append([]byte(nil), value...)
			return nil
		})
		err = errors.Join(err, db.Close())
	} else {
		f, e := os.Open(path)
		if e != nil {
			return "", nil, e
		}
		raw, err = io.ReadAll(io.LimitReader(f, servercfg.MaxConfigBytes+1))
		err = errors.Join(err, f.Close())
	}
	if err != nil || len(raw) > servercfg.MaxConfigBytes {
		return "", nil, servercfg.ErrConfig
	}
	defer clear(raw)
	var p struct {
		Provider string              `json:"provider"`
		Accounts []servercfg.Account `json:"accounts"`
	}
	if err = json.Unmarshal(raw, &p); err != nil {
		return "", nil, servercfg.ErrConfig
	}
	return p.Provider, p.Accounts, nil
}

func fieldCheckFolders(folders []mailbox.Folder) error {
	inbox := false
	for _, f := range folders {
		if strings.EqualFold(f.Name, "INBOX") {
			inbox = true
		}
		// Do not touch pre-existing transport namespaces, even if they look
		// empty. This audit is read-only and never grants deletion authority.
		if strings.Contains(strings.ToLower(f.Name), "itom-") {
			return errors.New("FIELD_POOL_HAS_PREEXISTING_ITOM_FOLDERS")
		}
	}
	if !inbox {
		return errors.New("FIELD_INVENTORY_MISSING_INBOX")
	}
	return nil
}

func fieldAuditPool(ctx context.Context, c servercfg.Config) error {
	for _, a := range c.Accounts {
		call, cancel := context.WithTimeout(ctx, 25*time.Second)
		admin, err := mailbox.DialAdmin(call, a.Mail)
		if err == nil {
			var folders []mailbox.Folder
			folders, err = admin.Folders(call)
			if err == nil {
				err = fieldCheckFolders(folders)
			}
			err = errors.Join(err, admin.Close())
		}
		cancel()
		if err != nil {
			return fmt.Errorf("FIELD_POOL_AUDIT_FAILED account=%s: %s", a.ID, fieldAuditCode(err))
		}
	}
	return nil
}

func fieldAuditCode(err error) string {
	if err.Error() == "FIELD_POOL_HAS_PREEXISTING_ITOM_FOLDERS" {
		return err.Error()
	}
	return "IMAP_INVENTORY_NOT_VERIFIED"
}

func fieldBinding(c servercfg.Config, direct bool) string {
	// Diagnostic verbosity may change; all pool/identity/resource settings are immutable.
	c.DiagnosticsMode = ""
	raw, _ := json.Marshal(c)
	sum := sha256.Sum256(raw)
	mode := "encrypted"
	if direct {
		mode = "direct"
	}
	return fmt.Sprintf("%s\n%x\n", mode, sum)
}

func fieldValidateState(dir string) (servercfg.Config, error) {
	var c servercfg.Config
	if filepath.Clean(dir) != fieldState {
		return c, errors.New("FIELD_STATE_REQUIRED: " + fieldState)
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return c, errors.New("FIELD_PRIVATE_STATE_REQUIRED")
	}
	marker, err := os.ReadFile(filepath.Join(dir, fieldMarker))
	if err != nil {
		return c, errors.New("FIELD_INIT_REQUIRED")
	}
	c, err = servercfg.Load(filepath.Join(dir, "server.db"))
	if err != nil {
		return c, err
	}
	direct := string(marker) == fieldBinding(c, true)
	if len(c.Accounts) != 15 || len(c.Users) != 1 || !c.Users[0].Enabled || (!direct && string(marker) != fieldBinding(c, false)) {
		return c, errors.New("FIELD_STATE_BINDING_MISMATCH")
	}
	path := filepath.Join(dir, "egress.json")
	if direct {
		if _, e := os.Lstat(path); !os.IsNotExist(e) {
			return c, errors.New("FIELD_ROUTE_MODE_MISMATCH")
		}
	} else {
		route, e := relay.Load(path)
		if e != nil || route.ExitSeed != "" || route.Address == "" || (route.DirectFallback != nil && *route.DirectFallback) {
			return c, errors.New("FIELD_REQUIRED_EGRESS_UNAVAILABLE")
		}
		if _, e = relay.New(route); e != nil {
			return c, errors.New("FIELD_REQUIRED_EGRESS_INVALID")
		}
		if e = relay.RequireConfiguredRoute(path); e != nil {
			return c, e
		}
	}
	return c, nil
}

func fieldInit(ctx context.Context, dir, pool, egress string, direct bool, isolated bool) error {
	if filepath.Clean(dir) != fieldState || !isolated || pool == "" || (direct == (egress != "")) {
		return errors.New("FIELD_INIT_REQUIRES_ISOLATED_POOL_AND_EXPLICIT_EGRESS_OR_DIRECT")
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		return errors.New("FIELD_STATE_ALREADY_EXISTS: never reset retention state")
	}
	provider, accounts, err := fieldReadPool(pool)
	if err != nil {
		return err
	}
	c, err := fieldConfig(provider, accounts)
	if err != nil {
		return err
	}
	var route relay.Config
	if !direct {
		route, err = relay.Load(egress)
		if err != nil {
			return err
		}
		if route.ExitSeed != "" || route.Address == "" || (route.DirectFallback != nil && *route.DirectFallback) {
			return errors.New("FIELD_REQUIRES_FAIL_CLOSED_INGRESS_EGRESS_CONFIG")
		}
		if _, err = relay.New(route); err != nil {
			return err
		}
	}
	if err = fieldAuditPool(ctx, c); err != nil {
		return err
	}
	// Never remove a partially initialized directory automatically; doing so
	// could destroy a live ledger if the caller retries after interruption.
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err = servercfg.Update(filepath.Join(dir, "server.db"), func(v *servercfg.Config) error { *v = c; return nil }); err != nil {
		return err
	}
	if !direct {
		b, e := json.Marshal(route)
		if e != nil {
			return e
		}
		p := filepath.Join(dir, "egress.json")
		if err = relay.RequireConfiguredRoute(p); err != nil {
			return err
		}
		if err = os.WriteFile(p, b, 0600); err != nil {
			return err
		}
	}
	if err = c.ExportAndroid(c.Users[0].ID, filepath.Join(dir, "field-invitation.json")); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, fieldMarker), []byte(fieldBinding(c, direct)), 0600); err != nil {
		return err
	}
	fmt.Println("Isolated RC5 state created. Private Android invitation:", filepath.Join(dir, "field-invitation.json"))
	return nil
}
