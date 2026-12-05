import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// `npm run dev` proxies to the core container.
export default defineConfig({
  plugins: [react()],
  server: { port: 6110, proxy: { "/api": "http://127.0.0.1:6100" } },
});
