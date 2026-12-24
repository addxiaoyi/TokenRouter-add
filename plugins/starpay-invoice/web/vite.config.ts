import { defineConfig, mergeConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { tokenrouterPlugin } from '@tokenflux/tokenrouter-plugin-sdk/vite'

// vite.config.ts builds the user contribution as the host's single IIFE asset.
// The SDK supplies the Vue globals and scopes its stylesheet to the accepted plugin mount.
export default defineConfig(
  mergeConfig(
    tokenrouterPlugin({ pluginId: 'starpay.invoice', outDir: '../dist/frontend' }),
    { plugins: [vue()] },
  ),
)
