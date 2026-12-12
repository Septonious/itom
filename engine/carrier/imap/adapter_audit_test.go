package imap

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapserver"
)

func TestAdapterAuditQueuedBudget(t *testing.T) {
	a,b:=net.Pipe()
	defer b.Close()
	m:=&Mailbox{conn:a,token:make(chan struct{},1),done:make(chan struct{}),timeout:50*time.Millisecond}
	defer m.Close()
	// Hold ownership without active I/O to isolate the waiting contract.
	m.token<-struct{}{}
	done:=make(chan error,1)
	go func(){
		done<-m.operate(context.Background(),func()error{
			t.Error("expired waiter admitted")
			return nil
		})
	}()
	select {
	case err:=<-done:
		if !errors.Is(err,context.DeadlineExceeded){t.Fatal(err)}
	case <-time.After(time.Second):
		t.Fatal("configured timeout did not bound ownership wait")
	}
	select {
	case <-m.done:t.Fatal("queued expiration retired owner")
	default:
	}
	<-m.token
	if err:=m.operate(context.Background(),func()error{return nil});err!=nil{t.Fatal(err)}
}

func TestAdapterAuditQueuedClose(t *testing.T){
	a,b:=net.Pipe()
	defer b.Close()
	m:=&Mailbox{conn:a,token:make(chan struct{},1),done:make(chan struct{}),timeout:time.Second}
	m.token<-struct{}{}
	const waiters=64
	var wg sync.WaitGroup
	wg.Add(waiters)
	for i:=0;i<waiters;i++{
		go func(){
			defer wg.Done()
			err:=m.operate(context.Background(),func()error{
				t.Error("closed owner admitted waiter")
				return nil
			})
			if !errors.Is(err,ErrClosed){t.Error(err)}
		}()
	}
	if err:=m.Close();err!=nil{t.Fatal(err)}
	if err:=m.Close();err!=nil{t.Fatal(err)}
	joined:=make(chan struct{})
	go func(){wg.Wait();close(joined)}()
	select {
	case <-joined:
	case <-time.After(2*time.Second):t.Fatal("waiters not joined")
	}
	<-m.token
}

type auditLoginBlock struct{
	imapserver.Session
	entered chan struct{}
	release chan struct{}
}
func (s auditLoginBlock) Login(username,password string) error{
	close(s.entered)
	<-s.release
	return s.Session.Login(username,password)
}

func TestAdapterAuditLoginCancellation(t *testing.T){
	for _,deadline:=range []bool{false,true}{
		name:="cancel"
		if deadline{name="deadline"}
		t.Run(name,func(t *testing.T){
			entered,release:=make(chan struct{}),make(chan struct{})
			cfg,_:=tlsFixtureWith(t,func(s imapserver.Session)imapserver.Session{return auditLoginBlock{s,entered,release}})
			defer close(release)
			cfg.Timeout=2*time.Second
			ctx,cancel:=context.WithCancel(context.Background())
			want:=context.Canceled
			if deadline{
				cancel()
				ctx,cancel=context.WithTimeout(context.Background(),250*time.Millisecond)
				want=context.DeadlineExceeded
			}
			defer cancel()
			type result struct{m *Mailbox;err error}
			done:=make(chan result,1)
			go func(){m,err:=ConnectTLS(ctx,cfg,"test-user","test-password");done<-result{m,err}}()
			select {
			case <-entered:
			case <-time.After(time.Second):t.Fatal("login did not reach local fixture")
			}
			if !deadline{cancel()}
			select {
			case got:=<-done:
				if got.m!=nil{got.m.Close()}
				if got.m!=nil||!errors.Is(got.err,want){t.Fatalf("login cancellation: got %v want %v",got.err,want)}
			case <-time.After(2*time.Second):t.Fatal("login cancellation did not return")
			}
		})
	}
}

func TestAdapterAuditPreCanceledTLS(t *testing.T){
	cfg,sessions:=tlsFixture(t)
	ctx,cancel:=context.WithCancel(context.Background())
	cancel()
	m,err:=ConnectTLS(ctx,cfg,"test-user","test-password")
	if m!=nil{m.Close()}
	if m!=nil||!errors.Is(err,context.Canceled)||sessions.Load()!=0{
		t.Fatal("pre-canceled connect initiated local session",err,sessions.Load())
	}
}

func TestAdapterAuditContextErrorIdentity(t *testing.T){
	fallback:=errors.New("fixture error")
	if got:=connectionContextError(context.Background(),fallback);got!=fallback{t.Fatal(got)}
	ctx,cancel:=context.WithCancel(context.Background())
	cancel()
	if got:=connectionContextError(ctx,fallback);got!=context.Canceled{t.Fatal(got)}
}
