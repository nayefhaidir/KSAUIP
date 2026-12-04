import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', '');
  const apiTarget = env.API_PROXY_TARGET || 'http://localhost:8080';
  return {
  plugins: [react(), tailwindcss()],
  server: { port: 5173, proxy: { '/api': apiTarget, '/health': apiTarget } },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return;
          if (id.includes('/recharts/')) return 'charts';
          if (/\/(react|react-dom|scheduler)\//.test(id)) return 'react-vendor';
          if (id.includes('/lucide-react/')) return 'icons';
          if (id.includes('/@tanstack/') || id.includes('/react-router') || id.includes('/react-hook-form/') || id.includes('/@hookform/') || id.includes('/zod/')) return 'app-vendor';
        },
      },
    },
  },
  };
});
