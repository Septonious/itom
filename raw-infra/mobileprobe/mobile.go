// Package mobileprobe exposes the same engine to Android.
package mobileprobe
import("context";"sync";"itom.local/rawinfra/measure")
var state struct{sync.Mutex;cancel context.CancelFunc;status string}
func Version()string{return measure.Version}
func Status()string{state.Lock();defer state.Unlock();return state.status}
func Cancel(){state.Lock();defer state.Unlock();if state.cancel!=nil{state.cancel()}}
func Run(config string)string{
 state.Lock();if state.cancel!=nil{state.Unlock();return "{\"Result\":\"already running\"}"}
 ctx,cancel:=context.WithCancel(context.Background());state.cancel=cancel;state.status="Starting";state.Unlock()
 defer func(){cancel();state.Lock();state.cancel=nil;state.status="Idle";state.Unlock()}()
 c,e:=measure.Parse(config);if e!=nil{return measure.JSON(measure.Report{Version:measure.Version,Result:"invalid configuration",Warnings:[]string{e.Error()}})}
 return measure.JSON(measure.Run(ctx,c,func(s string){state.Lock();state.status=s;state.Unlock()}))
}
