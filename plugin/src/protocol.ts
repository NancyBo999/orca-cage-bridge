export type Code = 'ok' | 'offline' | 'missing' | 'account' | 'mount' | 'stale' | 'unavailable'
export type Item = {id: string, name: string, path: string}
export type Summary = {
  code: Code
  items: Item[]
  focus: {id: string, name: string} | null
  partial: boolean
}
export type Action = {id: string, action: 'check' | 'open'}
export type Receipt = {code: Code, opened: boolean}
export type Probe = {
  list: (signal: AbortSignal) => Promise<{code: Code, paths: string[], partial: boolean}>
  check: (directory: string, signal: AbortSignal) => Promise<Code>
}

declare module 'orca' {
  interface PluginRequests {
    'cage.list': {output: Summary}
    'cage.project': {input: Action, output: Receipt}
  }
}
