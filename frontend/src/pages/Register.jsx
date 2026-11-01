import { useState } from "react";
import { Link, Navigate, useNavigate } from "react-router-dom";
import { errorMessage } from "../api";
import { useAuth } from "../auth";

const EMAIL_RE = /^[^@\s]+@[^@\s]+\.[^@\s]+$/;

export default function Register() {
  const { user, register } = useAuth();
  const navigate = useNavigate();
  const [form, setForm] = useState({ full_name: "", email: "", password: "", confirm: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  if (user) return <Navigate to="/dashboard" replace />;

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value });
  function validate() {
    if (form.full_name.trim().length < 2) return "Enter your full name.";
    if (!EMAIL_RE.test(form.email.trim())) return "Enter a valid email address.";
    if (form.password.length < 8) return "Password must be at least 8 characters.";
    if (!/[A-Za-z]/.test(form.password) || !/\d/.test(form.password)) return "Password must contain a letter and a number.";
    if (form.password !== form.confirm) return "Passwords do not match.";
    return "";
  }
  async function onSubmit(e) {
    e.preventDefault();
    if (busy) return;
    const problem = validate();
    if (problem) return setError(problem);
    setError("");
    setBusy(true);
    try {
      await register(form.full_name.trim(), form.email.trim(), form.password);
      navigate("/dashboard", { replace: true });
    } catch (err) {
      setError(errorMessage(err, "Registration failed."));
      setBusy(false);
    }
  }

  return (
    <main className="auth-wrap">
      <form className="card auth-card" onSubmit={onSubmit} noValidate>
        <h1>Create your account</h1>
        <p className="muted">Start your first mock interview in under a minute.</p>
        {error && <p className="alert alert-error" role="alert">{error}</p>}
        <label>Full name
          <input autoComplete="name" value={form.full_name} onChange={set("full_name")} required />
        </label>
        <label>Email address
          <input type="email" autoComplete="email" value={form.email} onChange={set("email")} required />
        </label>
        <label>Password
          <input type="password" autoComplete="new-password" value={form.password} onChange={set("password")} placeholder="8+ characters, letters and numbers" required />
        </label>
        <label>Confirm password
          <input type="password" autoComplete="new-password" value={form.confirm} onChange={set("confirm")} required />
        </label>
        <button className="btn btn-primary btn-block" disabled={busy}>{busy ? "Creating account..." : "Register"}</button>
        <p className="muted center-text">Already registered? <Link to="/login">Login</Link></p>
      </form>
    </main>
  );
}
