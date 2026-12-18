"""Runtime configuration for the ML engine service.

Only a handful of knobs exist today (evaluator choice, STT settings). Values are
read from the environment; a local ``.env`` file is loaded first as a dev
convenience so ``cp .env.example .env`` is all that is needed to run locally.
"""
from __future__ import annotations

import logging
import os
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parent.parent
log = logging.getLogger("ml_engine")


def _load_dotenv() -> None:
    env_file = BASE_DIR / ".env"
    if not env_file.exists():
        return
    for line in env_file.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if line and not line.startswith("#") and "=" in line:
            key, value = line.split("=", 1)
            os.environ.setdefault(key.strip(), value.strip().strip('"').strip("'"))


_load_dotenv()

# Hard cap for uploaded recordings (the backend applies its own limit too -
# this is defence in depth for a service that may be reached directly).
MAX_AUDIO_BYTES = int(os.environ.get("MAX_AUDIO_MB", "25")) * 1024 * 1024
