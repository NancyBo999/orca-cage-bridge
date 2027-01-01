import {assert, test} from 'orca/testing'
import {parseProjects, classify} from './local.mjs'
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
