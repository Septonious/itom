package manager

import (
 "crypto/sha256"
 "errors"
 "fmt"
 "io"
 "os"
 "runtime"
 "time"
)

// Reuse the trusted upload validation; never reinstall the ingress or touch
// the exit's identity, configuration, service unit or enablement state.
func InstallLatestExitUpload(out io.Writer) error {
 if runtime.GOOS!="linux" || os.Geteuid()!=0 {return errors.New("exit update requires Linux and root")}
 path,data,err:=readLatestUpload("/tmp")
 if err!=nil {return err}
 fmt.Fprintf(out,"Newest exit upload: %s\nSHA256: %x\n",path,sha256.Sum256(data))
 return updateExitBinary("/usr/local/bin/itom-exit",data,func(args ...string)error{return boundedSystemctl(out,args...)},func(){time.Sleep(time.Second)},out)
}
func updateExitBinary(dst string,data []byte,run func(...string)error,pause func(),out io.Writer) error {
 if len(data)==0 || len(data)>100<<20 {return errors.New("invalid binary size")}
 old,err:=os.ReadFile(dst)
 if err!=nil {return fmt.Errorf("install exit before updating: %w",err)}
 active:=run("is-active","--quiet",exitUnit)==nil
 if err=atomicFile(dst,data,0755);err!=nil {return err}
 if active {
  err=run("restart",exitUnit)
  if err==nil {
   pause()
   err=run("is-active","--quiet",exitUnit)
  }
  if err!=nil {
   restore:=atomicFile(dst,old,0755)
   if restore!=nil {return errors.Join(err,fmt.Errorf("rollback failed: %w",restore))}
   restart:=run("restart",exitUnit)
   if restart==nil {pause();restart=run("is-active","--quiet",exitUnit)}
   if restart!=nil {return errors.Join(err,fmt.Errorf("previous binary restored, service recovery failed: %w",restart))}
   return fmt.Errorf("exit restart failed; previous binary and running service restored: %w",err)
  }
 }
 fmt.Fprintln(out,"Exit updated. Existing configuration and keys preserved.")
 if !active {fmt.Fprintln(out,"Exit remains stopped. Select Start exit to activate.")}
 return nil
}
