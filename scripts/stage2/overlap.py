"""Go build overlay for an identical TCP-only workload on the pinned workers.

RC22 predates the native UDP echo fixture. Never patch the subject transport
or pretend that the TCP test measures application datagrams.
"""
import json
from pathlib import Path


def replace_once(text, before, after):
    if text.count(before) != 1:
        raise ValueError(f'unexpected worker shape at {before!r}')
    return text.replace(before, after)


def overlay(subject, fixture, tmp):
    work = subject / 'src/qualification/worker'
    shared = fixture / 'src/qualification/worker'
    text = (work / 'main.go').read_text()
    # Existing workers use different command-line labels, stream setup and
    # native bindings. Alter only workload timing and response fragmentation.
    # Label the start of each phase for the asymmetric service schedule.
    if '"/phase?name="' not in text:
        text = replace_once(text, '+ "/phase")', '+ "/phase?name=" + r.Stage)')
    condition = 'if *lightCycles > 0'
    if condition + ' || *churn {' in text:
        condition += ' || *churn'
    text = replace_once(text, condition + ' {', '''var waveDial func(context.Context)(net.Conn,error)
    {''')
    text = replace_once(text, 'if err = lightWorkload(', '''waveDial = dial
        if err = lightWorkload(''')
    text = replace_once(text, 'type result struct {', '''type result struct {
        Opening []float64 `json:"opening_ms"`''')
    text = replace_once(text, 'stop := down.stop(*duration)', '''stop := down.stop(*duration)
        for range 32 {
            fill(buffer[:1400], offset)
            n, err := w.Write(buffer[:1400])
            if err != nil {return}
            offset += uint64(n)
            w.(http.Flusher).Flush()
            time.Sleep(time.Millisecond)
        }''')
    # Measure progress even if one of the concurrent handshakes fails.
    # openWaves joins every goroutine and releases failed requests itself.
    text = replace_once(text, 'if err = phase(false, true); err == nil {', '''ready := make(chan error,1)
                var release func()
                go func(){
                    var waveErr error
                    release, r.Opening, waveErr = openWaves(ctx,waveDial)
                    ready <- waveErr
                }()
                err = phase(false,true)
                err = errors.Join(err, <-ready)
                if release!=nil { release() }
                if err == nil {''')
    text = text.replace('tick := time.NewTicker(500 * time.Millisecond)\n\t\tdefer tick.Stop()',
                        'tick := time.NewTicker(250 * time.Millisecond)\n\t\tdefer tick.Stop()')
    if 'tick := time.NewTicker(250 * time.Millisecond)' not in text:
        raise ValueError('missing shared loaded probe cadence')
    main = tmp / 'main.go'
    main.write_text(text)
    mapping = {str(work / 'main.go'): str(main), str(work / 'waves.go'): str(shared / 'waves.go')}
    plan = tmp / 'overlay.json'
    plan.write_text(json.dumps({'Replace': mapping}))
    return plan
