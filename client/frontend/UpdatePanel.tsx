import {useEffect,useState} from 'react'
import {Button} from './components/ui/button'
export type UpdateAPI={
 Version():Promise<string>
 CheckUpdate():Promise<{Version:string;File:string}>
 DownloadUpdate(version:string):Promise<string>
}
export function UpdatePanel({settings}:{settings:boolean}){
 const api=window.go?.main.App
 const [version,setVersion]=useState('')
 const [next,setNext]=useState('')
 const [busy,setBusy]=useState(false)
 const [status,setStatus]=useState('')
 const [auto,setAuto]=useState(()=>localStorage.getItem('checkUpdates')!=='off')
 async function check(){
  if(!api||busy)return
  setBusy(true)
  try{
   const update=await api.CheckUpdate()
   setNext(update.Version)
   setStatus(update.Version?'发现新版本 '+update.Version:'已是最新版本')
  }catch(e){setStatus('检查失败 · '+String(e))}
  finally{setBusy(false)}
 }
 useEffect(()=>{void api?.Version().then(setVersion)},[api])
 useEffect(()=>{
  if(!api||!auto||import.meta.env.DEV)return
  void check()
  const timer=setInterval(check,24*3600*1000)
  return ()=>clearInterval(timer)
 },[auto,api])
 async function download(){
  if(!api)return
  setBusy(true);setStatus('正在下载并校验…')
  try{
   const file=await api.DownloadUpdate(next)
   setStatus('已通过 SHA-256 校验。请完全退出后手动安装 '+file)
   setNext('')
  }catch(e){setStatus('下载失败 · '+String(e))}
  finally{setBusy(false)}
 }
 if(!settings&&!next)return null
 return <section className="mt-4 rounded-xl bg-white border border-slate-200 p-4 text-sm">
  <div className="flex items-center gap-3 flex-wrap"><b>NodeWeave {version}</b>
  {settings&&<label><input type="checkbox" checked={auto} onChange={e=>{setAuto(e.target.checked);localStorage.setItem('checkUpdates',e.target.checked?'on':'off')}}/> 自动检查更新</label>}
  {settings&&<Button disabled={busy} variant="outline" onClick={check}>检查更新</Button>}
  {next&&<Button disabled={busy} onClick={download}>下载 {next}</Button>}</div>
  {status&&<p role="status" className="mt-2 break-all">{status}</p>}
 </section>
}
