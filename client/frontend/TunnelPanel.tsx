import type {DirectAPI} from './DirectPanel'
import {Networks,type RoomAPI} from './Networks'
import {SignalPanel,type SignalAPI} from './SignalPanel'
import {useEffect,useState} from 'react'
import {Button} from './components/ui/button'

type Snapshot={Multi:boolean}
export type TunnelAPI=RoomAPI & SignalAPI & DirectAPI & {EnsureService():Promise<void>;Status():Promise<Snapshot>}
export function TunnelPanel({settings,managing,openSettings}:{managing:boolean;settings:boolean;openSettings:()=>void}){
 const [state,setState]=useState<Snapshot>()



 const [offline,setOffline]=useState('')
 const api=window.go?.main.App
 const [starting,setStarting]=useState(true)
 const [setupError,setSetupError]=useState('')
 const [attempt,retry]=useState(0)
 useEffect(()=>{
   let active=true
   async function connect(){
     setStarting(true);setSetupError('')
     try{
       if(!api)throw new Error('请从 NetDock 桌面客户端打开')
       await api.EnsureService()
     }catch(e){if(active)setSetupError(String(e))}
     finally{if(active)setStarting(false)}
   }
   void connect()
   return ()=>{active=false}
 },[api,attempt])
 useEffect(()=>{
   if(!api||starting)return
   let active=true
   let timer:number
   async function poll(){
     try{const next=await api!.Status();if(active){setState(next);setSetupError('');setOffline('')}}
     catch(e){if(active){setOffline(String(e));setState(undefined)}}
     if(active)timer=window.setTimeout(poll,1000)
   }
   void poll()
   return ()=>{active=false;clearTimeout(timer)}
 },[api,starting])
 return <section className="mt-5 text-sm">
 {starting?<p>正在启动后台服务…</p>:(offline||setupError)&&<div className="flex gap-2 items-center text-amber-800">{setupError||offline}<Button onClick={()=>retry(n=>n+1)}>重试启动</Button></div>}
 {settings?<SignalPanel/>:<Networks key={String(managing)} managing={managing} enabled={!!state?.Multi} openSettings={openSettings}/>}
 </section>
}
