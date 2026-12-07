package manager

import (
	"context"
	"fmt"
	"io"
	"itom.local/core/chat"
	"itom.local/core/servercfg"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

func terminalChat(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return '�'
		}
		return r
	}, s)
}
func (u *UI) conversations() error {
	cfg, e := servercfg.Load(u.db())
	if e != nil {
		return e
	}
	if len(cfg.Accounts) == 0 {
		return chat.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	e = chat.PublishServerRoster(ctx, cfg)
	cancel()
	if e != nil {
		fmt.Fprintln(u.Out, "Android administrator roster not updated. Retry later.")
	}
	for {
		user, e := u.selectUser(cfg, true)
		if e != nil || user.ID == "" {
			return e
		}
		key, e := chat.ConversationKey(cfg.Server, user.ID, user.Key)
		if e != nil {
			return e
		}
		s, e := chat.New(cfg.Accounts[0].Mail, cfg.Server, key, "admin", nil, nil)
		if e != nil {
			return e
		}
		e = u.chatSession(s, user.Name)
		s.Close()
		if e != nil {
			return e
		}
	}
}
func (u *UI) chatSession(s *chat.Session, name string) error {
	var before uint32
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		snap, e := s.Sync(ctx, before)
		cancel()
		if e != nil {
			return e
		}
		fmt.Fprintf(u.Out, "\nEncrypted conversation — %s\n", terminalChat(name))
		for i, m := range snap.Messages {
			fmt.Fprintf(u.Out, "%d. [%s] %s\n", i+1, m.Sender, terminalChat(m.Text))
			if m.Size > 0 {
				fmt.Fprintf(u.Out, "   Attachment: %s (%d bytes)\n", terminalChat(m.Name), m.Size)
			}
		}
		if len(snap.Messages) == 0 {
			fmt.Fprintln(u.Out, "No messages yet.")
		}
		action, e := u.ask("1 send, 2 refresh, 3 delete for both, 4 attach file, 5 save attachment, 6 older, 0 back")
		if e != nil || action == "0" {
			return e
		}
		switch action {
		case "1":
			text, e := u.ask("Message (Unicode, Markdown and & color formatting)")
			if e != nil {
				return e
			}
			ctx, cancel = context.WithTimeout(context.Background(), 60*time.Second)
			e = s.Send(ctx, text, "", "", nil)
			cancel()
			if e != nil {
				return e
			}
			before = 0
		case "2":
			before = 0
		case "3", "5":
			n, e := u.ask("Message number")
			if e != nil {
				return e
			}
			var i int
			if _, e = fmt.Sscan(n, &i); e != nil || i < 1 || i > len(snap.Messages) {
				fmt.Fprintln(u.Out, "Invalid selection")
				continue
			}
			m := snap.Messages[i-1]
			if action == "3" {
				answer, e := u.ask("Delete for both participants? type DELETE")
				if e != nil {
					return e
				}
				if answer != "DELETE" {
					continue
				}
				ctx, cancel = context.WithTimeout(context.Background(), 10*time.Minute)
				e = s.Delete(ctx, m.ID)
				cancel()
				if e != nil {
					return e
				}
			} else {
				if m.Size == 0 {
					continue
				}
				dest, e := u.ask("Save attachment to new local file")
				if e != nil {
					return e
				}
				ctx, cancel = context.WithTimeout(context.Background(), 10*time.Minute)
				data, e := s.Attachment(ctx, m.ID)
				cancel()
				if e != nil {
					return e
				}
				f, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if e != nil {
					clear(data)
					return e
				}
				_, e = f.Write(data)
				clear(data)
				ce := f.Close()
				if e != nil {
					return e
				}
				if ce != nil {
					return ce
				}
			}
		case "4":
			path, e := u.ask("Local attachment path (up to 32 MiB)")
			if e != nil {
				return e
			}
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			info, e := f.Stat()
			if e != nil || !info.Mode().IsRegular() || info.Size() > chat.MaxAttachment || info.Size() == 0 {
				f.Close()
				return chat.ErrChat
			}
			data, e := io.ReadAll(io.LimitReader(f, chat.MaxAttachment+1))
			f.Close()
			if e != nil || len(data) > chat.MaxAttachment {
				return chat.ErrChat
			}
			caption, e := u.ask("Caption (optional)")
			if e != nil {
				clear(data)
				return e
			}
			kind := mime.TypeByExtension(filepath.Ext(path))
			ctx, cancel = context.WithTimeout(context.Background(), 10*time.Minute)
			e = s.Send(ctx, caption, filepath.Base(path), kind, data)
			cancel()
			clear(data)
			if e != nil {
				return e
			}
			before = 0
		case "6":
			if snap.More {
				before = snap.Next
			}
		default:
			fmt.Fprintln(u.Out, "Unknown option")
		}
	}
}
