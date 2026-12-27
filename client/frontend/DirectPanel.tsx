import {useEffect,useRef,useState} from 'react'
import {Gauge,FileUp,ArrowDownLeft,ArrowUpRight} from 'lucide-react'
import {Button} from './components/ui/button'
import {Topology,bytes,type Peer} from './Topology'

type Job={ID:number;IP:string;Name:string;Kind:string;Stage:string;Detail:string;Active:boolean;Pending:boolean;Paused:boolean;Size:number;Done:number;Speed:number;Up:number;Down:number;RTT:number}
type Snapshot={Jobs:Job[];Problem:string}
export type DirectAPI={
 RoomTransfers(id:number):Promise<Snapshot>
 RoomTransferAction(room:number,id:number,act:string):Promise<void>
 Transfers():Promise<Snapshot>
 Measure(ip:string):Promise<void>
 SendFile(ip:string):Promise<void>
 TransferAction(id:number,act:string):Promise<void>
}
type Model={Nickname?:string;Mesh:boolean;LocalIP:string;PeerIP:string;Handshake:number;Peers:Peer[]|null}
const mbps=(n:number)=>(n*8/1e6).toFixed(1)+' Mbps'
export function DirectPanel({state,room=0}:{state:Model;room?:number}){
 const api=window.go?.main.App
 const [selection,select]=useState('')
 const [snapshot,setSnapshot]=useState<Snapshot>({Jobs:[],Problem:''})
 const [error,setError]=useState('')
 const [busy,setBusy]=useState(false)
 const [history,showHistory]=useState(false)
 const old=useRef<{time:number;peers:Peer[]}>({time:0,peers:[]})
 const [rates,setRates]=useState<Record<string,{up:number;down:number}>>({})
 const peers=state.Peers??[]
 const current=peers.find(p=>p.IP===selection)??peers[0]
 useEffect(()=>{
   const time=performance.now(),dt=(time-old.current.time)/1000
   const data:typeof rates={}
   for(const p of state.Peers??[]){
     const prev=old.current.peers.find(t=>t.IP===p.IP&&t.Key===p.Key)
     if(!p.Measured||!prev?.Measured||dt<=0)continue
     data[p.IP]={up:Math.max(0,(p.Tx!-prev.Tx!)/dt),down:Math.max(0,(p.Rx!-prev.Rx!)/dt)}
   }
   old.current={time,peers:state.Peers??[]}
   setRates(data)
 },[state])
 useEffect(()=>{
   if(!api?.Transfers)return
   let live=true,timer:number
   async function poll(){
     try{const next=await (room?api!.RoomTransfers(room):api!.Transfers());if(live)setSnapshot(next)}
     catch(e){if(live)setError(String(e))}
     if(live)timer=window.setTimeout(poll,500)
   }
   void poll()
   return ()=>{live=false;clearTimeout(timer)}
 },[api,room])
 async function run(action:()=>Promise<void>){
   if(!api||busy)return
   setError('');setBusy(true)
   try{await action();setSnapshot(await (room?api.RoomTransfers(room):api.Transfers()))}catch(e){setError(String(e))}
   finally{setBusy(false)}
 }
 const unavailable=busy||!api?.Transfers||!!snapshot.Problem
 const jobs=snapshot.Jobs
 const active=jobs.filter(j=>j.Active)
 const done=jobs.filter(j=>!j.Active)
 const participating=jobs.filter(j=>j.Active&&j.Speed>0).map(j=>j.IP)
 const currentRate=current&&rates[current.IP]
 const action=(j:Job,act:string)=>run(()=>room?api!.RoomTransferAction(room,j.ID,act):api!.TransferAction(j.ID,act))
 return <>
 <Topology room={room} model={state} selected={current?.IP} onSelect={select} rates={rates} moving={participating}/>
 {!api?.Transfers&&<p className="mt-2 text-amber-800">请重启 Go 调试以加载传输功能。</p>}
 {current&&<div className="flex flex-wrap items-center gap-3 py-4">
 <select aria-label="选择对端" className="rounded-lg border border-slate-300 py-2 px-2 font-mono" value={current.IP} onChange={e=>select(e.target.value)}>{peers.map(p=><option key={p.IP} value={p.IP}>{p.Note||p.Nickname?(p.Note||p.Nickname)+' · ':''}{p.IP}</option>)}</select>
 <div className="flex items-center gap-1 text-xs tabular-nums text-slate-600"><ArrowUpRight size={16} color="#2563eb"/>{currentRate?bytes(currentRate.up)+'/s':'—'}<ArrowDownLeft size={16} color="#078369"/>{currentRate?bytes(currentRate.down)+'/s':'—'}</div>
 <Button className="ml-auto" disabled={unavailable} variant="outline" onClick={()=>run(()=>api!.Measure(current.IP))}><Gauge size={16}/><span title="单次测速使用约 32 MiB">双向测速</span></Button>
 <Button disabled={unavailable} onClick={()=>run(()=>api!.SendFile(current.IP))}><FileUp size={16}/>发送文件</Button>
 </div>}
 {current&&!current.Handshake&&<p className="text-xs text-amber-700 mb-2">等待与对端握手</p>}
 {(error||snapshot.Problem)&&<p role="alert" className="text-amber-800 py-2">{error||snapshot.Problem}</p>}
 {[...active,...(history?done:done.slice(0,1))].map(j=><div key={j.ID} className="my-2 rounded-xl bg-slate-50 border border-slate-200 p-3">
 <div className="flex gap-2 items-center flex-wrap"><strong className="break-all">{j.Kind==='receive'?'接收':j.Kind==='send'?'发送':'测速'} · {j.IP}</strong>
 <span className="break-all">{j.Name}</span><span className="ml-auto text-blue-700">{j.Paused?'已暂停':j.Stage}</span></div>
 {j.Active&&!j.Pending&&<progress aria-label="进度" className="w-full h-2 accent-blue-600" max={j.Size||1} value={j.Done}/>}
 <div className="flex gap-2 items-center flex-wrap mt-2 text-xs text-slate-600">
 {j.Kind==='test'?<span>往返 {j.RTT?j.RTT.toFixed(1)+' ms':'—'}　上传 {j.Up?mbps(j.Up):'—'}　下载 {j.Down?mbps(j.Down):'—'}</span>:<span>{bytes(j.Done)} / {bytes(j.Size)}　{j.Active&&!j.Pending&&bytes(j.Speed)+'/s'}</span>}
 <span className="break-all">{j.Detail}</span>
 {j.Pending?<><Button disabled={busy} className="ml-auto" onClick={()=>action(j,'accept')}>选择目录并接收</Button><Button disabled={busy} variant="outline" onClick={()=>action(j,'reject')}>拒绝</Button></>:j.Active&&<>
 {j.Kind==='send'&&j.Stage==='传输中'&&<Button disabled={busy} variant="outline" onClick={()=>action(j,'pause')}>{j.Paused?'继续':'暂停'}</Button>}
 <Button disabled={busy} variant="outline" onClick={()=>action(j,'cancel')}>取消</Button></>}
 </div></div>)}
 {done.length>1&&<button className="text-blue-700 mt-1" onClick={()=>showHistory(!history)}>{history?'收起历史':'查看本次运行记录（'+done.length+'）'}</button>}
 </>
}
