import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In dev, /api is proxied to the Go backend so no CORS setup is needed locally.
// The frontend calls /api/v1/... (see src/api.js and api/openapi.yaml).
export default defineConfig({
  plugins: [react()],
  server: { port: 5173, proxy: { "/api": "http://localhost:8080" } },
});
