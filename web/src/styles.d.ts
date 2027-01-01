import 'react';

declare module 'react' {
  interface CSSProperties {
    '--cursor'?: `${number}%`;
    '--length'?: `${number}%`;
    '--direction'?: 1 | -1;
  }
}
