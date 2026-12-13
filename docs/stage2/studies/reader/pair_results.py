"""Keep the historical CLI and parse entry point for paired TLS studies."""
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[4] / "scripts/stage2"))
from pair_evidence import main, parse

if __name__ == "__main__":
    main()
