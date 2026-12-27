import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'

export default {
  plugins: [react(), tailwindcss()],
  server: {
    host: '127.0.0.1', port: 5173, strictPort: true,
    watch: { usePolling: false, ignored: ['**/dist/**','**/coverage/**','**/.git/**','**/node_modules/**'] },
    hmr: { host: '127.0.0.1', protocol: 'ws', clientPort: 5173 }
  },
  resolve: { alias: { '@': fileURLToPath(new URL('.', import.meta.url)) } }
}

