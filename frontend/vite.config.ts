import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// В dev-режиме API и картинки проксируются на бэкенд, поэтому браузер
// видит один origin и сессионная cookie работает без CORS.
const backend = process.env.BACKEND_URL ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react()],
  server: {
    host: true,
    port: 5173,
    proxy: {
      "/api": backend,
      "/uploads": backend,
    },
    // Изменения файлов с Windows-хоста не доходят до контейнера через inotify.
    watch: process.env.VITE_POLLING ? { usePolling: true, interval: 300 } : undefined,
  },
});
