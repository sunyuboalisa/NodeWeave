import {useEffect,useState} from 'react'
import {Server} from 'lucide-react'
import {Button} from './components/ui/button'

type ServerInfo={Address:string;Fingerprint:string;Ready:boolean;Mode:string;DeviceID:string;Limit:number}
export type SignalAPI={
 CreationSettings():Promise<ServerInfo>
 TestServer(address:string):Promise<ServerInfo>
 SaveServer(address:string,pin:string):Promise<ServerInfo>
}
const input='block mt-1.5 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm focus:outline-blue-500'
export function SignalPanel(){
 const api=window.go?.main.App
 const [address,setAddress]=useState('')
 const [saved,setSaved]=useState<ServerInfo>()
 const [tested,test]=useState<ServerInfo>()
 const [busy,wait]=useState(false)
 const [error,fail]=useState('')
 useEffect(()=>{
  if(!api?.CreationSettings)return
  let live=true
  api.CreationSettings().then(v=>{if(live){setSaved(v);setAddress(v.Address)}}).catch(e=>{if(live)fail(String(e))})
  return ()=>{live=false}
 },[api])
 const changed=saved?.Address===tested?.Address&&saved?.Ready&&tested&&saved.Fingerprint!==tested.Fingerprint
 async function connect(save:boolean){
  if(!api||busy)return
  wait(true);fail('')
  try{
   const v=save&&tested?await api.SaveServer(address,tested.Fingerprint):await api.TestServer(address)
   test(v);setAddress(v.Address)
   if(v.Ready)setSaved(v)
  }catch(e){test(undefined);fail(String(e))}
  finally{wait(false)}
 }
 return <section className="rounded-xl border border-slate-200 bg-white p-5">
 <div className="flex items-center gap-2 font-semibold text-base"><Server size={18} className="text-blue-600"/>信令服务器</div>
 <p className="mt-2 text-slate-600">此地址用于创建网络。通过邀请码加入时无需设置。</p>
 {!api?.CreationSettings?<p className="mt-3 text-amber-700">请重启 Go 调试进程以启用地址配置。</p>:<>
 <form className="flex flex-wrap items-end gap-3 mt-4" onSubmit={e=>{e.preventDefault();void connect(!!tested&&!tested.Ready)}}>
 <label className="flex-1 min-w-52">服务器地址<input className={input} placeholder="IPv4:端口" required disabled={busy} value={address} onChange={e=>{setAddress(e.target.value);test(undefined);fail('')}}/></label>
 <Button type="submit" disabled={busy||!address.trim()}>{busy?'连接中…':tested&&!tested.Ready?'确认并保存':'测试连接'}</Button>
 </form>
 {error&&<p role="alert" className="mt-2 text-red-700 break-all">{error}</p>}
 {tested?<div className="mt-3 text-xs">
 <p className="text-emerald-700">{tested.Ready?'已保存':'连接成功'} · {tested.Mode==='open'?'开放创建':tested.Mode==='authorized'?'仅授权设备可创建':'仅指定设备可创建'} · 每台设备最多 {tested.Limit} 个网络</p>
 <details className="mt-2" open={tested.Mode!=='open'}><summary className="cursor-pointer text-slate-600">设备授权 ID</summary><code className="select-all break-all">{tested.DeviceID}</code></details>
 {!tested.Ready&&<p className={'mt-2 '+(changed?'text-amber-700':'text-slate-500')}>{changed?'服务器证书已变更，请向管理员核实后再保存。':'保存前请核对服务器证书指纹（SHA-256）'}<code className="block select-all break-all">{tested.Fingerprint}</code></p>}
 </div>:saved?.Ready&&<p className="text-xs text-slate-500 mt-2">当前创建服务器 · {saved.Address}</p>}
 </>}
 </section>
}

