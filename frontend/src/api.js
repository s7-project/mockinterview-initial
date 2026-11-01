import axios from "axios";

export const TOKEN_KEY = "mockmate_token";

// Central API client: every request carries the JWT; a 401 on a protected call logs the user out.
const api = axios.create({ baseURL: import.meta.env.VITE_API_URL || "/api", timeout: 60000 });

api.interceptors.request.use((cfg) => {
  const token = localStorage.getItem(TOKEN_KEY);
  if (token) cfg.headers.Authorization = `Bearer ${token}`;
  return cfg;
});

api.interceptors.response.use(
  (r) => r,
  (err) => {
    const url = err.config?.url || "";
    if (err.response?.status === 401 && !url.startsWith("/auth/login")) {
      window.dispatchEvent(new Event("mockmate:unauthorized"));
    }
    return Promise.reject(err);
  }
);

export function errorMessage(err, fallback = "Something went wrong. Please try again.") {
  if (!err?.response) return err?.code === "ECONNABORTED" ? "The request timed out. Please try again." : "Cannot reach the server. Is the backend running?";
  const d = err.response.data?.detail;
  if (typeof d === "string") return d;
  if (Array.isArray(d)) return d.map((e) => (e.msg || "").replace(/^Value error, /, "")).filter(Boolean).join(". ") || fallback;
  return fallback;
}

export default api;
