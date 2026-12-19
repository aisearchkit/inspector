import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath } from 'node:url';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    host: '0.0.0.0',
    port: 8000,
    strictPort: true,
    proxy: {
      '/api': {
        target: process.env.API_PROXY_TARGET || 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: '.public',
    emptyOutDir: true,
    target: 'es2022',
    sourcemap: false,
    chunkSizeWarningLimit: 700,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return;
          if (id.includes('/@base-ui/react/') || id.includes('/@base-ui/utils/')) return 'base-ui-vendor';
          if (id.includes('@tanstack/react-table') || id.includes('@tanstack/table-core') || id.includes('@tanstack/react-virtual') || id.includes('@tanstack/virtual-core')) return 'tanstack-table';
          if (id.includes('recharts') || id.includes('echarts')) return 'charts';
          if (id.includes('@tanstack') || id.includes('react-dom') || id.includes('/react/')) return 'framework-vendor';
        },
      },
    },
  },
});
