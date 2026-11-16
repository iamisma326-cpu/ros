import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

// el backend habla /api y la interfaz pide /api: en desarrollo se redirige
// para no tener que meter CORS ni un dominio detras
const backend = process.env.ROS_BACKEND ?? 'http://127.0.0.1:8080';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    host: '127.0.0.1',
    port: 4310,
    strictPort: true,
    // las peticiones a /api van al backend de go
    proxy: { '/api': { target: backend, changeOrigin: true } },
  },
  build: { outDir: 'dist', emptyOutDir: true },
});
