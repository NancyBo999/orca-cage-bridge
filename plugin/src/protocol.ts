export type Code = 'ok' | 'offline' | 'missing' | 'account' | 'mount' | 'stale' | 'unavailable' | 'unknown'
export type Item = {id: string, name: string, path: string}
export type Offer = {path:string, state:'ready', mode:'normal'|'files', stamp:string}
export type Preview = Offer | (Omit<Offer,'state'> & {state:'shared'})
export type Share = {id:string, stamp:string}
export type QuotaWindow = {used:number, observed:number, reset:number}
export type Usage = {status:'current'|'cached'|'unavailable', fiveHour?:QuotaWindow, sevenDay?:QuotaWindow}
export type Summary = {
  code: Code
  items: Item[]
  focus: {id: string, name: string} | null
  partial: boolean
  offer?: Offer
  usage?: Usage
}
export type Action = {id: string, action: 'check' | 'open'}
export type Receipt = {code: Code, opened: boolean}
export type Probe = {
  list: (signal: AbortSignal) => Promise<{code: Code, paths: string[], partial: boolean}>
  check: (directory: string, signal: AbortSignal) => Promise<Code>
  preview: (directory:string,signal:AbortSignal) => Promise<Preview|null>
  share: (directory:string, id:string, stamp:string, signal:AbortSignal) => Promise<Code>
  usage: (refresh:boolean,signal:AbortSignal) => Promise<Usage>
}

declare module 'orca' {
  interface PluginRequests {
    'cage.list': {output: Summary}
    'cage.project': {input: Action, output: Receipt}
    'cage.share': {input:Share, output:{code:Code}}
    'cage.usage': {output:Usage}
  }
  interface PluginPanelEvents {
    'cage.usageChanged': Usage
  }
}
