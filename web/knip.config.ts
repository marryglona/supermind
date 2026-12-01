import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  // static-keys.ts is read by the i18n scanner, not imported.
  ignore: ['src/components/ui/**', 'src/i18n/static-keys.ts'],
  // Used only by the shadcn primitives in src/components/ui/, which are ignored above.
  ignoreDependencies: [
    'embla-carousel-react',
    'input-otp',
    'react-resizable-panels',
    'recharts',
  ],
}

export default config
