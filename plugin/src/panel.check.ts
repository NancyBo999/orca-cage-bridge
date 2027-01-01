import {defineCheck} from 'orca/testing'
import type { Summary } from './protocol'
const state:Summary={
  code:'ok',partial:false,focus:{id:'home',name:'本地工作区'},
  items:[{id:'example',name:'DemoProject',path:'/work/DemoProject'},
         {id:'docs',name:'文档',path:'/work/docs'}]
}
export default defineCheck({
  connected:{requests:{'cage.list':()=>state}},
  shared:{requests:{'cage.list':()=>({...state,focus:{id:'example',name:'DemoProject'}})}},
  noFolders:{requests:{'cage.list':()=>({...state,items:[]})}},
  offline:{requests:{'cage.list':()=>({...state,code:'offline',items:[]})},theme:'dark'}
})
