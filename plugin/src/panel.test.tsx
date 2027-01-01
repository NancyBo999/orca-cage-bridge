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
  assert.ok(v.find({text:'未共享'}))
  assert.ok(v.find({text:'可切换到 Claude 纯聊天。要操作文件，请先在 Cage 中共享项目。'}))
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
  const host=mockHost({requests:{'cage.list':()=>example}})
  const v=await mount(panel,{host})
  await v.emit('workspace.changed',{context:{workspaceId:'p',displayName:'DemoProject',branch:'main',terminals:[]}})
  assert.ok(v.find({text:'已共享'}))
  assert.ok(v.find({text:'在输入框的模型菜单选择 Claude，即可继续聊天。'}))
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
