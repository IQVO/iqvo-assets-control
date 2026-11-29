import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// Standalone (no mergeConfig with vite.config.ts): the app config reads argv
// and env for the base path, which tests must not depend on.
export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    css: false,
    include: ["src/**/*.test.{ts,tsx}"],
    testTimeout: 15000,
  },
});
