import axios from "axios";

export const TOKEN_KEY = "mockmate_token";

// Central API client. The backend serves /api/v1 (see api/openapi.yaml);
// every request carries the JWT; a 401 on a protected call logs the user out.
const api = axios.create({ baseURL: import.meta.env.VITE_API_URL || "/api/v1", timeout: 60000 });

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

// The backend returns a single error envelope for every failure:
//   { error: { code, message, details: [{ field, message }] } }
export function errorMessage(err, fallback = "Something went wrong. Please try again.") {
  if (!err?.response) {
    return err?.code === "ECONNABORTED"
      ? "The request timed out. Please try again."
      : "Cannot reach the server. Is the backend running?";
  }
  const e = err.response.data?.error;
  if (e?.message && Array.isArray(e.details) && e.details.length) {
    const fields = e.details.map((d) => d.message).filter(Boolean);
    if (fields.length) return `${e.message} ${fields.join(". ")}`.trim();
  }
  return e?.message || fallback;
}

export default api;
