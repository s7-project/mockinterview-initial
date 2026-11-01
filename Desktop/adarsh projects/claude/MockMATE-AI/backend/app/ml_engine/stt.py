"""Speech-to-text adapter.

Audio answers are only evaluated when a real transcription backend is installed.
Install ``faster-whisper`` (and set ``STT_PROVIDER=faster-whisper``) to enable it.
Without it, ``transcribe`` raises ``TranscriptionUnavailable`` and the API tells the
user honestly instead of pretending the audio was evaluated.
"""
from __future__ import annotations

import importlib.util
import os
from functools import lru_cache


class TranscriptionUnavailable(Exception):
    pass


def is_available() -> bool:
    provider = os.environ.get("STT_PROVIDER", "faster-whisper").lower()
    return provider == "faster-whisper" and importlib.util.find_spec("faster_whisper") is not None


@lru_cache(maxsize=1)
def _model():
    from faster_whisper import WhisperModel
    return WhisperModel(os.environ.get("WHISPER_MODEL", "base"), device="cpu", compute_type="int8")


def transcribe(path: str) -> str:
    if not is_available():
        raise TranscriptionUnavailable("No speech-to-text engine is installed on the server.")
    segments, _ = _model().transcribe(path, vad_filter=True)
    return " ".join(s.text.strip() for s in segments).strip()
