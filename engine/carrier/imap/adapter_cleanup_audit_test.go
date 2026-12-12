package imap

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type auditDeadlineConn struct {
	net.Conn
	failClear bool
	err error
	closes atomic.Int32
}
func (c *auditDeadlineConn) SetDeadline(t time.Time) error {
	if t.IsZero()==c.failClear {return c.err}
	return c.Conn.SetDeadline(t)
}
func (c *auditDeadlineConn) Close() error {
	c.closes.Add(1)
	return c.Conn.Close()
}

func TestAdapterAuditDeadlineSetupAndCleanupFailure(t *testing.T){
	for _,clear:=range []bool{false,true}{
		name:="setup"
		if clear{name="cleanup"}
		t.Run(name,func(t *testing.T){
			a,b:=net.Pipe()
			defer b.Close()
			c:=&auditDeadlineConn{Conn:a,failClear:clear,err:errors.New("fixture deadline failure")}
			m:=&Mailbox{conn:c,token:make(chan struct{},1),done:make(chan struct{}),timeout:time.Second}
			defer m.Close()
			called:=false
			err:=m.operate(context.Background(),func()error{called=true;return nil})
			if err!=c.err||called!=clear{t.Fatal("unexpected admission or result",called,err)}
			if err:=m.operate(context.Background(),func()error{t.Error("failed owner reused");return nil});err!=ErrClosed{t.Fatal(err)}
			if err:=m.Close();err!=nil{t.Fatal(err)}
			if c.closes.Load()!=1{t.Fatal("socket not retired exactly once",c.closes.Load())}
		})
	}
}

func TestAdapterAuditActiveTimeoutRetiresOwner(t *testing.T){
	a,b:=net.Pipe()
	defer b.Close()
	m:=&Mailbox{conn:a,token:make(chan struct{},1),done:make(chan struct{}),timeout:50*time.Millisecond}
	defer m.Close()
	result:=make(chan error,1)
	go func(){result<-m.operate(context.Background(),func()error{<-m.done;return errors.New("fixture interrupted")})}()
	select{
	case err:=<-result:
		if !errors.Is(err,context.DeadlineExceeded){t.Fatal(err)}
	case <-time.After(time.Second):t.Fatal("active timeout did not retire owner")
	}
	if err:=m.operate(context.Background(),func()error{t.Error("expired owner reused");return nil});err!=ErrClosed{t.Fatal(err)}
}

func TestAdapterAuditConcurrentActiveClose(t *testing.T){
	iterations:=32
	if testing.Short(){iterations=4}
	for i:=0;i<iterations;i++{
		a,b:=net.Pipe()
		m:=&Mailbox{conn:a,token:make(chan struct{},1),done:make(chan struct{}),timeout:time.Second}
		entered:=make(chan struct{})
		result:=make(chan error,1)
		go func(){
			result<-m.operate(context.Background(),func()error{
				close(entered)
				var buf [1]byte
				_,err:=a.Read(buf[:])
				return err
			})
		}()
		select{
		case <-entered:
		case <-time.After(time.Second):b.Close();m.Close();t.Fatal("operation not admitted")
		}
		var wg sync.WaitGroup
		for j:=0;j<16;j++{
			wg.Add(2)
			go func(){defer wg.Done();if err:=m.Close();err!=nil{t.Error(err)}}()
			go func(){defer wg.Done();if err:=m.operate(context.Background(),func()error{t.Error("closed owner reused");return nil});err!=ErrClosed{t.Error(err)}}()
		}
		joined:=make(chan struct{})
		go func(){wg.Wait();close(joined)}()
		select{
		case <-joined:
		case <-time.After(2*time.Second):b.Close();t.Fatal("close did not release waiters")
		}
		select{
		case err:=<-result:
			if err==nil{t.Fatal("interrupted operation reported success")}
		case <-time.After(time.Second):b.Close();t.Fatal("active operation did not return")
		}
		b.Close()
	}
	t.Logf("LOCAL close iterations=%d close_calls=%d queued_calls=%d",iterations,iterations*16,iterations*16)
}
