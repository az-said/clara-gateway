import { defineConfig } from "vite";

const browser = process.env.CLARA_BROWSER_URL ?? "http://127.0.0.1:8790";

export default defineConfig({
  server: {
    port: 4173,
    proxy: {
      "/s": { target: browser, changeOrigin: true },
    },
  },
});
