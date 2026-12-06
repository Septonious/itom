#!/usr/bin/env python3
"""Audit complete race-test coverage after a local resource kill.

This never labels an interrupted go test invocation a pass. It supplements a
monolithic attempt with fresh-process execution of every missing top-level
Test/Fuzz/Example, preserving the original failure and both recovery logs.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess

ROOT_PACKAGE = 'itom.local/mailstream'
SCHEMA = 'itom-local-qualification-resource-resume-v1'
SUITE = 'go test -mod=readonly -race -count=1 -timeout 35m ./...'


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def records(path):
    return [json.loads(line) for line in path.read_text().splitlines() if line.strip()]


def root_pass(rows):
    return sorted({r['Test'] for r in rows if r.get('Package') == ROOT_PACKAGE
                   and r.get('Action') == 'pass' and r.get('Test') and '/' not in r['Test']})


def no_test_failures(rows):
    require(not any(r.get('Action') == 'fail' and r.get('Test') for r in rows),
            'A test assertion failed; resource resume cannot qualify it')


def read_kv(path):
    return dict(line.split('=', 1) for line in path.read_text().splitlines() if '=' in line)


def validate(proof, tree):
    require(proof['schema'] == SCHEMA and proof['source_tree'] == tree, 'Wrong schema or tree')
    require(proof['go_version'] == 'go1.27.1' and proof['suite'] == SUITE, 'Wrong toolchain or suite')
    require(proof['original_mailstream_result'] == 'resource_kill', 'Not a resource interruption')
    require(proof['oom_kill_delta'] > 0, 'No recorded OOM kill')
    inventory = set(proof['inventory'])
    require(inventory and len(inventory) == len(proof['inventory']), 'Invalid test inventory')
    covered = set(proof['initial_pass'])
    require(covered and covered < inventory, 'Invalid original coverage')
    for shard in proof['shards']:
        requested, passed = set(shard['requested']), set(shard['passed'])
        require(requested and requested == passed and not covered.intersection(passed), 'Incomplete or overlapping recovery shard')
        require(shard['exit_code'] == 0, 'Recovery process failed')
        covered.update(passed)
    require(covered == inventory, 'Incomplete root package coverage')
    require(proof['other_mailstream_packages'] == {'itom.local/mailstream/cmd/itom-mailstream': 'skip', 'itom.local/mailstream/v160': 'pass'}, 'Non-root package failure')
    require(proof['other_modules'] == {'core':'pass', 'native':'pass', 'qualification':'pass', 'python':'pass'}, 'Other suite failure')
    required = {'identity.txt','results.txt','mailstream.jsonl','mailstream-inventory.txt','core.jsonl','native.jsonl','qualification.jsonl','python.log','oom-events.txt','recovery-results.txt'}
    for n, _ in enumerate(proof['shards'], 1):
        required.update({f'recovery-shard-{n}.txt', f'recovery-shard-{n}.command.txt', f'recovery-shard-{n}.jsonl'})
    require(required == set(proof['sha256']), 'Missing or unexpected log digest')
    require(all(re.fullmatch(r'[0-9a-f]{64}', h) for h in proof['sha256'].values()), 'Invalid log digest')


def generate(logdir, tree):
    identity = read_kv(logdir/'identity.txt')
    require(identity['source_tree'] == tree, 'Source tree differs from tested snapshot')
    result = read_kv(logdir/'results.txt')
    require(result == {'mailstream':'fail','core':'pass','native':'pass','qualification':'pass','python':'pass'}, 'Unexpected monolithic outcomes')
    rows = records(logdir/'mailstream.jsonl')
    no_test_failures(rows)
    require(any(r.get('Package') == ROOT_PACKAGE and 'signal: killed' in r.get('Output','') for r in rows), 'No process-kill evidence')
    require(any(r.get('Package') == ROOT_PACKAGE and r.get('Action') == 'fail' and not r.get('Test') for r in rows), 'Missing initial failure')
    others = {r['Package']:r['Action'] for r in rows if r.get('Package') != ROOT_PACKAGE and not r.get('Test') and r.get('Action') in ('pass','fail','skip')}
    inventory = [l.strip() for l in (logdir/'mailstream-inventory.txt').read_text().splitlines() if re.fullmatch(r'(?:Test|Fuzz|Example)\w+', l.strip())]
    require(len(inventory) == len(set(inventory)), 'Duplicate inventory entry')
    events = read_kv(logdir/'oom-events.txt')
    proof = dict(schema=SCHEMA, source_tree=tree, source_commit=identity['source_commit'], go_version=identity['go_version'], suite=SUITE,
                 original_mailstream_result='resource_kill', oom_kill_delta=int(events['after'])-int(events['before']),
                 inventory=inventory, initial_pass=root_pass(rows), shards=[], other_mailstream_packages=others,
                 other_modules={m:result[m] for m in ('core','native','qualification','python')})
    for m in ('core','native','qualification'):
        rs=records(logdir/f'{m}.jsonl'); no_test_failures(rs)
        require(any(r.get('Action')=='pass' and not r.get('Test') for r in rs) and not any(r.get('Action')=='fail' for r in rs), f'{m} did not pass')
    require((logdir/'python.log').read_text().rstrip().endswith('OK'), 'Python suite did not pass')
    files=['identity.txt','results.txt','mailstream.jsonl','mailstream-inventory.txt','core.jsonl','native.jsonl','qualification.jsonl','python.log','oom-events.txt','recovery-results.txt']
    resumed=read_kv(logdir/'recovery-results.txt')
    for n in range(1,len(resumed)+1):
        prefix=f'recovery-shard-{n}'
        requested=(logdir/f'{prefix}.txt').read_text().splitlines()
        rs=records(logdir/f'{prefix}.jsonl'); no_test_failures(rs)
        require(resumed[f'shard-{n}']=='pass' and not any(r.get('Action')=='fail' for r in rs), f'{prefix} did not pass')
        require(any(r.get('Action')=='pass' and r.get('Package')==ROOT_PACKAGE and not r.get('Test') for r in rs), f'{prefix} lacks package pass')
        proof['shards'].append(dict(requested=requested,passed=root_pass(rs),exit_code=0))
        files.extend([f'{prefix}.txt',f'{prefix}.command.txt',f'{prefix}.jsonl'])
    proof['sha256']={name:digest(logdir/name) for name in files}
    validate(proof,tree)
    return proof


def main():
    p=argparse.ArgumentParser(); p.add_argument('--tree',required=True); p.add_argument('--generate',type=Path); p.add_argument('--verify',type=Path); p.add_argument('--output',type=Path); args=p.parse_args()
    require(bool(args.generate) != bool(args.verify),'Choose generate or verify')
    if args.generate:
        proof=generate(args.generate,args.tree)
        require(args.output is not None,'Output required')
        args.output.write_text(json.dumps(proof,indent=2,sort_keys=True)+'\n')
    else:
        proof=json.loads(args.verify.read_text()); validate(proof,args.tree)
    print(f"Resource-resumed race coverage: {len(proof['inventory'])}/{len(proof['inventory'])} root targets, all other modules pass; interrupted original retained")


if __name__=='__main__':
    main()