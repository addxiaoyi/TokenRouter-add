import { defineConfig, mergeConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { tokenrouterPlugin } from "@tokenflux/tokenrouter-plugin-sdk/vite";

// vite.config.ts builds the administrator page as the host's single IIFE asset.
// The SDK supplies the Vue globals and plugin-scoped stylesheet transformation,
// keeping these assets compatible with the native plugin loader and theme.
export default defineConfig(
  mergeConfig(
    tokenrouterPlugin({
      pluginId: "helstare.channels",
      outDir: "../dist/frontend",
    }),
    { plugins: [vue()] },
  ),
);
