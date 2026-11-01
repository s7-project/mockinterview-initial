import { Link } from "react-router-dom";
import { useAuth } from "../auth";

const features = [
  ["🎯", "Focused technical rounds", "Python, Java, C, C++, SQL, DBMS, OOP, DSA and general technical topics at three difficulty levels."],
  ["🗣", "Type or speak your answers", "Answer in text, or record your voice and review it before submitting."],
  ["📊", "Detailed feedback", "Per-question scores, missing concepts, strengths, weaknesses and topics to study next."],
];
const steps = ["Create a free account", "Pick a topic and difficulty", "Answer five questions, one at a time", "Review your report and track progress"];

export default function Landing() {
  const { user } = useAuth();
  return (
    <main>
      <section className="hero">
        <div className="container hero-inner">
          <span className="pill">Mock interviews for students and freshers</span>
          <h1>Practise technical interviews <span className="grad">before the real one.</span></h1>
          <p className="lead">MockMATE asks you five technical questions, evaluates every answer against the key concepts, and tells you exactly what to revise.</p>
          <div className="row center">
            {user ? (
              <Link to="/dashboard" className="btn btn-primary btn-lg">Go to Dashboard</Link>
            ) : (
              <>
                <Link to="/register" className="btn btn-primary btn-lg">Get Started</Link>
                <Link to="/login" className="btn btn-light btn-lg">Login</Link>
              </>
            )}
          </div>
        </div>
      </section>

      <section className="container section">
        <h2 className="center-text">Everything you need to prepare</h2>
        <div className="grid-3">
          {features.map(([icon, title, text]) => (
            <article className="card feature" key={title}>
              <div className="icon">{icon}</div>
              <h3>{title}</h3>
              <p className="muted">{text}</p>
            </article>
          ))}
        </div>
      </section>

      <section className="container section">
        <h2 className="center-text">How it works</h2>
        <ol className="steps">
          {steps.map((s, i) => (<li key={s} className="card"><span className="step-no">{i + 1}</span>{s}</li>))}
        </ol>
        <p className="muted center-text small note">Scoring currently uses a concept-and-structure evaluator. It is a practice guide, not a hiring verdict.</p>
      </section>
      <footer className="footer"><div className="container">© {new Date().getFullYear()} MockMATE</div></footer>
    </main>
  );
}
