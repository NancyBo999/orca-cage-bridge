import type { OrcaWorkerApi, PanelCaller } from 'orca/worker'
import type { Action, Offer, Probe, Receipt, Share, Summary, Usage, Code } from './protocol'
import { localProbe } from './local.mjs'
import { usageLabel } from './usage'

function isLocal(host: string | null): boolean {
  return host === 'local' || host === null
}

// Host commands belong to the worker. The panel only imports display helpers.
function startUsage(orca:OrcaWorkerApi,probe:Probe) {
  let latest:Usage={status:'unavailable'}
  let reading:Promise<Usage>|undefined
  let refreshing:Promise<Usage>|undefined
  const update=async (refresh:boolean,signal:AbortSignal):Promise<Usage>=>{
    if (refresh) await orca.host.call('statusBar.update',{id:'claude-usage',text:'Claude 查询中…',tone:'neutral'}).catch(()=>{})
    try { latest=await probe.usage(refresh,signal) }
    catch { latest={status:'unavailable'} }
    await orca.host.call('statusBar.update',usageLabel(latest)).catch(()=>{})
    orca.panels.post('cage.usageChanged',latest)
    return latest
  }
  function readCache() {
    if(refreshing) return refreshing
    if(!reading) reading=update(false,new AbortController().signal).finally(()=>{reading=undefined})
    return reading
  }
  function refresh(signal:AbortSignal) {
    if(!refreshing) refreshing=(async()=>{
      if(reading) await reading
      return signal.aborted ? latest : update(true,signal)
    })().finally(()=>{refreshing=undefined})
    return refreshing
  }
  orca.commands.register('refreshUsage',async (_,{signal})=>{await refresh(signal)})
  orca.panels.handle('cage.usage',(_,{signal})=>refresh(signal))
  void readCache()
  // A manual quota lookup can take seconds. Never hold a workspace change
  // or a share receipt behind it. The completed lookup posts its own event.
  return {readCache,get:()=>reading??Promise.resolve(latest)}
}

export function activateWith(probe: Probe) {
  return function activate(orca: OrcaWorkerApi) {
    const usage=startUsage(orca,probe)
    const offers=new Map<string,{id:string,offer:Offer}>()
    let granting=false

    async function currentWorkspace() {
      const [list,focused]=await Promise.all([
        orca.host.call('workspace.list',{}),orca.host.call('workspace.readContext',{})
      ])
      const id=focused?.workspaceId
      const matches=list.workspaces.filter(row=>row.id===id)
      const current=!list.truncated && id && matches.length===1 && isLocal(matches[0].hostId)
        ? matches[0] : null
      return {list,current,focused}
    }

    async function load(signal: AbortSignal, panel?:PanelCaller): Promise<Summary> {
      if(panel) offers.delete(panel.id)
      try {
        const [approved,{list,current,focused}]=await Promise.all([probe.list(signal),currentWorkspace()])
        const allowed = new Set(approved.paths)
        const items = list.workspaces
          .filter(row => approved.code === 'ok' && isLocal(row.hostId) && allowed.has(row.path))
          .map(row => ({ id:row.id, name:row.name, path:row.path }))
        const focus = focused ? { id:focused.workspaceId ?? '', name:focused.displayName } : null
        const result:Summary={code:approved.code,items,focus,partial:list.truncated||approved.partial}
        if (panel && panel.contributionId==='claude-cage' && panel.surface==='panel' && current &&
            !result.partial && result.code==='ok' && !allowed.has(current.path) && !granting) {
          const offer=await probe.preview(current.path,signal)
          // A newly discovered worktree can be absent from the CLI's compact
          // inventory. Confirm the exact local path independently in Cage.
          if (offer?.state==='shared' && offer.path===current.path) {
            items.push({id:current.id,name:current.name,path:current.path})
          } else if (offer?.state==='ready' && offer.path===current.path && !signal.aborted && !granting) {
            if(offers.size>=16) offers.clear()
            offers.set(panel.id,{id:current.id,offer})
            result.offer=offer
          }
        }
        if(panel) result.usage=await usage.get()
        return result
      } catch {
        return {code:'unavailable', items:[], focus:null, partial:false}
      }
    }

    async function share(input:Share,panel:PanelCaller,signal:AbortSignal):Promise<{code:Code}> {
      const seen=offers.get(panel.id)
      const stale={code:'stale'} as const
      if(granting || !seen || !input || Object.keys(input).length!==2 ||
          input.id!==seen.id || input.stamp!==seen.offer.stamp ||
          panel.surface!=='panel' || panel.contributionId!=='claude-cage' || signal.aborted) return stale
      // Consume the preview before any await. Only a fresh list can offer it
      // again, including after timeouts, repeated presses or lost receipts.
      granting=true
      offers.clear()
      let attempted=false
      try {
        const {current}=await currentWorkspace()
        if(!current || current.id!==seen.id || current.path!==seen.offer.path || signal.aborted) return stale
        const verified=await probe.preview(current.path,signal)
        if(verified?.state!=='ready' || verified.stamp!==seen.offer.stamp || verified.mode!==seen.offer.mode || verified.path!==current.path) return stale
        const {current:last}=await currentWorkspace()
        if(!last || last.id!==current.id || last.path!==current.path || signal.aborted) return stale
        attempted=true
        const code=await probe.share(last.path,last.id,verified.stamp,signal)
        return {code}
      } catch {
        return {code:attempted?'unknown':'stale'}
      } finally {
        granting=false
      }
    }

    async function run(input: Action, signal: AbortSignal): Promise<Receipt> {
      if (!input?.id || !['open','check'].includes(input.action)) return {code:'stale',opened:false}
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
    orca.panels.handle('cage.list', (_, {signal,panel}) => load(signal,panel))
    orca.panels.handle('cage.share',(input,{panel,signal})=>share(input,panel,signal))
    orca.panels.handle('cage.project', (input, {signal}) => run(input,signal))
    return usage
  }
}

let timer:ReturnType<typeof setInterval>|undefined
export default function activate(orca: OrcaWorkerApi) {
  const usage=activateWith(localProbe)(orca)
  // Only local Cage snapshots are read here. A network quota refresh always
  // requires a click in the sidebar or status bar.
  timer=setInterval(()=>{void usage.readCache()},60_000)
}

export function deactivate() {
  if(timer!==undefined) clearInterval(timer)
  timer=undefined
}
