import {assert, mockHost, mount, test} from 'orca/testing'
import type {Summary} from './protocol'
import * as panel from './panel'
const project={id:'p',name:'DemoProject',path:'/work/DemoProject'}
const example:Summary={code:'ok',items:[project],focus:{id:'other',name:'UnsharedExample'},partial:false}
test('shows a shared choice and explains the current unshared directory',async()=>{
  const actions: string[]=[]
  const host=mockHost({requests:{
    'cage.list':()=>example,
    'cage.project':({id,action})=>{actions.push(action+' '+id);return {code:'ok',opened:action==='open'}}
  }})
  const v=await mount(panel,{host})
  assert.ok(v.find({text:'DemoProject'}))
  assert.ok(v.find({text:'未匹配'}))
  assert.equal(v.find({text:'共享此目录'}),null)
  await v.press({text:'检查'})
  assert.ok(v.find({text:'检查通过'}))
  await v.press({text:'打开'})
  assert.deepEqual(actions,['check p','open p'])
  assert.deepEqual(v.errors,[])
  assert.deepEqual(v.refusals,[])
  await v.unmount()
})
test('refresh clears a stale result and never opens a project on startup',async()=>{
  let ready=true
  const host=mockHost({requests:{'cage.list':()=>ready?example:{...example,items:[],code:'offline'}}})
  const v=await mount(panel,{host})
  assert.ok(v.find({text:'DemoProject'}))
  ready=false
  await v.press({text:'刷新'})
  assert.equal(v.find({text:'DemoProject'}),null)
  assert.equal(v.find({text:'打开'}),null)
  assert.ok(v.find({text:'Cage 未就绪'}))
  assert.deepEqual(v.errors,[])
  await v.unmount()
})

test('focusing an already shared workspace changes the panel without launching a task',async()=>{
  let focused=example
  const host=mockHost({requests:{'cage.list':()=>focused}})
  const v=await mount(panel,{host})
  focused={...example,focus:{id:'p',name:project.name}}
  await v.emit('workspace.changed',{context:{workspaceId:'p',displayName:'DemoProject',branch:'main',terminals:[]}})
  assert.ok(v.find({text:'已共享'}))
  assert.ok(v.find({text:project.path}))
  assert.equal(v.find({text:'打开'}),null)
  assert.equal(v.find({text:'未共享'}),null)
  assert.deepEqual(v.errors,[])
  await v.unmount()
})

test('one folder gets one row; the chosen alias controls which workspace opens',async()=>{
  const actions:string[]=[]
  const host=mockHost({requests:{
    'cage.list':()=>({...example,items:[{...project,name:'topic-branch'},{...project,id:'alternative',name:'Docs'}]}),
    'cage.project':({id})=>{actions.push(id);return {code:'ok',opened:true}}
  }})
  const v=await mount(panel,{host})
  assert.equal(v.findAll({text:'打开'}).length,1)
  assert.ok(v.find({text:'DemoProject'}))
  await v.select({testId:'pick-/work/DemoProject'},'alternative')
  await v.press({text:'打开'})
  assert.deepEqual(actions,['alternative'])
  assert.deepEqual(v.errors,[])
  await v.unmount()
})

const preview={path:'/Users/example/orca/workspaces/Demo/feature-docs',state:'ready' as const,
  mode:'files' as const,stamp:'1'.repeat(64)}
const withOffer={...example,offer:preview}
test('one click shares the visible root and updates the current card and list',async()=>{
  let submitted=false
  const inputs:unknown[]=[]
  const host=mockHost({requests:{
    'cage.list':()=>submitted?{...example,items:[project,{id:'other',name:'Docs',path:preview.path}]}:withOffer,
    'cage.share':input=>{inputs.push(input);submitted=true;return {code:'ok'}}
  }})
  const v=await mount(panel,{host})
  assert.ok(v.find({text:preview.path}))
  assert.ok(v.find({text:'共享此目录'}))
  assert.deepEqual(inputs,[])
  await v.press({text:'共享此目录'})
  assert.deepEqual(inputs,[{id:'other',stamp:preview.stamp}])
  assert.ok(v.find({text:'已共享'}))
  assert.equal(v.find({text:'共享此目录'}),null)
  assert.deepEqual(v.errors,[])
  await v.unmount()
})
test('an unconfirmed grant cannot show success or invite another click before refresh',async()=>{
  const host=mockHost({requests:{'cage.list':()=>withOffer,'cage.share':()=>({code:'unknown'})}})
  const v=await mount(panel,{host})
  await v.press({text:'共享此目录'})
  assert.ok(v.find({text:'共享结果待核对'}))
  assert.equal(v.find({text:'已共享'}),null)
  assert.equal(v.find({text:'共享此目录'}),null)
  await v.press({text:'刷新'})
  assert.ok(v.find({text:'共享此目录'}))
  await v.unmount()
})
test('usage refresh changes the quota card without sharing or opening a project',async()=>{
  let clicks=0
  const quota={status:'current' as const,fiveHour:{used:100,reset:1700010800,observed:1700000000},
    sevenDay:{used:64,reset:1700021600,observed:1700000000}}
  const host=mockHost({requests:{'cage.list':()=>({...example,usage:quota}),
    'cage.usage':()=>{clicks++;return {...quota,fiveHour:{...quota.fiveHour,used:0}}}}})
  const v=await mount(panel,{host})
  assert.ok(v.find({text:'100%'}))
  assert.ok(v.find({text:'64%'}))
  await v.press({text:'刷新用量'})
  assert.ok(v.find({text:'0%'}))
  assert.equal(clicks,1)
  assert.deepEqual(v.errors,[])
  await v.unmount()
})
