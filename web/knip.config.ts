import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  // static-keys.ts is read by the i18n scanner, not imported.
  ignore: ['src/components/ui/**', 'src/i18n/static-keys.ts'],
}

export default config
