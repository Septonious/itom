package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"itom.local/rawinfra/measure"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	config := flag.String("config", "", "path to private JSON config (chmod 600)")
	example := flag.Bool("example", false, "print example configuration")
	version := flag.Bool("version", false, "print version")
	mode := flag.String("mode", "", "override auto, bench, peer, echo, capacity or capacity-peer")
	token := flag.String("token", "", "paired echo token")
	format := flag.String("format", "json", "report format: json or text")
	flag.Parse()
	if *format != "json" && *format != "text" {
		fmt.Fprintln(os.Stderr, "use -format json or text")
		os.Exit(2)
	}
	if *version {
		fmt.Println(measure.Version)
		return
	}
	if *example {
		c := measure.DefaultConfig()

		c.Accounts = []measure.Account{{User: "test-account", Password: "replace-me"}}
		if *mode == "capacity-peer" {
			c.Mode = *mode
			c.Accounts = nil
			for i := 1; i <= 5; i++ {
				c.Accounts = append(c.Accounts, measure.Account{User: fmt.Sprintf("account-%d", i), Password: "replace-me"})
			}
		}
		b, _ := json.MarshalIndent(c, "", "  ")
		fmt.Println(string(b))
		return
	}
	c := measure.DefaultConfig()
	if *config != "" {
		b, e := os.ReadFile(*config)
		if e != nil {
			fmt.Fprintln(os.Stderr, "cannot read configuration")
			os.Exit(2)
		}
		if e = json.Unmarshal(b, &c); e != nil {
			fmt.Fprintln(os.Stderr, "invalid configuration JSON")
			os.Exit(2)
		}
	}
	if *mode != "" {
		c.Mode = *mode
	}
	if *token != "" {
		c.Token = *token
	}
	if (c.Mode == "peer" || c.Mode == "capacity-peer") && c.Token == "" {
		c.Token = measure.NewToken()
		fmt.Fprintln(os.Stderr, "Echo token:", c.Token)
	}
	if e := c.Validate(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r := measure.Run(ctx, c, func(s string) { fmt.Fprintln(os.Stderr, s) })
	if *format == "text" {
		fmt.Print(measure.Text(r))
	} else {
		fmt.Println(measure.JSON(r))
	}
	if !strings.HasPrefix(r.Result, "ok") && r.Result != "completed-with-warnings" {
		os.Exit(1)
	}
}
