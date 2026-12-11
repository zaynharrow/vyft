import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  build: {
    rolldownOptions: {
      output: {
        manualChunks: (id) => {
          if (!id.includes("node_modules")) return;
          if (
            /[\\/]node_modules[\\/](react|react-dom|scheduler|react-router)[\\/]/.test(
              id,
            )
          ) {
            return "vendor-react";
          }
          if (id.includes("@tanstack/")) return "vendor-query";
          if (id.includes("react-aria") || id.includes("@react-aria") || id.includes("@react-stately"))
            return "vendor-aria";
          if (id.includes("@xyflow/")) return "vendor-xyflow";
          if (id.includes("/motion/") || id.includes("framer-motion"))
            return "vendor-motion";
          if (id.includes("react-hook-form")) {
            return "vendor-forms";
          }
        },
      },
    },
  },
  server: {
    host: true,
    port: 3000,
    strictPort: true,
    proxy: {
      "/api": {
        target: "http://localhost:8080",
        changeOrigin: false,
      },
    },
  },
  preview: {
    host: true,
    port: 3000,
    strictPort: true,
    proxy: {
      "/api": {
        target: "http://localhost:8080",
        changeOrigin: false,
      },
    },
  },
});
