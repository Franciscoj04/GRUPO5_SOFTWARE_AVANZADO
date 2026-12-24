import { defineConfig } from 'vite'

// El cliente lee el contrato desde ../monolito/proto, por eso se permite la carpeta superior.
export default defineConfig({
  server: { port: 5173, strictPort: true, fs: { allow: ['..'] } },
  esbuild: { jsx: 'automatic' },
})
