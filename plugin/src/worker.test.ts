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
  check:async()=> 'ok'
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
  const {worker,host}=await setup({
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
