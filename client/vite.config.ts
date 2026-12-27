import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vitest/config';

// 配布物は、すべてを、ビルドの時点でまとめる。実行時に、第三者の配信元から、取得しない(ADR-0002)。
export default defineConfig({
  plugins: [svelte()],
  test: {
    include: ['src/**/*.test.ts'],
    environment: 'node',
  },
});
