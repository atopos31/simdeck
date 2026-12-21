import fs from "fs"
import path from "path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

const webdistDir = path.resolve(__dirname, "../cmd/simdeck/webdist")

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    {
      name: "preserve-webdist-gitkeep",
      closeBundle() {
        fs.writeFileSync(path.join(webdistDir, ".gitkeep"), "")
      },
    },
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8090",
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: "../cmd/simdeck/webdist",
    emptyOutDir: true,
  },
})
