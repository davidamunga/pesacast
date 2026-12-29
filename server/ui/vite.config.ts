import tailwind from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [react(), tailwind()],
  // The server puts a new value here each time it sends the page. ui.go looks for the same word.
  html: { cspNonce: "PAGE_NONCE" },
  build: { outDir: "dist/app", emptyOutDir: true, assetsInlineLimit: 0, license: true },
  server: { proxy: { "/api": { target: "http://127.0.0.1:8080", changeOrigin: false } } },
})
