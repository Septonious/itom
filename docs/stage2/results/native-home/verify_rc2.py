"""Recompute RC2 screen evidence. A valid archive can contain failed trials."""
from collections import defaultdict
from hashlib import sha256
import json
from math import ceil, isclose, isfinite
from pathlib import Path
from statistics import median

RUNS = {
    'ecb31dce': 49137403239,
    '148d5fae': 49138055046,
    '72b97b85': 49138651227,
    '5f89062c': 49139240607,
    '445fe5cc': 49139984338,
}
HERE = Path(__file__).resolve().parent


def check(ok, label):
    if not ok:
        raise ValueError(label)


def distribution(series, values):
    replies = sorted(x for x in values if x is not None)
    count = len(replies)
    check(count and all(isfinite(x) and x > 0 for x in replies), 'invalid sample')
    expected = dict(attempts=len(values), replies=count, lost=len(values)-count,
                    late=sum(x > 200 for x in replies), min=replies[0], median=median(replies),
                    p95=replies[ceil(.95 * count)-1], p99=replies[ceil(.99 * count)-1],
                    max=replies[-1])
    for key, value in expected.items():
        check(series[key] == value, 'inconsistent ' + key)


def trial(source, number, run):
    filename = HERE / f'{source}-{number}.json'
    record = json.loads(filename.read_text(encoding='utf-8'))
    meta = record.pop('evidence')
    original = (json.dumps(record, indent=2) + '\n').encode()
    check(meta['screen_json_sha256'] == sha256(original).hexdigest(), filename)
    check(meta['workflow'] == run and meta['trial'] == number, 'wrong run')
    shared = json.loads(next(HERE.parent.glob(source + '????.json')).read_text(encoding='utf-8'))
    revision = record['identity']['source']
    check(revision.startswith(source) and revision == shared['source']['commit']
          and not record['identity']['dirty'], 'source mismatch')
    check(record['requested_exit'] == record['encrypted_exit'] == (number > 2), 'exit mismatch')

    grouped = defaultdict(list)
    for _, key, value in record['path_samples_ms']:
        grouped[key].append(value)
    check(len(grouped) == 108 and grouped.keys() == record['paths'].keys(), 'path coverage')
    for key, values in grouped.items():
        distribution(record['paths'][key], values)
    check(len(record['path_failures']) == sum(s['lost'] for s in record['paths'].values()),
          'missing failure record')
    app = record['application']
    check(len(app) == 20, 'phase count')
    if source != 'ecb31dce':  # First checkpoint retained only application summaries.
        samples = record['application_samples_ms']
        check(app.keys() == samples.keys(), 'application coverage')
        for key, values in samples.items():
            distribution(app[key], values)
    for name in ('download', 'upload'):
        info = app[name]
        buckets = info['receiver_mbps']
        size = info['verified_bytes']
        check(len(buckets) >= 30 and abs(sum(buckets)*62500 - size) <= .5, name + ' bytes')
        check(isclose(8*size/info['elapsed_s']/1e6, info['mbps']), name + ' goodput')
        check(isclose(sum(buckets[10:30])/20, info['minimum_10s_mbps']), name + ' window')
    return record


def main():
    for source, run in RUNS.items():
        results = [trial(source, i, run) for i in range(1, 5)]
        rtt = sorted(x for r in results for _, _, x in r['path_samples_ms'] if x is not None)
        passed = {p: sum(not r['failed_checks'][p] for r in results) for p in ('strict', 'latency')}
        rates = [median(r['application'][d]['mbps'] for r in results) for d in ('download', 'upload')]
        print(source, 'reported passes', passed, 'median down/up Mbps', *(round(v, 3) for v in rates),
              'path replies', len(rtt), 'min/median/p95/max ms', rtt[0], median(rtt),
              rtt[ceil(.95*len(rtt))-1], rtt[-1])


if __name__ == '__main__':
    main()
