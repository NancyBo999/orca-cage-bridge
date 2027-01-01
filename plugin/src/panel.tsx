import {
  atom, Badge, Button, Card, Heading, on, plugin, read, Row,
  Select, Separator, set, Spinner, Stack, Text, type PanelContext
} from 'orca'
import type { Action, Code, Item, Receipt, Summary } from './protocol'

const overview = atom<Summary | null>(null)
const working = atom<Action | 'list' | null>(null)
const result = atom<(Receipt & {id:string}) | null>(null)
const choices = atom<Record<string,string>>({})
const messages: Record<Exclude<Code,'ok'>, [string,string]> = {
  offline:['Cage 未就绪','请打开 Cage，确认虚拟机正在运行、网络检查已通过。'],
  missing:['找不到桥接程序','请检查本机 ~/.local/bin/orca-cage-claude 是否已正确安装。'],
  account:['账号未就绪','在 Cage 内确认默认 Claude 账号已登录，然后重新检查。'],
  mount:['挂载未通过','请检查 Cage 的共享路径、账号与 Git 工作树，再刷新列表。'],
  stale:['目录已变化','请刷新共享列表，确认项目仍在本机。'],
  unavailable:['暂时无法检查','请确认本机 Orca 和 Cage 都已打开，然后重试。']
}

async function refresh() {
  if (read(working)) return
  set(working,'list')
  set(result,null)
  try {
    set(overview,await plugin.request('cage.list'))
  } catch {
    set(overview,{code:'unavailable',items:[],focus:null,partial:false})
  } finally {
    set(working,null)
  }
}

async function act(input:Action) {
  if (read(working)) return
  set(working,input)
  set(result,null)
  try {
    const reply = await plugin.request('cage.project',input,{timeoutMs:45000})
    set(result,{id:input.id,...reply})
  } catch {
    set(result,{id:input.id,code:'unavailable',opened:false})
  } finally {
    set(working,null)
  }
}

export function setup(ctx:PanelContext) {
  ctx.subscriptions.push(on('workspace.changed',({context})=>{
    const last=read(overview)
    if (!last) return
    const focus=context ? {id:context.workspaceId ?? '',name:context.displayName} : null
    if (focus?.id !== last.focus?.id) set(choices,{})
    set(overview,{...last,focus})
  }))
  void refresh()
}

function warning(code: Exclude<Code,'ok'>) {
  const [title,detail]=messages[code]
  return <Stack gap="xs">
    <Text weight="semibold" tone="warning">{title}</Text>
    <Text size="sm" muted>{detail}</Text>
  </Stack>
}

export default function Panel() {
  const summary=read(overview)
  const job=read(working)
  const receipt=read(result)
  if (!summary) return <Spinner label="正在读取本机共享目录" />
  const {items,focus,code,partial}=summary
  const current=focus && items.find(x=>x.id===focus.id)
  const locked=job!==null
  const folders=new Map<string,Item[]>()
  for(const entry of items) {
    const list=folders.get(entry.path)
    if(list) list.push(entry)
    else folders.set(entry.path,[entry])
  }
  const picks=read(choices)
  return <Stack gap="md">
    <Row align="center" justify="between">
      {code==='ok' ? <Badge tone="success">Cage 在线</Badge> : <Heading level={2}>Cage 连接</Heading>}
      <Button icon="refresh" size="sm" variant="ghost" disabled={locked} onPress={refresh}>{job==='list'?'刷新中':'刷新'}</Button>
    </Row>
    {code!=='ok' ? <Card>{warning(code)}</Card> : <Stack gap="md">
      <Card>
        <Stack gap="sm">
          <Row justify="between" align="center">
            <Text size="sm" muted>当前</Text>
            {focus ? <Badge tone={current?'success':'warning'}>{current?'已共享':partial?'未匹配':'未共享'}</Badge> : null}
          </Row>
          <Text weight="semibold" truncate>{focus?.name || '未选择工作区'}</Text>
          <Text size="sm" muted>{!focus?'先选择一个本机工作区。'
            : current?'在输入框的模型菜单选择 Claude，即可继续聊天。'
            : partial?'列表不完整，请在项目下运行桥接的 --doctor 检查。'
            : '可切换到 Claude 纯聊天。要操作文件，请先在 Cage 中共享项目。'}</Text>
        </Stack>
      </Card>
      <Row justify="between" align="center">
        <Text weight="semibold">共享目录</Text>
        <Badge tone="neutral">{String(folders.size)}</Badge>
      </Row>
      {items.length===0 ? <Text muted>还没有同时在 Orca 和 Cage 中打开的本机项目。</Text> : null}
      {Array.from(folders).map(([path,rows],index)=>{
        const segments=path.split('/').filter(Boolean)
        const folder=segments[segments.length-1]
        const item=rows.find(x=>x.id===picks[path]) ?? rows.find(x=>x.id===focus?.id)
          ?? rows.find(x=>x.name===folder) ?? rows[0]
        const active = item.id===focus?.id
        const testing = job && job!=='list' && job.id===item.id
        const shown = receipt?.id===item.id ? receipt : null
        const displayPath='…/'+segments.slice(-2).join('/')
        return <Stack key={path} gap="sm">
          {index>0 ? <Separator/> : null}
          <Row justify="between" align="center" wrap>
            <Text weight="medium" truncate>{folder}</Text>
            {active ? <Badge tone="accent">当前</Badge> : null}
          </Row>
          {rows.length>1 ?
            <Select key={'pick-'+path} label={folder+' 工作区'} labelHidden
              disabled={locked} value={item.id} options={rows.map(x=>({value:x.id,label:x.name}))}
              onChange={(value)=>set(choices,{...read(choices),[path]:value})}/>
            : <Text size="xs" muted truncate>{item.name===folder ? displayPath : item.name}</Text>}
          <Row gap="xs" align="center" wrap>
            <Button size="sm" icon="check" variant="outline" disabled={locked}
              tooltip={'检查 '+item.path} onPress={()=>act({id:item.id,action:'check'})}>检查</Button>
            {!active ? <Button size="sm" icon="folder" variant="ghost" disabled={locked}
              tooltip={'检查并打开 '+item.name+' · '+item.path} onPress={()=>act({id:item.id,action:'open'})}>打开</Button> : null}
            {testing ? <Spinner label="检查中" /> : null}
            {shown?.code==='ok' ? <Badge tone="success">{shown.opened?'已打开':'检查通过'}</Badge> : null}
          </Row>
          {shown?.code==='ok' ? <Text size="xs" tone="success">虚拟机、网络、账号和目录挂载正常。</Text> : null}
          {shown && shown.code!=='ok' ? warning(shown.code) : null}
        </Stack>
      })}
      {partial ? <Text tone="warning" size="xs">部分工作区未列出。</Text> : null}
      <Separator/>
      <Text size="xs" muted>检查不发送模型消息。请在 Cage 内登录 Claude 和管理共享目录。</Text>
    </Stack>}
  </Stack>
}
