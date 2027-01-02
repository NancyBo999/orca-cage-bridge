import {
  atom, Badge, Button, Card, Heading, on, plugin, read, Row,
  Progress, Select, Separator, set, Spinner, Stack, Text, type PanelContext
} from 'orca'
import type { Action, Code, Item, Receipt, Summary, Usage, QuotaWindow } from './protocol'
import { observedAt, percent, timestamp } from './usage'

const overview = atom<Summary | null>(null)
const working = atom<Action | 'list' | 'share' | null>(null)
const shareError = atom<Exclude<Code,'ok'> | null>(null)
const quota = atom<Usage>({status:'unavailable'})
const querying = atom(false)
const changed = atom(false)
const result = atom<(Receipt & {id:string}) | null>(null)
const choices = atom<Record<string,string>>({})
const messages: Record<Exclude<Code,'ok'>, [string,string]> = {
  offline:['Cage 未就绪','请打开 Cage，确认虚拟机正在运行、网络检查已通过。'],
  missing:['找不到桥接程序','请检查本机 ~/.local/bin/orca-cage-claude 是否已正确安装。'],
  account:['账号未就绪','在 Cage 内确认默认 Claude 账号已登录，然后重新检查。'],
  mount:['挂载未通过','请检查 Cage 的共享路径、账号与 Git 工作树，再刷新列表。'],
  stale:['目录已变化','请刷新列表，重新核对当前项目的路径。'],
  unknown:['共享结果待核对','请先刷新列表或在 Cage 中查看目录，避免重复提交。'],
  unavailable:['暂时无法检查','请确认本机 Orca 和 Cage 都已打开，然后重试。']
}

async function load() {
  set(changed,false)
  const next=await plugin.request('cage.list',undefined,{timeoutMs:45000})
  if(read(changed)) return
  set(overview,next)
  if(next.usage) set(quota,next.usage)
}

async function finish() {
  set(working,null)
  if(read(changed)) await refresh()
}

async function refresh() {
  if (read(working)) return
  set(working,'list')
  set(result,null)
  set(shareError,null)
  try {
    await load()
  } catch {
    set(overview,{code:'unavailable',items:[],focus:null,partial:false})
  } finally {
    await finish()
  }
}

async function share() {
  const current=read(overview)
  if(read(working) || !current?.focus || !current.offer || read(shareError)) return
  const {focus,offer}=current
  set(working,'share')
  set(result,null)
  try {
    const reply=await plugin.request('cage.share',{id:focus.id,stamp:offer.stamp},{timeoutMs:75000})
    if(read(changed)) return
    if(reply.code!=='ok') {
      set(shareError,reply.code)
      return
    }
    await load()
    if(!read(changed) && !read(overview)?.items.some(x=>x.id===focus.id && x.path===offer.path)) {
      set(shareError,'unknown')
    }
  } catch {
    if(!read(changed)) set(shareError,'unknown')
  } finally {
    await finish()
  }
}

async function refreshUsage() {
  if(read(querying)) return
  set(querying,true)
  try {
    set(quota,await plugin.request('cage.usage',undefined,{timeoutMs:60000}))
  } catch {
    set(quota,{status:'unavailable'})
  } finally {
    set(querying,false)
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
    await finish()
  }
}

export function setup(ctx:PanelContext) {
  ctx.subscriptions.push(plugin.on('cage.usageChanged',value=>set(quota,value)))
  ctx.subscriptions.push(on('workspace.changed',({context})=>{
    const last=read(overview)
    const focus=context ? {id:context.workspaceId ?? '',name:context.displayName} : null
    if (last && focus?.id===last.focus?.id) {
      set(overview,{...last,focus})
      return
    }
    set(changed,true)
    set(choices,{})
    set(shareError,null)
    set(result,null)
    // Withdraw the previous offer immediately, even during a slow refresh.
    if(last) set(overview,{...last,focus,offer:undefined})
    if(!read(working)) void refresh()
  }))
  void refresh()
}

function windowRow(name:string,win?:QuotaWindow) {
  return <Stack gap="xs">
    <Row align="center" justify="between" wrap>
      <Text size="sm">{name}</Text>
      <Text weight="semibold" tone={win && win.used>=100?'warning':'neutral'}>{win?percent(win):'暂无读数'}</Text>
    </Row>
    {win?<Progress label={name+'已用'} labelHidden value={win.used}/>:null}
    {win?<Text muted size="xs">{timestamp(win.reset)+' 重置'}</Text>:null}
  </Stack>
}

function usageCard(report:Usage) {
  const when=observedAt(report)
  return <Card><Stack gap="sm">
    <Row align="center" justify="between" wrap>
      <Text weight="semibold">Claude 用量</Text>
      <Button icon="refresh" size="sm" variant="ghost" disabled={read(querying)}
        onPress={refreshUsage}>{read(querying)?'查询中…':'刷新用量'}</Button>
    </Row>
    {when?<Stack gap="sm">
      <Text muted size="xs">{'默认账号 · '+(report.status==='cached'?'缓存于 ':'更新于 ')+timestamp(when)}</Text>
      {windowRow('5 小时已用',report.fiveHour)}
      {windowRow('7 天已用',report.sevenDay)}
    </Stack>:<Text muted size="sm">暂无可用读数。请确认 Cage 默认账号已登录，再刷新用量。</Text>}
  </Stack></Card>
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
  const {items,focus,code,partial,offer}=summary
  const problem=read(shareError)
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
            <Text size="sm" muted>当前项目</Text>
            {focus ? <Badge tone={current?'success':'warning'}>
              {current?'已共享':problem?'待核对':offer?'未共享':'未匹配'}
            </Badge> : null}
          </Row>
          <Text weight="semibold" truncate>{focus?.name || '未选择工作区'}</Text>
          {(current || offer) ? <Text size="xs" muted>{(current || offer)?.path}</Text> : null}
          {problem ? warning(problem) : current ?
            <Text size="sm" muted>Claude 可使用此目录。若原聊天仍为纯聊天，发送「使用当前项目」。</Text>
            : focus && offer ? <Stack gap="sm">
              <Text size="sm" muted>{offer.mode==='files'
                ? '仅共享此目录及隐藏文件。Git 历史和命令行留在 Mac。'
                : '共享此目录及隐藏文件。Claude 可按权限编辑文件、运行命令。'}</Text>
              <Button icon="folder" variant="solid" tone="accent" disabled={locked}
                tooltip={'持续共享给 Cage，可在 Cage 撤销。'+offer.path}
                onPress={share}>{job==='share'?'正在共享…':'共享此目录'}</Button>
              <Text size="xs" muted>点击后持续共享给 Cage，可随时在 Cage 撤销。</Text>
            </Stack> :
            <Text size="sm" muted>{!focus?'先选择一个本机工作区。'
              :partial?'项目列表不完整，请刷新后重试。'
              :'未能核实可共享的本机目录，请打开具体项目后刷新。'}</Text>}
        </Stack>
      </Card>
      {usageCard(read(quota))}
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
        const testing = job && typeof job!=='string' && job.id===item.id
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
      <Text size="xs" muted>检查和刷新用量不发送模型消息。</Text>
    </Stack>}
  </Stack>
}
