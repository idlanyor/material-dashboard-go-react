import { fileURLToPath, URL } from "node:url";
import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";

const src = fileURLToPath(new URL("./src", import.meta.url));

// The CRA project imported modules relative to src/ (jsconfig baseUrl), for
// example `import MDBox from "components/MDBox"`. These aliases keep that.
const srcDirs = ["App", "assets", "auth", "components", "context", "examples", "layouts", "routes", "services"];

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "VITE_");
  return {
    plugins: [react()],
    resolve: {
      alias: srcDirs.map((dir) => ({
        find: new RegExp(`^${dir}(?=/|$)`),
        replacement: `${src}/${dir}`,
      })),
    },
    server: {
      port: 5173,
      // In development, calls to /api go to the Go API so no CORS setup is needed.
      proxy: {
        "/api": {
          target: env.VITE_DEV_API_PROXY || "http://localhost:8080",
          changeOrigin: true,
          rewrite: (p) => p.replace(/^\/api/, ""),
        },
      },
    },
    build: {
      outDir: "dist",
      chunkSizeWarningLimit: 1500,
    },
  };
});
