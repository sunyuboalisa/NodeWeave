import {Modal} from './Modal'
import {useState} from 'react'
import {Copy,Globe,Route} from 'lucide-react'
import {Button} from './components/ui/button'
import type {Peer} from './Topology'

type Access={CIDR:string;Protocol:string;Ports:string}
type Offer=Access & {IP:string;Key:string;Mapping?:string}
type Share=Access & {Members:string[]}
type Plan={PausedShares:Share[]|null;PausedRoutes:Offer[]|null;Shares:Share[]|null;Routes:Offer[]|null}
const same=(a:Offer,b:Offer)=>a.CIDR===b.CIDR&&a.IP===b.IP&&a.Key===b.Key&&a.Protocol===b.Protocol&&a.Ports===b.Ports
function covers(a:Offer,b:Offer){
 if(!same({...a,CIDR:b.CIDR},b))return false
 const [ip,n]=a.CIDR.split('/'),[dest,m]=b.CIDR.split('/')
 const prefix=(v:string)=>v.split('.').reduce((x,y)=>x*256+Number(y),0) >>> (32-Number(n))
 return Number(n)<=Number(m)&&prefix(ip)===prefix(dest)
}
export const access=(r:Access)=>(r.Protocol==='both'?'TCP/UDP':r.Protocol.toUpperCase())+' · '+(r.Ports==='*'?'全部端口':r.Ports)

export type Features={
 Domains?:Record<string,string>
 DNS?:Record<string,string>
 Routing?:boolean
 Plan?:Plan
 ActiveRoutes?:Offer[]|null
 Hosts?:string[]|null
 RouteWarning?:string
 Offers?:Offer[]|null
}
export type RouteAPI={
 SetDomain(id:number,ip:string,label:string,previous:string):Promise<void>
 SaveRoutes(id:number,plan:Plan):Promise<void>
}
type Props={owner:boolean;state:Features & {Peers:Peer[]|null;LocalIP:string};id:number;api:RouteAPI;busy:boolean;run:(fn:()=>Promise<void>)=>void}

export function NetworkServices({state,id,api,busy,run,owner}:Props){
 const [edit,setEdit]=useState<{ip:string;old:string;value:string}>()
 const saveDomain=(value:string)=>run(async()=>{
   if(!edit)return
   await api.SetDomain(id,edit.ip,value,edit.old)
   setEdit(undefined)
 })

 const [copied,copy]=useState('')
 const {DNS,Routing,LocalIP}=state

 return <div className="my-3 text-sm">
 {DNS&&<details className="mb-3">
 <summary className="cursor-pointer text-blue-700"><Globe size={17}/>虚拟 DNS <small>{DNS[LocalIP]}</small></summary>
 <p className="my-2 text-xs text-slate-500">{owner?'你可管理本网络内所有设备的域名。':'仅可修改本机域名。'}自定义域名不影响昵称。</p>
 {Object.entries(DNS).map(([ip,name])=><div key={ip} className="flex items-center flex-wrap gap-3 mt-2">
 <code>{ip}{ip===LocalIP?'（本机）':''}</code>
 <button className="inline-flex gap-2 items-center text-blue-700" title="复制域名" disabled={busy} onClick={()=>run(async()=>{await navigator.clipboard.writeText(name);copy(name)})}>{name}<Copy size={14}/>{copied===name?'已复制':''}</button>
 {state.Domains&&typeof api.SetDomain==="function"&&(owner||ip===LocalIP)&&(edit?.ip===ip?
 <form className="flex w-full gap-2 items-center flex-wrap bg-slate-50 p-2 rounded-md" onSubmit={e=>{e.preventDefault();void saveDomain(edit.value.trim().toLowerCase())}}>
 <label className="flex flex-1 items-center min-w-40"><input autoFocus aria-label="域名前缀" required maxLength={63} placeholder="例如 nas" className="border bg-white rounded-md w-full p-2" value={edit.value} onChange={e=>setEdit({...edit,value:e.target.value})}/>.netdock</label>
 <Button disabled={busy||!edit.value.trim()||edit.value.trim().toLowerCase()===edit.old}>保存</Button>
 <Button type="button" variant="outline" disabled={busy} onClick={()=>setEdit(undefined)}>取消</Button>
 {edit.old&&<button className="text-blue-700" type="button" disabled={busy} onClick={()=>saveDomain('')}>恢复自动</button>}
 </form>:<button className="ml-auto text-blue-700" disabled={busy||!!edit&&!!DNS[edit.ip]} onClick={()=>{const old=state.Domains?.[ip]||'';setEdit({ip,old,value:old})}}>编辑域名</button>)}
 </div>)}
 </details>}

 {Routing&&typeof api.SaveRoutes==='function'&&<Routes api={api} state={state} busy={busy} save={(plan,done,onError)=>run(async()=>{try{await api.SaveRoutes(id,plan);done?.()}catch(e){if(onError)onError(String(e));else throw e}})}/>}
 </div>
}
function Routes({api,state,busy,save}:{api:RouteAPI;state:Props['state'];busy:boolean;save:(p:Plan,done?:()=>void,onError?:(s:string)=>void)=>void}){
 const shares=state.Plan?.Shares??[],routes=state.Plan?.Routes??[],active=state.ActiveRoutes??[]
 const paused=state.Plan?.PausedRoutes??[],held=state.Plan?.PausedShares??[]
 const plan={Shares:shares,Routes:routes,PausedShares:held,PausedRoutes:paused}
 const saved=[...routes,...paused]
 const available=(state.Offers??[]).filter(o=>!saved.some(r=>covers(o,r)))
 const [draft,edit]=useState<Draft>()
 const [confirm,ask]=useState('')
 const member=(k:string)=>{const p=state.Peers?.find(v=>v.Key===k);return p?state.DNS?.[p.IP]||p.IP:k.slice(0,6)+'… 离线'}
 const locked=busy||!!draft||!!confirm
 const inactive=routes.filter(o=>!active.some(a=>same(a,o))).length
 const summary=[active.length&&('已接入 '+active.length),inactive&&('待恢复 '+inactive),available.length&&('可接入 '+available.length),shares.length&&('本机共享 '+shares.length),(held.length+paused.length)&&('已暂停 '+(held.length+paused.length))].filter(Boolean).join(' · ')
 const apply=(patch:Partial<Plan>)=>save({...plan,...patch},()=>{ask('')})
 function remove(key:string,sharing:boolean,patch:Partial<Plan>){
 const label=sharing?'删除':'移除'
 return confirm===key?<div className="route-confirm">
 <span>{sharing?'删除后，获授权成员将无法再通过本机访问此目标。':'仅移除本机记录。网关仍授权时，可重新接入。'}</span>
 <button disabled={busy} onClick={()=>ask('')}>取消</button>
 <button disabled={busy} className="text-red-700" onClick={()=>apply(patch)}>确认{label}</button></div>:
 <button disabled={locked} className="text-red-700" onClick={()=>ask(key)}>{label}</button>
 }
 if(state.Plan?.PausedRoutes===undefined)return <p>请重启桌面端以加载路由管理。</p>
 return <details className="route-panel">
 <summary><Route size={17}/>子网路由<small>{summary||'未配置'}</small></summary>
 {state.RouteWarning&&<p className="text-amber-800">{state.RouteWarning}</p>}
 <section aria-label="我的接入" className="route-access">
 <h3>我的接入</h3>
 {!saved.length&&!available.length&&<small>暂无可接入的子网，需由对方共享并授权本机。</small>}
 {[...saved,...available].map((o,i)=>{
 const known=i<saved.length, stopped=known&&i>=routes.length
 const live=active.find(a=>same(a,o))
 const alias=live?.Mapping||o.Mapping
 const offered=state.Offers?.find(a=>covers(a,o))
 const gateway=state.DNS?.[o.IP]
 const key=JSON.stringify([o.Key,o.CIDR,o.IP,o.Protocol,o.Ports])
 const drop=stopped?{PausedRoutes:paused.filter(a=>!same(a,o))}:{Routes:routes.filter(a=>!same(a,o))}
 const status=stopped?(offered?'已暂停':'已暂停 · 等待授权'):live?'已接入':known?(offered?'未生效':'等待网关或授权'):'可接入'
 return <div className="route-row" key={key}>
 <div><b>{o.CIDR}</b><span className={'ml-2 text-xs '+(live?'text-emerald-700':known?'text-amber-700':'text-blue-700')}>{status}</span>
 {alias&&<small className="font-semibold">本机访问　{alias} · {o.Mapping?"手动":"自动"}映射</small>}<small>网关　{gateway?gateway+' · ':''}{o.IP}</small><small>{access(o)}</small></div>
 {known?<><button disabled={locked} onClick={()=>edit({kind:"access",source:offered,original:o,paused:stopped,index:stopped?i-routes.length:i})}>编辑</button><Button disabled={locked||(stopped&&!offered)} variant="outline" onClick={()=>apply(stopped?{...drop,Routes:[...routes,o]}:{...drop,PausedRoutes:[...paused,o]})}>{stopped?'恢复接入':'暂停接入'}</Button>
 {remove(key,false,drop)}</>:<Button disabled={locked} variant="outline" onClick={()=>apply({Routes:[...routes,o]})}>启用路由</Button>}</div>})}
 </section>
 <section aria-label="本机共享" className="route-out">
 <div className="flex flex-wrap gap-2 items-center justify-between">
 <div><h3>本机共享</h3>{!shares.length&&!held.length&&<small>本机未向其他成员共享子网。</small>}</div>
 <Button variant="outline" disabled={locked} onClick={()=>edit({kind:'share',index:-1,paused:false})}>新增共享</Button></div>
 {[...shares,...held].map((s,i)=>{
 const stopped=i>=shares.length,index=stopped?i-shares.length:i,key='share-'+i
 const drop=stopped?{PausedShares:held.filter((_,j)=>j!==index)}:{Shares:shares.filter((_,j)=>j!==index)}
 return <div key={key} className="route-row">
 <div><b>{s.CIDR}</b><span className="ml-2 text-xs text-slate-500">{stopped?'已暂停':'已配置'}</span><small>共享给 {s.Members.map(member).join('、')} · {access(s)}</small></div>
 <button disabled={locked} onClick={()=>edit({kind:'share',index,paused:stopped,original:s})}>编辑</button>
 <Button variant="outline" disabled={locked} onClick={()=>apply(stopped?{...drop,Shares:[...shares,s]}:{...drop,PausedShares:[...held,s]})}>{stopped?'恢复共享':'暂停共享'}</Button>
 {remove(key,true,drop)}</div>})}
 </section>
 {draft&&<RouteEditor api={api} draft={draft} state={state} busy={busy} member={member}
   close={()=>edit(undefined)} save={save}/>}
 </details>
}

type Draft={index:number;paused:boolean}&(
 |{kind:'access';original:Offer;source?:Offer}
 |{kind:'share';original?:Share}
)

function RouteEditor({draft,state,busy,member,close,save}:Parameters<typeof Routes>[0]&{
 draft:Draft;member:(key:string)=>string;close:()=>void
}){
 const local=draft.kind==='share'
 const [mapping,setMapping]=useState(local?'':draft.original.Mapping||'')
 const current=local?undefined:state.ActiveRoutes?.find(a=>same(a,draft.original))
 const [enabled,toggle]=useState(!draft.paused)
 const [error,fail]=useState('')
 const [rule,setRule]=useState<Share>(local&&draft.original?draft.original:{
   CIDR:draft.original?.CIDR??'',Protocol:'tcp',Ports:'',Members:[]
 })
 const update=(patch:Partial<Share>)=>setRule({...rule,...patch})
 const [gateway,choose]=useState(local?undefined:draft.source)
 const plan=state.Plan!
 const saved=[...plan.Routes??[],...plan.PausedRoutes??[]]
 const options=local?[]:(state.Offers??[]).filter(a=>!saved.some(b=>!same(b,draft.original)&&covers(a,b)))
 const source=options.find(a=>gateway&&same(a,gateway))
 const policy=local?rule:source??draft.original
 const members=[...new Set([...(state.Peers??[]).map(p=>p.Key),...rule.Members])]
 const title=local?(draft.original?'编辑共享':'新增共享'):'编辑接入'
 const target=rule.CIDR.trim()
 const cidr=target.includes('/')?target:target+'/32'
 const allowed=local?rule.Members.length>0&&!!rule.Ports.trim():!!source
 function submit(){
   if(busy||!allowed||!target)return
   const original=draft.paused?(local?plan.PausedShares:plan.PausedRoutes):(local?plan.Shares:plan.Routes)
   if(draft.original&&JSON.stringify(original?.[draft.index])!==JSON.stringify(draft.original)){
     fail('配置已变化，请关闭后重新编辑');return
   }
   function replace<T,>(active:T[]|null,paused:T[]|null,item:T){
     const lists=[[...active??[]],[...paused??[]]]
     if(draft.index>=0)lists[Number(draft.paused)].splice(draft.index,1)
     const list=lists[Number(!enabled)]
     list.splice(draft.index>=0&&enabled!==draft.paused?draft.index:list.length,0,item)
     return lists
   }
   fail('')
   if(local){
     const Ports=rule.Ports.trim().replace(/，/g,',').split(',').map(x=>x.trim()).join(',')
     const [Shares,PausedShares]=replace(plan.Shares,plan.PausedShares,{...rule,CIDR:cidr,Ports})
     save({...plan,Shares,PausedShares},close,fail)
   }else if(source){
     const [Routes,PausedRoutes]=replace(plan.Routes,plan.PausedRoutes,{...source,CIDR:cidr,Mapping:mapping.trim()&&!mapping.includes('/')?mapping.trim()+'/32':mapping.trim()})
     save({...plan,Routes,PausedRoutes},close,fail)
   }
 }
 return <Modal title={title} close={close} busy={busy}>
 <form className="route-editor" onSubmit={e=>{e.preventDefault();submit()}}>
 <fieldset disabled={busy} className="space-y-4 min-w-0">
 <label>网关设备
 {local?<input value={'本机 · '+state.LocalIP} disabled/>:
 <select required value={source?options.indexOf(source):''} onChange={e=>{
   const a=options[Number(e.target.value)]
   if(a){choose(a);update({CIDR:a.CIDR})}
 }}>
 <option disabled value="">{options.length?'选择已授权的共享':'网关离线或暂无授权'}</option>
 {options.map((a,i)=><option key={JSON.stringify(a)} value={i}>{a.IP} · {a.CIDR} · {access(a)}</option>)}
 </select>}</label>
 <label>目标 IP 或网段<input required value={rule.CIDR} placeholder="如 192.168.88.0/24 或 192.168.88.2" onChange={e=>update({CIDR:e.target.value})}/></label>
 {!local&&<label>本机访问网段 <span className="text-slate-500 text-xs">可选</span>
 <input placeholder="留空自动避让冲突，如 10.200.1.0/24" value={mapping} onChange={e=>setMapping(e.target.value)}/>
 <small>{current?'当前访问 '+(current.Mapping||current.CIDR)+' · ':''}手动映射须与目标前缀长度相同，主机位保持不变。</small>
 </label>}
 <div className="grid grid-cols-2 gap-3">
 <label>协议<select disabled={!local} value={policy.Protocol} onChange={e=>update({Protocol:e.target.value})}>
 <option value="tcp">TCP</option><option value="udp">UDP</option><option value="both">TCP + UDP</option>
 </select></label>
 <label>端口<input required disabled={!local} placeholder="80,443 或 *" value={policy.Ports} onChange={e=>update({Ports:e.target.value})}/></label>
 </div>
 <div><b className="font-medium">允许访问的成员</b>
 <div className="member-options">
 {local?members.length?members.map(k=><label key={k}><input type="checkbox" checked={rule.Members.includes(k)}
 onChange={e=>update({Members:e.target.checked?[...rule.Members,k]:rule.Members.filter(v=>v!==k)})}/>{member(k)}</label>):'暂无在线成员':
 <label><input type="checkbox" checked={!!source} disabled/>本机 · {state.LocalIP}</label>}
 </div>
 <small>{local?'至少选择一名成员。取消勾选可撤销授权，* 表示全部端口。':'目标须在授权范围内。协议与端口由共享方授权。'}</small>
 </div>
 <label><input type="checkbox" checked={enabled} onChange={e=>toggle(e.target.checked)}/>启用{local?'共享':'接入'}</label>
 </fieldset>
 <footer>{error&&<p role="alert" className="text-red-700 break-all text-sm">{error}</p>}
 <div className="flex justify-end gap-3">
 <Button variant="outline" type="button" disabled={busy} onClick={close}>取消</Button>
 <Button type="submit" disabled={busy||!allowed||!target}>{busy?'保存中…':'保存'}</Button>
 </div></footer>
 </form></Modal>
}
