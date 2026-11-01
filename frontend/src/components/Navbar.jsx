import { useState } from "react";
import { Link, NavLink, useNavigate } from "react-router-dom";
import { useAuth } from "../auth";

export default function Navbar() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  const onLogout = () => { close(); logout(); navigate("/"); };

  return (
    <header className="nav">
      <div className="container nav-inner">
        <Link to={user ? "/dashboard" : "/"} className="brand" onClick={close}>
          <span className="brand-mark">M</span> MockMATE
        </Link>
        <button className="nav-toggle" aria-label="Toggle menu" onClick={() => setOpen((o) => !o)}>☰</button>
        <nav className={`nav-links ${open ? "open" : ""}`}>
          {user ? (
            <>
              <NavLink to="/dashboard" onClick={close}>Dashboard</NavLink>
              <NavLink to="/interview/new" onClick={close}>New Interview</NavLink>
              <NavLink to="/history" onClick={close}>History</NavLink>
              <span className="nav-user">{user.full_name.split(" ")[0]}</span>
              <button className="btn btn-ghost btn-sm" onClick={onLogout}>Logout</button>
            </>
          ) : (
            <>
              <NavLink to="/login" onClick={close}>Login</NavLink>
              <Link to="/register" className="btn btn-primary btn-sm" onClick={close}>Get Started</Link>
            </>
          )}
        </nav>
      </div>
    </header>
  );
}
