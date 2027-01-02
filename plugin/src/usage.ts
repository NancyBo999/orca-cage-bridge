import type {QuotaWindow,Usage} from './protocol'

export function timestamp(seconds:number) {
  const d=new Date(seconds*1000)
  const pad=(n:number)=>String(n).padStart(2,'0')
  return (d.getMonth()+1)+'月'+d.getDate()+'日 '+pad(d.getHours())+':'+pad(d.getMinutes())
}

export function percent(win:QuotaWindow) {
  return String(win.used)+'%'
}

export function observedAt(report:Usage) {
  const a=report.fiveHour?.observed,b=report.sevenDay?.observed
  return a && b ? Math.min(a,b) : a ?? b
}

export function usageLabel(report:Usage) {
  const rows=[['5 小时',report.fiveHour],['一周',report.sevenDay]] as const
  const cached=report.status==='cached'
  const exhausted=rows.some(([,w])=>w && w.used>=100)
  const details=rows.map(([name,w])=>name+(w?'已用 '+percent(w)+'，'+timestamp(w.reset)+' 重置':'暂无读数'))
  const available=observedAt(report)
  const text=available ? 'Claude '+(cached?'缓存 ':'已用 ')+
    [report.fiveHour?percent(report.fiveHour)+' 5h':'',report.sevenDay?percent(report.sevenDay)+' 周':''].filter(Boolean).join(' · ') :
    'Claude 待刷新'
  const tooltip=['Claude · Cage 默认账号',...details,
    available?(cached?'缓存于 ':'更新于 ')+timestamp(available):'在 Cage 中确认默认账号已登录。',
    '点击查询最新用量，不发送聊天消息。'].join('\n')
  return {id:'claude-usage',text,tooltip,tone:exhausted?'warning' as const:'neutral' as const}
}
