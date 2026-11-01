import { useState } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router-dom";
import { errorMessage } from "../api";
import { useAuth } from "../auth";

export default function Login() {
  const { user, login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [form, setForm] = useState({ email: "", password: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  if (user) return <Navigate to="/dashboard" replace />;

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value });
  async function onSubmit(e) {
    e.preventDefault();
    if (busy) return;
    setError("");
    if (!form.email.trim() || !form.password) return setError("Enter your email and password.");
    setBusy(true);
    try {
      await login(form.email.trim(), form.password);
      navigate(location.state?.from || "/dashboard", { replace: true });
    } catch (err) {
      setError(errorMessage(err, "Login failed."));
      setBusy(false);
    }
  }

  return (
    <main className="auth-wrap">
      <form className="card auth-card" onSubmit={onSubmit} noValidate>
        <h1>Welcome back</h1>
        <p className="muted">Log in to continue practising.</p>
        {error && <p className="alert alert-error" role="alert">{error}</p>}
        <label>Email address
          <input type="email" autoComplete="email" value={form.email} onChange={set("email")} placeholder="you@example.com" required />
        </label>
        <label>Password
          <input type="password" autoComplete="current-password" value={form.password} onChange={set("password")} required />
        </label>
        <button className="btn btn-primary btn-block" disabled={busy}>{busy ? "Logging in..." : "Login"}</button>
        <p className="muted center-text">New here? <Link to="/register">Create an account</Link></p>
      </form>
    </main>
  );
}
