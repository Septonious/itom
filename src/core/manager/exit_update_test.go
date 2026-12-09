package manager

import (
 "bytes"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func TestRC34ExitUpdatePreservesStateAndRollsBack(t *testing.T) {
 dir:=t.TempDir()
 dst:=filepath.Join(dir,"itom-exit")
 cfg:=filepath.Join(dir,"exit.json")
 old,next:=[]byte("previous"),[]byte("new")
 if err:=os.WriteFile(dst,old,0755);err!=nil {t.Fatal(err)}
 if err:=os.WriteFile(cfg,[]byte("private-identity"),0600);err!=nil {t.Fatal(err)}
 for _,mode:=range []string{"stopped","active","failed"} {
  if err:=os.WriteFile(dst,old,0755);err!=nil {t.Fatal(err)}
  var restarts int
  run:=func(args ...string)error{
   if args[len(args)-1]!=exitUnit {t.Fatal("touched non-exit service",args)}
   switch args[0] {
   case "is-active":if mode=="stopped" {return errors.New("inactive")}
   case "restart":restarts++;if mode=="failed" && restarts==1 {return errors.New("failed startup")}
   default:t.Fatal("unexpected systemctl command",args)
   }
   return nil
  }
  err:=updateExitBinary(dst,next,run,func(){},io.Discard)
  b,_:=os.ReadFile(dst)
  if mode=="failed" {
   if err==nil || !bytes.Equal(b,old) || restarts!=2 || !strings.Contains(err.Error(),"restored") {t.Fatal(mode,err,string(b),restarts)}
  }else if err!=nil || !bytes.Equal(b,next) || mode=="stopped" && restarts!=0 || mode=="active" && restarts!=1 {t.Fatal(mode,err,string(b),restarts)}
  if b,_:=os.ReadFile(cfg);string(b)!="private-identity" {t.Fatal("exit configuration changed")}
 }
}
