/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Override the API base path (default: /api/v1, proxied in development). */
  readonly VITE_API_BASE_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
