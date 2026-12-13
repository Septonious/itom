"""Check two copied Field 1 reports locally. No network or third-party modules."""
import argparse
from pathlib import Path
import re
import sys

SIZES = (64, 1400, 16384, 49152)
# The final phone message acknowledges the last Linux transmission.
CORPUS = list(SIZES) * 5 + [0]
ELAPSED = r"([0-9]{1,6}\.\d{3})"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def groups(pattern, text, label):
    match = re.fullmatch(pattern, text)
    require(match is not None, label)
    return match.groups()


def micros(text):
    return int(text.replace(".", ""))


def read(path):
    with path.open("rb") as stream:
        raw = stream.read(16385)
    require(len(raw) <= 16384, "report too long")
    return raw.decode("utf-8-sig").strip()


def check(text, direction, revision):
    lines = [line.strip() for line in text.splitlines()]
    require(len(lines) == 35, "incomplete or unexpected report length")
    require(lines[0] == f"ITOM Stage II • one account • {direction} first • complete",
            "expected complete " + direction + "-first trial")
    require(lines[1] == "Build " + revision, "build mismatch")
    trial, = groups("Trial ([0-9a-f]{12})", lines[2], "invalid trial ID")
    setup, armed, total = map(micros, groups(
        "Setup / armed / total ms  " + " / ".join([ELAPSED] * 3), lines[3], "bad startup times"))
    require(0 < setup <= armed <= total, "non-monotone setup")
    require(lines[4] == "Account A1 • serial paired • 10 s deadline • late >200 ms",
            "changed timing policy")
    require(lines[5].startswith("payload B") and lines[13].startswith("seq  sent/reply B")
            and lines[-1].startswith("Includes disk reservation,"), "missing headers")
    reads, = groups(r"Planned 20 • receiver verified 335000 B • reads (\d{1,6})",
                    lines[11], "incomplete receiver")
    require(int(reads) >= 22, "missing mailbox reads")
    retained, unreceived = map(int, groups(
        r"Exchange literals sent/fetched 347125/347125 B • ledger retained (\d{1,8}) B"
        r" • no tag 0 • no receipt (\d{1,3})", lines[12], "incomplete exchange or unresolved tag"))
    require(347125 <= retained <= 4 << 20 and int(direction == "up") <= unreceived <= 128,
            "inconsistent ledger")
    values = {n: [] for n in SIZES}
    for i, line in enumerate(lines[14:-1]):
        sequence = 3 + 2 * i + (direction == "down")
        size = CORPUS[i]
        reply = CORPUS[i + (direction == "down")]
        literal = 148 + len(str(sequence)) + size + 2 * ((size + 75) // 76)
        expected = f"{sequence}  {size}/{reply}  {literal}  "
        append, rtt = map(micros, groups(expected + ELAPSED + "  " + ELAPSED, line,
                                        "wrong sequence, sizes or sample"))
        require(0 < append <= rtt, "invalid sample times")
        values[size].append(rtt)
    all_values = sorted(x for series in values.values() for x in series)
    require(sum(all_values) <= total - armed + 11, "rounds exceed elapsed time")
    late = []
    for i, (name, samples) in enumerate([("all", all_values), *values.items()]):
        n = len(samples)
        samples = sorted(samples)
        summary = lines[6 + i].split()
        require(len(summary) == 7 and summary[0] == str(name), "missing summary")
        count, = groups(f"{n}/{n}/0/([0-9]{{1,2}})", summary[1], "incomplete samples")
        count = int(count)
        # A true 200.0004 ms is late, even though it prints as 200.000.
        require(sum(x > 200000 for x in samples) <= count <= sum(x >= 200000 for x in samples),
                "impossible late count")
        late.append(count)
        expected = [samples[(n * p - 1) // 100] for p in (1, 50, 95, 99, 100)]
        require(summary[2:] == [f"{v // 1000}.{v % 1000:03d}" for v in expected],
                "percentiles differ from raw samples")
    require(sum(late[1:]) == late[0], "late counts disagree")
    return trial, lines[6]


def verify(phone, peer, revision):
    require(re.fullmatch("[0-9a-f]{40}", revision), "expected full Git revision")
    trial, up = check(phone, "up", revision)
    other, down = check(peer, "down", revision)
    require(trial == other, "different trial IDs")
    return (f"Field 1 • {trial} • matching complete reports\n"
            "attempts/replies/lost/late  min/median/p95/p99/max ms\n"
            f"Phone  {up}\nLinux  {down}\n"
            "Consistency only. This does not authenticate the text or qualify VPN performance.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("phone", type=Path)
    parser.add_argument("peer", type=Path)
    parser.add_argument("--source", type=Path, default=Path(__file__).with_name("SOURCE.txt"))
    args = parser.parse_args()
    try:
        result = verify(read(args.phone), read(args.peer), read(args.source))
    except (OSError, UnicodeError):
        sys.exit("Cannot read reports or source. Check paths and UTF-8 encoding.")
    except ValueError as exc:
        sys.exit("Reports did not match. " + str(exc))
    print(result)


if __name__ == "__main__":
    main()
