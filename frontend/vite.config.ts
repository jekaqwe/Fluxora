import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const buildVersion = new Date().toISOString();

// Publish a tiny build marker so already-open tabs can detect a deployment.
const versionPlugin = {
  name: "fluxora-version",
  generateBundle(this: {
    emitFile: (file: {
      type: "asset";
      fileName: string;
      source: string;
    }) => void;
  }) {
    this.emitFile({
      type: "asset",
      fileName: "version.json",
      source: JSON.stringify({ version: buildVersion }),
    });
  },
};

// https://vite.dev/config/
export default defineConfig({
  define: {
    __FLUXORA_BUILD_VERSION__: JSON.stringify(buildVersion),
  },
  plugins: [react(), tailwindcss(), versionPlugin],
  server: {
    proxy: {
      "/api": {
        target: "http://localhost:8080",
        changeOrigin: true,
      },
    },
  },
});
