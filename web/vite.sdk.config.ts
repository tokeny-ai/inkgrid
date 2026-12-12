import { defineConfig } from 'vite';
import path from 'path';

export default defineConfig({
  build: {
    outDir: path.resolve(__dirname, '../cmd/inkgrid/webui/sdk'),
    emptyOutDir: true,
    lib: {
      entry: path.resolve(__dirname, 'src/sdk/inkgrid-sdk.ts'),
      name: 'InkGridSDK',
      fileName: (fmt) => `inkgrid-sdk.${fmt}.js`,
      formats: ['umd', 'es'],
    },
  },
});
