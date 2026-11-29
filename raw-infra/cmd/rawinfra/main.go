package main
import("context";"flag";"fmt";"os";"os/signal";"syscall";"itom.local/rawinfra/measure";"encoding/json";"strings")
func main(){
 config:=flag.String("config","","path to private JSON config (chmod 600)")
 example:=flag.Bool("example",false,"print example configuration")
 version:=flag.Bool("version",false,"print version")
 mode:=flag.String("mode","","override bench, peer or echo")
 token:=flag.String("token","","paired echo token")
 flag.Parse()
 if *version{fmt.Println(measure.Version);return}
 if *example{c:=measure.DefaultConfig();c.Address="imap.example.invalid:993";c.Accounts=[]measure.Account{{User:"test-account",Password:"replace-me"}};b,_:=json.MarshalIndent(c,"","  ");fmt.Println(string(b));return}
 if *config==""{fmt.Fprintln(os.Stderr,"use -example, then -config private.json");os.Exit(2)}
 b,e:=os.ReadFile(*config);if e!=nil{fmt.Fprintln(os.Stderr,"cannot read configuration");os.Exit(2)}
 c:=measure.DefaultConfig();if e=json.Unmarshal(b,&c);e!=nil{fmt.Fprintln(os.Stderr,"invalid configuration JSON");os.Exit(2)}
 if *mode!=""{c.Mode=*mode};if *token!=""{c.Token=*token}
 if c.Mode=="peer"&&c.Token==""{c.Token=measure.NewToken();fmt.Fprintln(os.Stderr,"Echo token:",c.Token)}
 if e=c.Validate();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(2)}
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 r:=measure.Run(ctx,c,func(s string){fmt.Fprintln(os.Stderr,s)})
 fmt.Println(measure.JSON(r));if !strings.HasPrefix(r.Result,"ok")&&r.Result!="completed-with-warnings"{os.Exit(1)}
}
