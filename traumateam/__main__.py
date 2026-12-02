"""Main execution entry point for `python -m traumateam`."""

from __future__ import annotations

import sys

from traumateam.cli import main

if __name__ == "__main__":
    sys.exit(main())
