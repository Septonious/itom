"""Check a full verbose TestOppositeProgress transcript, including subtest order."""
import argparse
from hashlib import sha256
from pathlib import Path
import re

SUITE = "TestOppositeProgress"
ROLES = ("normal", "before", "after", "before-grant", "after-grant")
UNIT = 1024


def expected_round():
    yield f"=== RUN   {SUITE}"
    finished = [SUITE]
    for initial, saved in (("committed", 64), ("uncommitted", 63)):
        for role in ROLES:
            name = f"{SUITE}/{initial}/{role}"
            yield f"=== RUN   {name}"
            finished.append(name)
            # The initial 16 bodies remain visible. Publication 17 closes
            # the short stream. Only blocks with an unread suffix may repeat.
            held = 0 if role == "normal" else 4 - int(role.endswith("-grant"))
            repeated = int(role.startswith("after"))
            yield f"CONSUMER verified=17 useful={17*UNIT} literal={17*1186} denials=5"
            yield (f"PRESSURE role={role} fetches={17+held} repeated={repeated} "
                   f"held={5*UNIT} flowing={12*UNIT}")
            yield ("RECOVERY visible=128 both=127 received_only=1 unresolved=0 "
                   f"unmatched=0 charged={128*1186}")
            yield (f"OPPOSITE forward={initial} reverse={role} observed=128 "
                   f"prior={saved} fetches={128+64-saved} during_pause=17")
    for name in finished:
        yield f"--- PASS: {name}"


def verify(raw, rounds):
    if rounds < 1:
        raise ValueError("expected at least one round")
    lines = raw.decode("utf-8").splitlines()
    if len(lines) < 2 or lines[-2] != "PASS" or not re.fullmatch(
        r"ok\s+itom\.local/engine/carrier/imap\s+\d+\.\d+s", lines[-1]
    ):
        raise ValueError("missing final Go package pass")
    expected = list(expected_round())
    if len(lines)-2 != rounds*len(expected):
        raise ValueError("wrong number of observations")
    for i, line in enumerate(lines[:-2]):
        line = re.sub(r"^(?:consumer_restart|process_pair|opposite)_test\.go:\d+: ", "", line.strip())
        line = re.sub(r" \(\d+\.\d+s\)$", "", line)
        if line != expected[i % len(expected)]:
            raise ValueError(f"unexpected observation on line {i+1}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("--rounds", type=int, default=3)
    args = parser.parse_args()
    raw = args.log.read_bytes()
    verify(raw, args.rounds)
    print(f"verified={args.rounds*2*len(ROLES)} sha256={sha256(raw).hexdigest()}")


if __name__ == "__main__":
    main()
