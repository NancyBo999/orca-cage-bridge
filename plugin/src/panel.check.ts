import {defineCheck} from 'orca/testing'
import type {Summary,Usage} from './protocol'
const time=1700000000
const usage:Usage={
  status:'current',
  fiveHour:{used:100,observed:time,reset:time+10800},
  sevenDay:{used:64,observed:time,reset:time+21600}
}
const state:Summary={
  code:'ok',partial:false,focus:{id:'home',name:'示例工作区'},usage,
  items:[{id:'example',name:'DemoProject',path:'/work/DemoProject'},
         {id:'docs',name:'文档',path:'/work/docs'}]
}
const offer={
  path:'/Users/example/orca/workspaces/Demo/feature-docs',
  state:'ready' as const,mode:'files' as const,stamp:'1'.repeat(64)
}
export default defineCheck({
  connected:{requests:{'cage.list':()=>({...state,offer})}},
  shared:{requests:{'cage.list':()=>({...state,focus:{id:'example',name:'DemoProject'}})}},
  noFolders:{requests:{'cage.list':()=>({...state,offer:{...offer,mode:'normal' as const},items:[]})}},
  cached:{requests:{'cage.list':()=>({...state,offer,usage:{status:'cached' as const,sevenDay:usage.sevenDay}})},theme:'dark'},
  offline:{requests:{'cage.list':()=>({...state,code:'offline',items:[]})},theme:'dark'}
})
