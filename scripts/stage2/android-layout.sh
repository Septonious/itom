#!/usr/bin/env bash
# Build the populated layout in a disposable copy. The synthetic variant has
# a distinct application ID, never goes into dist and never starts a VPN.
set -euo pipefail
layout=$(mktemp -d "$RUNNER_TEMP/layout.XXXXXXXX")
git archive HEAD src/android app/client/src/shared app/client/src/main/res | tar -xf - -C "$layout"
mkdir -p "$layout/src/android/app/libs"
cp src/android/app/libs/itom.aar "$layout/src/android/app/libs/"
(
  cd "$layout/src/android"
  python3 - <<'PY'
from pathlib import Path
import json
import re
p = Path('app/build.gradle.kts')
text, count = re.subn(r'applicationIdSuffix = "\.rc\d+"', 'applicationIdSuffix = ".layout"', p.read_text())
assert count == 1
p.write_text(text)
data = dict(
    TCP=3, TransportStreams=15, SampledAtMS=9000,
    ExitProbe=dict(Route='direct'), IngressProbe=dict(SampledAtMS=8850, RTTMillis=206),
    Echo30s=dict(Replies=119, Timeouts=0, Uncertain=0, MinMS=203.9, MedianMS=250.1, P95MS=399.9, MaxMS=630.6),
    Native=dict(DNSPrimaryWins=7, DNSBackupWins=18, DNSInvalidReplies=0, DNSLookupFailures=10),
    Lines=[dict(AccountID=f'a{i:02}', Ready=True, ActiveLines=4, TotalLines=4,
                RTTMillis=289, IMAPLatencyMillis=9, DownBps=8_000_000, UpBps=5000,
                PathRTT=dict(MinMS=216, MedianMS=258, P95MS=298, MaxMS=298, Samples=4))
           for i in range(1, 9)])
p = Path('app/src/main/java/org/itom/client/MainActivity.kt')
source = p.read_text()
for old, new in [
    ('val session by graph.backend.snapshot.collectAsStateWithLifecycle()',
     'val session = SessionSnapshot(phase = Phase.CONNECTED, metrics = Metrics(rttMs=257), transport = """' + json.dumps(data) + '""", sampledAt = 9000L)'),
    ('val diagnostics by graph.backend.diagnostics.collectAsStateWithLifecycle()', 'val diagnostics = session.transport'),
    ('var page by rememberSaveable { mutableStateOf(Page.HOME) }', 'var page by rememberSaveable { mutableStateOf(Page.DIAGNOSTICS) }')]:
    assert source.count(old) == 1, old
    source = source.replace(old, new)
p.write_text(source)
PY
  gradle --no-daemon :app:assembleDebug
)
export LAYOUT_APK="$layout/src/android/app/build/outputs/apk/debug/app-debug.apk"
"$ANDROID_HOME/build-tools/36.0.0/aapt" dump badging "$LAYOUT_APK" > "$layout/info"
grep -F "name='org.itom.client.layout'" "$layout/info"
export FIELD_INTEGRATED=1
ln -s "$PWD/dist" pair
bash scripts/stage2/arm-smoke.sh
