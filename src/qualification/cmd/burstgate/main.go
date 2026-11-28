package main

import (
	"encoding/json"
	"fmt"
	"itom.local/qualification/fieldgate"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: burstgate result.json")
		os.Exit(2)
	}
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	var r fieldgate.BurstResult
	if e = json.Unmarshal(b, &r); e != nil {
		panic(e)
	}
	report := fieldgate.AssessBursts(r, 3)
	out, e := json.MarshalIndent(report, "", "  ")
	if e != nil {
		panic(e)
	}
	fmt.Println(string(out))
	if len(report.Problems) > 0 {
		os.Exit(1)
	}
}
