import {UpdatePanel,type UpdateAPI} from './UpdatePanel'
import {TunnelPanel,type TunnelAPI} from './TunnelPanel'
import {useEffect,useState} from 'react'
import {createRoot} from 'react-dom/client'
import {Network,RefreshCw,Settings,Waypoints,SlidersHorizontal} from 'lucide-react'
import {Button} from './components/ui/button'
import './style.css'
type Adapter={Name:string;IP:string;MTU:number}
declare global { interface Window {go?:{main:{App:TunnelAPI & UpdateAPI & {Interfaces():Promise<Adapter[]>}}}} }
function App(){
 const [page,navigate]=useState('home')
 const settings=page==='settings'
 const pages=[{id:'home',icon:Waypoints,label:'网络概览'},{id:'manage',icon:SlidersHorizontal,label:'网络管理'},{id:'settings',icon:Settings,label:'设置'}]
 useEffect(()=>{window.scrollTo(0,0)},[page])
 const [rows,setRows]=useState<Adapter[]>([])
 const [status,setStatus]=useState('')
 const [busy,setBusy]=useState(false)
 async function refresh(){
   setBusy(true)
   try{
    if(!window.go)throw new Error('请在 NetDock 桌面端读取网卡')
    const data=await window.go.main.App.Interfaces()
    setRows(data)
    setStatus(data.length?'更新于 '+new Date().toLocaleTimeString():'没有已启用的非回环 IPv4 地址')
   }catch(e){setRows([]);setStatus(String(e))}
   finally{setBusy(false)}
 }
 useEffect(()=>{if(settings)void refresh()},[settings])
 return <div className="shell">
 <aside className="sidebar"><div className="brand"><Network size={23}/><strong>NodeWeave</strong></div>
 <nav aria-label="主导航">{pages.map(({id,icon:Icon,label})=><button key={id} title={label} aria-label={label} aria-current={page===id?'page':undefined} onClick={()=>navigate(id)}><Icon size={19}/><span>{label}</span></button>)}</nav></aside>
 <main className="w-full min-w-0 max-w-5xl mx-auto p-5">
 <h1 className="text-xl font-semibold">{pages.find(p=>p.id===page)?.label}</h1>
 <UpdatePanel settings={settings}/>
 <TunnelPanel settings={settings} managing={page==='manage'} openSettings={()=>navigate('settings')}/>
 {settings&&<>
 <div className="flex items-center gap-4 mt-8 mb-4"><h2 className="text-lg font-semibold">本机网卡 · IPv4</h2><small role="status" className="ml-auto text-slate-600">{busy?'读取中…':status}</small>
 <Button disabled={busy} onClick={refresh}><RefreshCw className={busy?'animate-spin':''} size={15}/>刷新</Button></div>
 <div className="rounded-xl bg-white border border-slate-200 overflow-auto"><table className="w-full text-left text-sm"><thead className="text-slate-500 bg-slate-50"><tr>{['网络适配器','本地地址','MTU'].map(x=><th className="px-5 py-3" key={x}>{x}</th>)}</tr></thead>
 <tbody>{rows.map(r=><tr key={r.Name+r.IP} className="border-t border-slate-100"><td className="p-5">{r.Name}</td><td className="px-5 font-mono">{r.IP}</td><td className="px-5">{r.MTU}</td></tr>)}</tbody></table></div></>}</main></div>
}
createRoot(document.getElementById('root')!).render(<App/>)


