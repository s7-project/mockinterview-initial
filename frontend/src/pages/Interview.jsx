import { useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import api, { errorMessage } from "../api";
import AudioRecorder from "../components/AudioRecorder";
import Spinner from "../components/Spinner";

export default function Interview() {
  const { id } = useParams();
  const navigate = useNavigate();
  const [state, setState] = useState(null);
  const [meta, setMeta] = useState(null);
  const [mode, setMode] = useState("text");
  const [text, setText] = useState("");
  const [blob, setBlob] = useState(null);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const lock = useRef(false); // synchronous guard against double submission

  useEffect(() => {
    Promise.all([api.get(`/interviews/${id}`), api.get("/meta")])
      .then(([s, m]) => {
        if (s.data.status === "completed") return navigate(`/results/${id}`, { replace: true });
        setState(s.data);
        setMeta(m.data);
      })
      .catch((e) => setError(errorMessage(e, "Could not load this interview.")));
  }, [id, navigate]);

  if (error && !state) return <main className="container section"><p className="alert alert-error">{error}</p></main>;
  if (!state || !meta) return <Spinner label="Loading your interview..." />;

  const q = state.current_question;
  if (!q) return <Spinner label="Wrapping up..." />;
  const total = state.total_questions;
  const progress = Math.round((state.answered / total) * 100);
  const sttOff = mode === "audio" && !meta.stt_available;
  const canSubmit = !submitting && q && !sttOff && (mode === "text" ? text.trim().length > 0 : !!blob);

  async function submit() {
    if (lock.current || !canSubmit) return;
    lock.current = true;
    setSubmitting(true);
    setError("");
    try {
      let res;
      if (mode === "text") {
        // v1 API: the answer always applies to the current question - the
        // server enforces the order, no question_id needed.
        res = await api.post(`/interviews/${id}/answers`, { answer_text: text.trim() });
      } else {
        const fd = new FormData();
        fd.append("audio", blob, blob.type.includes("mp4") ? "answer.m4a" : "answer.webm");
        res = await api.post(`/interviews/${id}/answers/audio`, fd);
      }
      if (res.data.completed) return navigate(`/results/${id}`);
      setState(res.data.state);
      setText("");
      setBlob(null);
    } catch (e) {
      setError(errorMessage(e));
      if (e.response?.status === 409) api.get(`/interviews/${id}`).then((r) => setState(r.data)).catch(() => {});
    } finally {
      lock.current = false;
      setSubmitting(false);
    }
  }

  return (
    <main className="container section narrow">
      <div className="row between">
        <strong>{state.category} · <span className="cap">{state.difficulty}</span></strong>
        <span className="muted">Question {q.order} of {total}</span>
      </div>
      <div className="progress" role="progressbar" aria-valuenow={progress} aria-valuemin={0} aria-valuemax={100}>
        <div style={{ width: `${progress}%` }} />
      </div>

      <div className="interviewer">
        <div className="avatar">AI</div>
        <div className="bubble" key={q.id}>
          <span className="small muted">AI Interviewer</span>
          <p>{q.text}</p>
        </div>
      </div>

      <div className="card answer-card">
        <div className="tabs" role="tablist">
          <button role="tab" aria-selected={mode === "text"} className={mode === "text" ? "active" : ""} onClick={() => setMode("text")} disabled={submitting}>⌨ Type answer</button>
          <button role="tab" aria-selected={mode === "audio"} className={mode === "audio" ? "active" : ""} onClick={() => setMode("audio")} disabled={submitting}>🎙 Record answer</button>
        </div>

        {mode === "text" ? (
          <>
            <textarea rows={7} value={text} onChange={(e) => setText(e.target.value)} disabled={submitting}
              placeholder="Type your answer here. Cover the definition, how it works and an example." maxLength={5000} />
            <div className="muted small right">{text.length}/5000</div>
          </>
        ) : meta.stt_available ? (
          <AudioRecorder key={q.id} onChange={setBlob} disabled={submitting} />
        ) : (
          <p className="alert alert-info">
            Audio answers need a speech-to-text engine, which is not enabled on this server, so a recording cannot be evaluated.
            Please use <button className="linklike" onClick={() => setMode("text")}>Type answer</button>.
            (Admin: install <code>faster-whisper</code> - see the README.)
          </p>
        )}

        {error && <p className="alert alert-error" role="alert">{error}</p>}
        <button className="btn btn-primary btn-block" onClick={submit} disabled={!canSubmit}>
          {submitting ? <><span className="spinner sm" /> Evaluating your answer...</> : q.order === total ? "Submit & Finish" : "Submit Answer"}
        </button>
      </div>
    </main>
  );
}
