import {Modal} from './Modal'
import {useEffect,useState} from 'react'
import {Plus,Copy,Monitor} from 'lucide-react'
import {Button} from './components/ui/button'
import {DirectPanel} from './DirectPanel'
import {NetworkServices,type Features,type RouteAPI} from './NetworkServices'
import type {Peer} from './Topology'

type Room={CanManage:boolean;CIDR:string;Nickname:string;Notes?:Record<string,string>;ID:number;Name:string;Server:string;Pending:number;State:Features & {Retired?:boolean;Names?:Record<string,string>;Running:boolean;LocalIP:string;Warning:string;Mesh:boolean;PeerIP:string;Handshake:number;Peers:Peer[]|null}}
export type RoomAPI=RouteAPI & {
 EditRoom(id:number,oldName:string,oldCIDR:string,name:string,cidr:string):Promise<void>
 DestroyRoom(id:number,oldName:string,oldCIDR:string,confirm:string):Promise<void>
 RemoveRetiredRoom(id:number):Promise<void>
 Rooms():Promise<Room[]>
 JoinRoom(code:string):Promise<number>
 CreateRoom(name:string):Promise<number>
 CreateRoomCIDR(name:string,cidr:string):Promise<number>
 SetDeviceName(id:number,key:string,name:string):Promise<void>
 SetRoom(id:number,on:boolean):Promise<void>
 RoomCode(id:number):Promise<string>
}
export function Networks({enabled,openSettings,managing}:{managing:boolean;openSettings:()=>void;enabled:boolean}){
 const api=window.go?.main.App
 const [list,setList]=useState<Room[]>([])
 const [editing,setEditing]=useState<Room>()
 const [selected,select]=useState(()=>Number(sessionStorage.getItem('room')))
 useEffect(()=>{sessionStorage.setItem('room',String(selected))},[selected])
 const [mode,setMode]=useState<''|'create'|'join'>('')
 const [cidr,setCIDR]=useState('')
 const [value,input]=useState('')
 const [busy,setBusy]=useState(false)
 const [error,fail]=useState('')
 const [notice,notify]=useState('')
 const [configured,setConfigured]=useState<boolean>()
 const [offline,setOffline]=useState('')
 useEffect(()=>{
   if(!enabled||!api?.Rooms||busy)return
   let alive=true,t:number
   async function poll(){
     try{const data=await api!.Rooms();if(alive){setList(data);setOffline('')}}
     catch(e){if(alive)setOffline(String(e))}
     if(alive)t=window.setTimeout(poll,1500)
   }
   void poll()
   return ()=>{alive=false;clearTimeout(t)}
 },[api,enabled,busy])
 const current=list.find(v=>v.ID===selected)??list[0]
 function open(next:typeof mode){
   setEditing(undefined);fail('');notify('');input('');setCIDR('');setMode(next)
   if(next==='create'){
     setConfigured(undefined)
     if(!api?.CreationSettings){fail('请重启 Go 调试以加载新版管理接口');setConfigured(false);return}
     api.CreationSettings().then(v=>setConfigured(v.Ready)).catch(e=>{fail(String(e));setConfigured(false)})
   }
 }
 async function run(fn:()=>Promise<void>){
   if(!api||busy)return
   setBusy(true);fail('');notify('')
   try{await fn();setList(await api.Rooms())}
   catch(e){fail(String(e))}
   finally{setBusy(false)}
 }
 const create=mode==='create'
 const feedback=<>
 {(error||offline)&&<p role="alert" className="text-amber-800 my-3 break-all">{error||offline}</p>}
 {notice&&<p role="status" className="text-emerald-700 my-3">{notice}</p>}</>
 const ready=enabled&&!!api?.Rooms&&!busy
 return <section>
 <div className="flex items-center gap-2 flex-wrap mb-4">
 {current?<><span className={'size-2.5 rounded-full '+(current.State.Running?'bg-emerald-500':'bg-slate-400')}/>
 <select aria-label="切换网络" value={current.ID} disabled={busy} className="font-semibold text-lg max-w-52 truncate cursor-pointer pr-1" onChange={e=>{select(Number(e.target.value));open('')}}>
 {list.map(v=><option key={v.ID} value={v.ID}>{v.Name}{v.Pending?' · 待接收 '+v.Pending:''}{v.ID!==current.ID&&!v.State.Running?' · 已断开':''}</option>)}</select>
 <span className="text-slate-500 text-sm mr-auto">{current.State.Running?current.State.LocalIP:current.State.Retired?'已失效':'已断开'}</span>
 {current.State.Retired?<Button variant="outline" disabled={busy} onClick={()=>run(async()=>{await api!.RemoveRetiredRoom(current.ID);select(0);setEditing(undefined)})}>清理失效记录</Button>:<>
 
 <Button disabled={!ready} variant={current.State.Running?'outline':'default'} onClick={()=>run(()=>api!.SetRoom(current.ID,!current.State.Running))}>{current.State.Running?'断开':'连接'}</Button></>}
 </>:<h2 className="text-lg font-semibold mr-auto">{enabled?'暂无网络':'正在连接后台…'}</h2>}
 {(managing||!current)&&<Button disabled={!ready} onClick={()=>open('join')}><Plus size={16}/>添加网络</Button>}
 </div>
 {!mode&&feedback}
 {(mode==='join'||create)&&<Modal compact title="添加网络" busy={busy} close={()=>open('')}>
 <div className="flex gap-1 my-4 rounded-lg bg-slate-100 p-1">
 {(['join','create'] as const).map(m=><button key={m} disabled={busy} aria-pressed={m===mode} className={'flex-1 rounded-md py-2 '+(mode===m?'bg-white shadow-sm font-semibold text-blue-700':'text-slate-600')} onClick={()=>open(m)}>{m==='join'?'邀请码加入':'创建网络'}</button>)}</div>
 {create&&configured===undefined&&<p>正在检查服务器设置…</p>}
  {create&&configured===false&&<div className="flex items-center gap-3 bg-slate-50 p-4 mt-3"><p className="mr-auto">请先设置信令服务器地址。</p><Button variant="outline" onClick={()=>open('')}>取消</Button><Button onClick={openSettings}>设置服务器</Button></div>}
 {(!create||configured)&&<form className="bg-slate-50 p-3 mt-3 rounded-lg" onSubmit={e=>{e.preventDefault();void run(async()=>{
 if(create&&cidr.trim()&&!api!.CreateRoomCIDR)throw Error("请重启 Go 调试进程以加载网段配置")
 const id=create?cidr.trim()?await api!.CreateRoomCIDR(value.trim(),cidr.trim()):await api!.CreateRoom(value.trim()):await api!.JoinRoom(value.trim())
 select(id);open('');notify('已加入网络，其他连接保持运行。')
 })}}>
 <label className="font-medium">{create?'网络名称':'网络邀请码'}
 <input autoFocus className="w-full rounded-md border border-slate-300 bg-white p-2 mt-2" value={value} maxLength={create?32:4096} onChange={e=>input(e.target.value)} placeholder={create?'例如 家庭网络':'粘贴 ND1- 开头的完整邀请码'}/></label>
 {create&&<label className="mt-3 block font-medium">IPv4 网段（CIDR）<input className="w-full rounded-md border border-slate-300 bg-white p-2 mt-2 font-mono" value={cidr} onChange={e=>setCIDR(e.target.value)} placeholder="留空自动分配，例如 10.42.5.0/24" maxLength={18}/></label>}
 <div className="flex gap-2 mt-2 items-center"><small className="mr-auto text-slate-500">{create?'支持私有网段 /16 至 /30，修改网段会重连。':'请仅使用可信来源的邀请码。'}</small>
 <Button type="button" variant="outline" disabled={busy} onClick={()=>open('')}>取消</Button>
 <Button disabled={!value.trim()||busy}>{busy?'连接中…':create?'创建并连接':'加入并连接'}</Button></div></form>}

 {feedback}</Modal>}
 {current&&<>
 {managing&&!current.State.Retired&&<section className="management" key={current.ID}>
 <div className="flex items-center gap-2 my-4 flex-wrap">
 <span className="text-slate-500 text-xs mr-auto">{current.CIDR} · UDP {51820+current.ID}</span>
 {current.CanManage&&api?.EditRoom&&!editing&&<Button variant="outline" disabled={busy} onClick={()=>setEditing(current)}>编辑网络</Button>}
  <Button variant="outline" disabled={busy} onClick={()=>run(async()=>{await navigator.clipboard.writeText(await api!.RoomCode(current.ID));notify('已复制可重复使用的邀请码，请仅发给可信成员。')})}><Copy size={14}/>复制邀请码</Button>

 </div>
  {editing&&editing.ID===current.ID&&!current.State.Retired&&<ManageRoom room={editing} busy={busy} cancel={()=>{setEditing(undefined);fail('')}} commit={(destroy,name,cidr,confirm)=>run(async()=>{
 if(destroy){await api!.DestroyRoom(editing.ID,editing.Name,editing.CIDR,confirm);select(0);notify('网络已销毁，旧邀请码已失效。')}
 else{await api!.EditRoom(editing.ID,editing.Name,editing.CIDR,name,cidr);notify('网络设置已保存。')}
 setEditing(undefined);setMode('')
 })}/>}
 
 {current.State.Running&&api&&<NetworkServices key={'services-'+current.ID} owner={current.CanManage} id={current.ID} state={current.State} api={api} busy={busy} run={run}/>}
 {!current.State.Retired&&api?.SetDeviceName&&<DeviceNames key={'names-'+current.ID} room={current} busy={busy} save={(key,name,done)=>run(async()=>{await api.SetDeviceName(current.ID,key,name);done();notify(key?'备注已保存在本机。':'昵称已更新，其他成员将在下次同步时看到。')})}/>}

 </section>}
  {current.State.Warning&&<p className="text-amber-800 mb-2">{current.State.Warning}</p>}
 {!managing&&current.State.Running&&<DirectPanel key={'direct-'+current.ID} room={current.ID} state={{...current.State,Nickname:current.Nickname,Peers:current.State.Peers?.map(p=>({...p,Nickname:current.State.Names?.[p.IP],Note:current.Notes?.[p.Key]}))??null}}/>}</>}
 </section>
}

function DeviceNames({room,busy,save}:{room:Room;busy:boolean;save:(key:string,name:string,done:()=>void)=>void}){
 const [editing,edit]=useState<string|null>(null)
 const [value,setValue]=useState('')
 const {LocalIP,Peers,Names}=room.State
 const devices=[{key:'',ip:LocalIP,name:room.Nickname||'',shared:''},...(Peers??[]).map(p=>({key:p.Key,ip:p.IP,name:room.Notes?.[p.Key]||'',shared:Names?.[p.IP]||''}))]
 return <details className="mb-3 text-sm">
 <summary className="cursor-pointer text-blue-700"><Monitor size={17}/>设备昵称与备注</summary>
 <div className="mt-2 rounded-lg border border-slate-200 divide-y divide-slate-100">
 {devices.map(d=><div key={d.key} className="flex gap-3 items-center px-3 py-2 flex-wrap">
 <span className="min-w-32 font-mono text-xs">{d.ip||'本机'}{!d.key&&d.ip?' · 本机':''}</span>
 {editing===d.key?<form className="flex flex-1 items-center gap-2 flex-wrap" onSubmit={e=>{e.preventDefault();save(d.key,value.trim(),()=>edit(null))}}>
 <input autoFocus aria-label={d.key?'本地备注':'本机昵称'} placeholder="留空清除" className="border rounded-md p-2 flex-1 min-w-32" maxLength={24} value={value} onChange={e=>setValue(e.target.value)}/>
 <small className="text-slate-500">{d.key?'仅自己可见':'当前网络内可见'}</small>
 <Button disabled={busy}>保存</Button><Button variant="outline" type="button" onClick={()=>edit(null)}>取消</Button>
 </form>:<><span className="mr-auto break-all">{d.name||d.shared||'未命名'}{d.name&&d.shared&&<small className="ml-2 text-slate-500">昵称 · {d.shared}</small>}</span>
 <button type="button" className="text-blue-700" onClick={()=>{edit(d.key);setValue(d.name)}}>{d.key?'本地备注':'修改昵称'}</button></>}
 </div>)}</div></details>
}
function ManageRoom({room,busy,cancel,commit}:{room:Room;busy:boolean;cancel:()=>void;commit:(destroy:boolean,name:string,cidr:string,confirm:string)=>void}){
 const [name,setName]=useState(room.Name)
 const [cidr,setCidr]=useState(room.CIDR)
 const [danger,showDanger]=useState(false)
 const [confirmation,setConfirmation]=useState('')
 const changed=cidr.trim()!==room.CIDR
 const input="block w-full mt-1 rounded-md border bg-white px-3 py-2"
 return <fieldset disabled={busy} className="mb-4 rounded-xl bg-slate-50 p-4">
 {danger?<><strong className="text-red-700">销毁「{room.Name}」</strong>
 <p className="mt-2">所有成员和邀请码将失效，无法撤销。在线成员下次同步时断开，离线连接最多保留 24 小时。</p>
 <label className="block mt-3">输入完整网络名称确认<input className={input} autoComplete="off" value={confirmation} onChange={e=>setConfirmation(e.target.value)}/></label>
 <div className="flex gap-2 mt-3 justify-end"><Button variant="outline" onClick={cancel}>取消</Button>
 <Button className="bg-red-700 hover:bg-red-800" disabled={confirmation!==room.Name} onClick={()=>commit(true,'','',confirmation)}>确认销毁</Button></div></>:<>
 <div className="grid grid-cols-2 gap-3"><label>网络名称<input className={input} value={name} maxLength={32} onChange={e=>setName(e.target.value)}/></label>
 <label>IPv4 网段（CIDR）<input className={input} value={cidr} onChange={e=>setCidr(e.target.value)}/></label></div>
 {changed&&<p className="text-amber-800 mt-2">修改网段会更换所有成员的虚拟 IP，并中断当前传输。请确保各设备均已升级。</p>}
 <div className="flex gap-2 mt-3"><button className="mr-auto text-red-700" onClick={()=>showDanger(true)}>销毁网络</button><Button variant="outline" onClick={cancel}>取消</Button>
 <Button disabled={!name.trim()||!cidr.trim()||(!changed&&name.trim()===room.Name)} onClick={()=>commit(false,name.trim(),cidr.trim(),'')}>{changed?'保存并重连':'保存修改'}</Button></div></>}
 </fieldset>
}


