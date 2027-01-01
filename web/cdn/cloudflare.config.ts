import { defineConfig, triggers } from 'cf/config';

export default defineConfig({
  worker: {
    name: 'oddward-download-origin',
    compatibilityDate: '2027-01-01',
    entrypoint: './origin.ts',
    workersDev: false,
    triggers: [triggers.fetch({ pattern: 'origin-dl.nerv-base.com/oddward/releases/*', zone: 'nerv-base.com' })],
  },
});
