import { useCallback, useEffect, useRef, useState } from "react";

const MAX_SECONDS = 180;
const pickMime = () => ["audio/webm;codecs=opus", "audio/webm", "audio/mp4"].find((t) => window.MediaRecorder?.isTypeSupported?.(t)) || "";

/** Records with MediaRecorder, lets the user preview / re-record, and reports the Blob via onChange. */
export default function AudioRecorder({ onChange, disabled }) {
  const [phase, setPhase] = useState("idle"); // idle | recording | recorded
  const [seconds, setSeconds] = useState(0);
  const [url, setUrl] = useState(null);
  const [error, setError] = useState("");
  const recRef = useRef(null);
  const streamRef = useRef(null);
  const chunks = useRef([]);
  const timer = useRef(null);

  const cleanupStream = () => { streamRef.current?.getTracks().forEach((t) => t.stop()); streamRef.current = null; };
  const stop = useCallback(() => {
    clearInterval(timer.current);
    if (recRef.current && recRef.current.state !== "inactive") recRef.current.stop();
  }, []);

  useEffect(() => () => { clearInterval(timer.current); if (recRef.current?.state === "recording") recRef.current.stop(); cleanupStream(); }, []);
  useEffect(() => () => { if (url) URL.revokeObjectURL(url); }, [url]);

  async function start() {
    setError("");
    if (!navigator.mediaDevices?.getUserMedia || !window.MediaRecorder) {
      setError("Audio recording is not supported in this browser. Please type your answer.");
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      streamRef.current = stream;
      const mimeType = pickMime();
      const rec = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
      chunks.current = [];
      rec.ondataavailable = (e) => e.data.size && chunks.current.push(e.data);
      rec.onstop = () => {
        const blob = new Blob(chunks.current, { type: rec.mimeType || mimeType || "audio/webm" });
        cleanupStream();
        setUrl(URL.createObjectURL(blob));
        setPhase("recorded");
        onChange(blob);
      };
      rec.start();
      recRef.current = rec;
      setSeconds(0);
      setPhase("recording");
      timer.current = setInterval(() => setSeconds((s) => { if (s + 1 >= MAX_SECONDS) stop(); return s + 1; }), 1000);
    } catch (e) {
      setError(e.name === "NotAllowedError" ? "Microphone permission was denied. Allow access in your browser settings." : "Could not access a microphone.");
    }
  }

  function reset() { setUrl(null); setSeconds(0); setPhase("idle"); onChange(null); }
  const fmt = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;

  return (
    <div className="recorder">
      {phase === "idle" && (
        <button type="button" className="mic" onClick={start} disabled={disabled} aria-label="Start recording">🎙</button>
      )}
      {phase === "recording" && (
        <button type="button" className="mic recording" onClick={stop} aria-label="Stop recording">■</button>
      )}
      {phase === "recorded" && url && (
        <div className="preview">
          <audio controls src={url} />
          <button type="button" className="btn btn-ghost btn-sm" onClick={reset} disabled={disabled}>Re-record</button>
        </div>
      )}
      <p className="muted small">
        {phase === "idle" && "Tap the microphone and speak your answer."}
        {phase === "recording" && `Recording... ${fmt(seconds)} (tap to stop, max ${fmt(MAX_SECONDS)})`}
        {phase === "recorded" && `Recorded ${fmt(seconds)} - preview it, then submit or re-record.`}
      </p>
      {error && <p className="alert alert-error" role="alert">{error}</p>}
    </div>
  );
}
