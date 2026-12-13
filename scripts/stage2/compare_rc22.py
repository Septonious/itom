"""Diagnostic comparison only. One Go provider. Optional TCP-only workload overlay for concurrent opens."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'src/qualification'))
from stage2_screen import distribution


def build(root, name, dst, workload=None):
    extra = ['-overlay', workload] if workload else []
    subprocess.run(['go', 'build', '-mod=readonly', '-trimpath', *extra, '-o', dst, './' + name],
                   cwd=root / 'src/qualification', check=True)
    return hashlib.sha256(dst.read_bytes()).hexdigest()


def revision(root):
    return subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=root, text=True).strip()


def measure(base, provider, worker, mode):
    path = base / 'provider.json'
    args = [provider, '-dir', base, '-accounts', '15', '-variable=true',
            '-client-upload-mbps', '500', '-client-download-mbps', '500']
    encrypted = mode in ('pressure', 'overlap-exit', 'tail-exit')
    if mode == 'home':
        args.extend(['-client-latency-profile', 'home', '-literal-minus'])
    else:
        # RC4 command RTT and ~105 ms control service. Visibility is an
        # explicit assumption. LITERAL+ is advertised in the Rambler trace.
        args.extend(['-client-latency-profile', 'rc3-home', '-append-service', '96ms',
                     '-append-tag-delay', '6ms', '-bulk-publish-delay', '6ms'])
    if mode.startswith('tail-'):
        args.extend(['-field-tail', mode.split('-')[1]])
    proc = subprocess.Popen(args, stdout=subprocess.DEVNULL)
    try:
        until = time.monotonic() + 15
        while not path.is_file():
            if proc.poll() is not None or time.monotonic() > until:
                raise RuntimeError('fixture did not start')
            time.sleep(.03)
        env = dict(os.environ, SSL_CERT_FILE=json.loads(path.read_text())['root'])
        cmd = [worker, '-provider', path, '-out', base/'result.json',
               '-state', base/'state', '-label', 'candidate', '-frontend', 'native-tun',
               '-active-grant', '8', '-account-probes', '-light-cycles', '0',
               '-duration', '15s', '-streams', '8', '-download-first',
               '-idle-probes', '24', '-post-probes', '24']
        if encrypted:
            cmd.append('-encrypted-exit')
        result = subprocess.run(cmd, env=env, timeout=165, stdout=subprocess.DEVNULL)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
    raw = json.loads((base/'result.json').read_text())
    complete = (result.returncode == 0 and raw.get('success') and raw.get('stage') == 'complete'
                and len(raw.get('granted_accounts') or []) == 8
                and bool(raw.get('encrypted_exit')) == encrypted)
    samples = {'idle': raw.get('IdleMS') or [], 'post_load': raw.get('AfterMS') or []}
    if mode.startswith(('overlap', 'tail-')):
        samples['opening_echo'] = raw.get('opening_ms') or []
        complete = complete and len(samples['opening_echo']) == 32 and all(samples['opening_echo'])
    tail = {}
    if mode.startswith('tail-'):
        commands = (raw.get('Provider') or {}).get('commands', {})
        tail = {k: commands.get(k, 0) for k in ('TAIL_PHONE', 'TAIL_SERVER')}
        complete = complete and all(tail.values())
    rates = {}
    for phase in raw.get('Phases') or []:
        label = phase['name']
        samples[label] = phase['loaded_ms']
        t = phase[label]
        rates[label] = dict(verified=t['verified_bytes'], elapsed=phase['elapsed_seconds'],
                            mbps=8*t['verified_bytes']/phase['elapsed_seconds']/1e6,
                            buckets=t['half_second_mbps'])
    return dict(diagnostic_only=True, mode=mode, tail_samples=tail, complete=bool(complete and len(rates)==2),
                stage=raw.get('stage'), version=raw.get('version'), startup=raw.get('startup_ms'),
                configured=raw.get('configured_accounts'), granted=raw.get('granted_accounts'),
                application={k:distribution(v) for k,v in samples.items()}, samples=samples,
                provider=(raw.get('Provider') or {}).get('append_by_class'), rates=rates)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path)
    parser.add_argument('mode', choices=['home', 'pressure', 'overlap-direct', 'overlap-exit', 'tail-direct', 'tail-exit'])
    parser.add_argument('out', type=Path)
    args = parser.parse_args()
    source = args.source.resolve()
    with tempfile.TemporaryDirectory() as work:
        base = Path(work)
        provider, worker = base/'provider', base/'worker'
        workload = None
        if args.mode.startswith(('overlap', 'tail-')):
            from overlap import overlay
            workload = overlay(source, ROOT, base)
        meta = dict(source=revision(source), fixture=revision(ROOT),
                    provider=build(ROOT,'provider',provider), worker=build(source,'worker',worker,workload))
        data = measure(base, provider, worker, args.mode)
        data['identity'] = meta
        args.out.write_text(json.dumps(data, indent=2, allow_nan=False)+'\n')
        print(meta, data['stage'], data['application'], {k:r['mbps'] for k,r in data['rates'].items()})
        return int(not data['complete'])


if __name__ == '__main__':
    raise SystemExit(main())
