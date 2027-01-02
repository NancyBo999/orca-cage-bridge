import {assert, test} from 'orca/testing'
import {parseProjects, classify, parsePreview, parseUsage} from './local.mjs'
test('reads only quoted absolute path rows from the installed bridge',()=>{
  const out=['本机 Orca 与 Cage 共同可见的工作目录（2 个）','  "/tmp/含 空格"','  "/test/dir"','  "relative"','  "../fake"','  "/bad\\nline"','log PRIVATE','  "broken'].join('\n')
  assert.deepEqual(parseProjects(out).paths,['/tmp/含 空格','/test/dir'])
  assert.equal(parseProjects('bad protocol').code,'unavailable')
  assert.equal(parseProjects('本机 Orca 与 Cage 共同可见的工作目录（0 个）').code,'ok')
})
test('classifies faults without copying subprocess output',()=>{
  assert.equal(classify(69,'PRIVATE'),'offline')
  assert.equal(classify(77,'[Orca → Cage] Cage 的默认 Claude 账号未就绪'),'account')
  assert.equal(classify(77,'PRIVATE'),'mount')
  assert.equal(classify(78,''),'missing')
  assert.equal(classify(1,'PRIVATE'),'unavailable')
})

test('the panel cannot be made to display an unrelated path or raw account details',()=>{
  const path='/project/中文 空格'
  const offer={path,state:'ready' as const,mode:'files' as const,stamp:'4'.repeat(64)}
  assert.deepEqual(parsePreview(JSON.stringify({...offer,other:'PRIVATE'}),path),offer)
  for(const change of [{path:'/other'},{state:'unknown'},{mode:'unsafe'},{stamp:'no'}]){
    assert.equal(parsePreview(JSON.stringify({...offer,...change}),path),null)
  }
  const now=Math.floor(Date.now()/1000)
  const win={used:0,observed:now,reset:now+600}
  const data={status:'current',fiveHour:win,sevenDay:{...win,used:101},account:'PRIVATE'}
  const parsed=parseUsage(JSON.stringify(data))
  assert.deepEqual(parsed.fiveHour,win)
  assert.equal(parsed.sevenDay,undefined)
  assert.ok(!JSON.stringify(parsed).includes('PRIVATE'))
  for(const change of [{used:null},{used:'0'},{reset:now-1},{observed:now+600}]) {
    assert.equal(parseUsage(JSON.stringify({...data,fiveHour:{...win,...change}})).status,'unavailable')
  }
})
