import {assert, mockHost, mountWorker, test} from 'orca/testing'
import {activateWith} from './worker'
import type {Probe, Summary} from './protocol'

const folder = {id:'one',name:'Docs',kind:'folder',path:'/project/Docs',branch:null,hostId:'local'}
const privateRow = {...folder,id:'two',name:'Hidden',path:'/project/unshared'}
const remote = {...folder,id:'remote',hostId:'ssh:other'}
const active = {workspaceId:'two', displayName:'Hidden',branch:'',terminals:[{id:'t',title:'PRIVATE'}]}
const results = {
  'workspace.list':{workspaces:[folder,privateRow,remote],truncated:false},
  'workspace.readContext':active,
  'workspace.open':{opened:true}
}
const probe: Probe = {
  list:async()=>({code:'ok',paths:['/project/Docs'],partial:false}),
  check:async()=> 'ok',
  preview:async()=>null,
  share:async()=> 'stale',
  usage:async()=>({status:'unavailable'})
}
async function setup(p:Probe = probe) {
  const host = mockHost({results})
  const worker = await mountWorker({default:activateWith(p)}, {host})
  return {host,worker}
}
test('lists only approved local folders, without terminal metadata',async()=>{
  const {host,worker}=await setup()
  const reply=await worker.request('cage.list') as Summary
  assert.equal(reply.code,'ok')
  assert.deepEqual(reply.items.map(x=>x.id),['one'])
  assert.equal(reply.focus?.name,'Hidden')
  assert.equal(JSON.stringify(reply).includes('PRIVATE'),false)
  assert.equal(host.callsOf('workspace.open').length,0)
  assert.deepEqual(worker.refusals,[])
  await worker.deactivate()
})
test('checks a fresh host id and opens only on a distinct user action',async()=>{
  const {host,worker}=await setup()
  assert.deepEqual(await worker.request('cage.project',{id:'one',action:'check'}),{code:'ok',opened:false})
  assert.equal(host.callsOf('workspace.open').length,0)
  assert.deepEqual(await worker.request('cage.project',{id:'one',action:'open'}),{code:'ok',opened:true})
  assert.equal(host.callsOf('workspace.open').length,1)
  assert.deepEqual(host.calls.find(x=>x.method==='workspace.open')?.params,{workspaceId:'one'})
  assert.deepEqual(worker.refusals,[])
  await worker.deactivate()
})
test('rejects foreign ids, paths, remote sessions and a revoked share without probing them',async()=>{
  let checks=0
  const {worker,host}=await setup({...probe,check:async()=>{checks++;return 'ok'}})
  for(const id of ['two','remote','/project/Docs','$(touch x)','']) {
    const answer=await worker.request('cage.project',{id,action:'open'})
    assert.equal(answer.opened,false)
  }
  assert.equal(checks,0)
  assert.equal(host.callsOf('workspace.open').length,0)
  await worker.deactivate()
})
test('revalidates between listing and click, and when the mount check fails',async()=>{
  let available=true
  const {worker,host}=await setup({...probe,
    list:async()=>({code:'ok',paths:available?['/project/Docs']:[],partial:false}),
    check:async()=> 'mount'
  })
  assert.equal((await worker.request('cage.list')).items.length,1)
  available=false
  assert.deepEqual(await worker.request('cage.project',{id:'one',action:'open'}),{code:'stale',opened:false})
  available=true
  assert.deepEqual(await worker.request('cage.project',{id:'one',action:'open'}),{code:'mount',opened:false})
  assert.deepEqual(host.callsOf('workspace.open'),[])
  await worker.deactivate()
})
test('does not expose raw process errors',async()=>{
  const {worker}=await setup({...probe,list:async()=>{throw Error('PRIVATE')}})
  const result=await worker.request('cage.list')
  assert.equal(result.code,'unavailable')
  assert.equal(JSON.stringify(result).includes('PRIVATE'),false)
  await worker.deactivate()
})

test('a moved workspace is never opened using an old mount check',async()=>{
  const host=mockHost({results})
  const worker=await mountWorker({default:activateWith({...probe,check:async()=>{
    host.respond('workspace.list',{workspaces:[{...folder,path:'/project/other'}],truncated:false})
    return 'ok'
  }})},{host})
  const response=await worker.request('cage.project',{id:'one',action:'open'})
  assert.deepEqual(response,{code:'stale',opened:false})
  assert.equal(host.callsOf('workspace.open').length,0)
  await worker.deactivate()
})

const offer={state:'ready' as const,mode:'files' as const,path:privateRow.path,stamp:'1'.repeat(64)}
const panelCaller={panel:'claude-cage'}
const click={id:privateRow.id,stamp:offer.stamp}
test('one deliberate click shares only the reviewed active directory and never opens a chat',async()=>{
  const grants: string[]=[]
  const {worker,host}=await setup({...probe,preview:async()=>offer,
    share:async (path,id,stamp)=>{grants.push([path,id,stamp].join(':'));return 'ok'}})
  const summary=await worker.request('cage.list',undefined,panelCaller)
  assert.deepEqual(summary.offer,offer)
  assert.deepEqual(grants,[])
  const r=await worker.request('cage.share',click,panelCaller)
  assert.equal(r.code,'ok')
  assert.deepEqual(grants,['/project/unshared:two:'+offer.stamp])
  assert.equal(host.callsOf('workspace.open').length,0)
  assert.deepEqual(worker.refusals,[])
  await worker.deactivate()
})

test('no grant for an injected path, stale preview, wrong panel, moved focus, remote or ambiguous id',async()=>{
  for(const scenario of ['path','caller','scope','new-focus','moved','remote','duplicate','no-focus','partial','already','unseen']) {
    let grants=0,changed=false
    const {worker,host}=await setup({...probe,preview:async()=>changed?{...offer,stamp:'2'.repeat(64)}:offer,
      share:async()=>{grants++;return 'ok'}})
    if(scenario!=='unseen') await worker.request('cage.list',undefined,panelCaller)
    if(scenario==='scope') changed=true
    if(scenario==='new-focus') host.respond('workspace.readContext',{...active,workspaceId:'one'})
    if(scenario==='no-focus') host.respond('workspace.readContext',null)
    const row={...privateRow}
    if(scenario==='moved') row.path='/elsewhere'
    if(scenario==='already') row.path=folder.path
    if(scenario==='remote') row.hostId='ssh:host'
    host.respond('workspace.list',{workspaces:scenario==='duplicate'?[row,row]:[row],truncated:scenario==='partial'})
    const input=scenario==='path'?{...click,path:'/other'}:click
    const reply=await worker.request('cage.share',input,scenario==='caller'?{panel:'different'}:panelCaller)
    assert.notEqual(reply.code,'ok')
    assert.equal(grants,0)
    await worker.deactivate()
  }
})

test('simultaneous clicks and a lost receipt never retry a grant',async()=>{
  let grants=0
  const {worker}=await setup({...probe,preview:async()=>offer,
    share:async()=>{grants++;throw Error('PRIVATE')}})
  await worker.request('cage.list',undefined,panelCaller)
  const submit=()=>worker.request('cage.share',click,panelCaller)
  const rows=await Promise.all([submit(),submit()])
  assert.ok(rows.some(r=>r.code==='unknown'))
  assert.equal(JSON.stringify(rows).includes('PRIVATE'),false)
  assert.notEqual((await submit()).code,'ok')
  assert.equal(grants,1)
  await worker.deactivate()
})

test('usage reads local cache on activation and updates both surfaces on explicit refresh',async()=>{
  const calls:boolean[]=[]
  const time=Math.floor(Date.now()/1000)
  const {worker,host}=await setup({...probe,usage:async(refresh)=>{
    calls.push(refresh)
    return {status:'current',fiveHour:{used:refresh?100:20,reset:time+3600,observed:time},
      sevenDay:{used:64,reset:time+86400,observed:time}}
  }})
  assert.equal(calls.includes(true),false)
  await worker.command('refreshUsage')
  assert.equal(calls.filter(x=>x).length,1)
  const status=host.callsOf('statusBar.update').at(-1) as {text:string,tone:string,tooltip:string}
  assert.ok(status?.text?.includes('100%'))
  assert.ok(status?.text?.includes('64%'))
  assert.equal(status?.tone,'warning')
  assert.ok(status?.tooltip?.includes('重置'))
  assert.ok(worker.posts.some(p=>p.event==='cage.usageChanged'))
  await worker.deactivate()
})

test('a newly shared worktree is recognized before the Orca inventory catches up',async()=>{
  let grants=0
  const {worker}=await setup({...probe,preview:async()=>({...offer,state:'shared'}),
    share:async()=>{grants++;return 'ok'}})
  const summary=await worker.request('cage.list',undefined,panelCaller)
  assert.equal(summary.offer,undefined)
  assert.ok(summary.items.some(x=>x.id===privateRow.id && x.path===privateRow.path))
  assert.notEqual((await worker.request('cage.share',click,panelCaller)).code,'ok')
  assert.equal(grants,0)
  await worker.deactivate()
})

test('a grant made elsewhere after preview is never resubmitted',async()=>{
  let shared=false,grants=0
  const {worker}=await setup({...probe,preview:async()=>shared?{...offer,state:'shared'}:offer,
    share:async()=>{grants++;return 'ok'}})
  await worker.request('cage.list',undefined,panelCaller)
  shared=true
  assert.notEqual((await worker.request('cage.share',click,panelCaller)).code,'ok')
  assert.equal(grants,0)
  await worker.deactivate()
})

test('a quota refresh does not hold the project list or trigger duplicate lookups',async()=>{
  let release!:()=>void,started!:()=>void,queries=0
  const gate=new Promise<void>(resolve=>{release=resolve})
  const running=new Promise<void>(resolve=>{started=resolve})
  const time=Math.floor(Date.now()/1000)
  const {worker}=await setup({...probe,usage:async requested=>{
    if(requested){queries++;started();await gate}
    return {status:'current',fiveHour:{used:requested?75:12,observed:time,reset:time+600}}
  }})
  const two=[worker.command('refreshUsage'),worker.request('cage.usage',undefined,panelCaller)]
  await running
  const temp=await Promise.race([worker.request('cage.list',undefined,panelCaller),
    new Promise<undefined>(r=>setTimeout(()=>r(undefined),250))])
  release()
  await Promise.all(two)
  assert.equal(temp?.usage?.fiveHour?.used,12)
  assert.equal(queries,1)
  assert.equal((await worker.request('cage.list',undefined,panelCaller)).usage?.fiveHour?.used,75)
  await worker.deactivate()
})
