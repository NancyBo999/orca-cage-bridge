import type { OrcaWorkerApi } from 'orca/worker'
import type { Action, Probe, Receipt, Summary } from './protocol'
import { localProbe } from './local.mjs'

function isLocal(host: string | null): boolean {
  return host === 'local' || host === null
}

export function activateWith(probe: Probe) {
  return function activate(orca: OrcaWorkerApi) {
    async function load(signal: AbortSignal): Promise<Summary> {
      try {
        const [approved, list, focused] = await Promise.all([
          probe.list(signal),
          orca.host.call('workspace.list', {}),
          orca.host.call('workspace.readContext', {})
        ])
        const allowed = new Set(approved.paths)
        const items = list.workspaces
          .filter(row => approved.code === 'ok' && isLocal(row.hostId) && allowed.has(row.path))
          .map(row => ({ id:row.id, name:row.name, path:row.path }))
        const focus = focused ? { id:focused.workspaceId ?? '', name:focused.displayName } : null
        return { code: approved.code, items, focus, partial: list.truncated || approved.partial }
      } catch {
        return {code:'unavailable', items:[], focus:null, partial:false}
      }
    }

    async function run(input: Action, signal: AbortSignal): Promise<Receipt> {
      if (!input?.id || !['open', 'check'].includes(input.action)) return {code:'stale',opened:false}
      const current = await load(signal)
      if (current.code !== 'ok') return {code:current.code, opened:false}
      const item = current.items.find(row => row.id === input.id)
      if (!item || signal.aborted) return {code:'stale',opened:false}
      try {
        const code = await probe.check(item.path, signal)
        if (code !== 'ok' || input.action === 'check') return {code,opened:false}
        // A workspace can move while Cage is checking the mount.
        const latest = await orca.host.call('workspace.list', {})
        const matching = latest.workspaces.filter(row => row.id === item.id)
        if (signal.aborted || matching.length !== 1 || !isLocal(matching[0].hostId) || matching[0].path !== item.path) {
          return {code:'stale',opened:false}
        }
        const result = await orca.host.call('workspace.open', {workspaceId:item.id})
        return {code:'ok',opened:result.opened}
      } catch {
        return {code:'unavailable',opened:false}
      }
    }
    orca.panels.handle('cage.list', (_, {signal}) => load(signal))
    orca.panels.handle('cage.project', (input, {signal}) => run(input,signal))
  }
}

export default function activate(orca: OrcaWorkerApi) {
  activateWith(localProbe)(orca)
}
