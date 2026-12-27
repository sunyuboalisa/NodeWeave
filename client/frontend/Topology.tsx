import {layout} from './topologyLayout'
import {useMemo,useState,useRef,useLayoutEffect} from 'react'
import {Waypoints} from 'lucide-react'
import './topology.css'
import {access,type Features} from './NetworkServices'

function subnetNodes(model:Model,room:number){
 const number=(ip:string)=>ip.split('.').reduce((n,v)=>n*256+Number(v),0)
 const seen=new Set(model.Hosts??[])
 const hosts=new Map<string,{ip:string;real:string;network?:boolean;parent?:string;dns:string;gateway:string;policy:string;recent:boolean}>()
 const rules=[...(model.ActiveRoutes??[]),...(model.Plan?.Shares??[]).map(s=>({...s,IP:model.LocalIP}))]
 for(const r of rules){
   const [addr,bits]=(('Mapping' in r&&r.Mapping)||r.CIDR).split('/')
   const start=number(addr),end=start+2**(32-Number(bits))
   const parent=bits==='32'?undefined:addr+'/'+bits
   if(parent){
    const key=r.IP+'|'+parent
    const old=hosts.get(key)
    hosts.set(key,{ip:parent,real:r.CIDR,dns:'',network:true,gateway:r.IP,policy:old?old.policy+' / '+access(r):access(r),recent:false})
   }
   for(const ip of bits==='32'?[addr]:seen){
     if(number(ip)<start||number(ip)>=end)continue
     const key=r.IP+'|'+ip
     const old=hosts.get(key)
     const v=number(r.CIDR.split('/')[0])+number(ip)-start
     const real=[24,16,8,0].map(shift=>(v>>>shift)&255).join('.')
     const dns=r.IP!==model.LocalIP&&room?'ip-'+real.replaceAll('.','-')+'.via-'+r.IP.split('.')[3]+'.n'+room+'.netdock':''
     hosts.set(key,{ip,real,dns,parent,gateway:r.IP,recent:seen.has(ip),policy:old?old.policy+' / '+access(r):access(r)})
   }
 }
 return [...hosts.values()].sort((a,b)=>Number(!!b.network)-Number(!!a.network)||Number(b.recent)-Number(a.recent)||number(a.ip)-number(b.ip))
}

export type Peer={Nickname?:string;Note?:string;Key:string;IP:string;Endpoint:string;Handshake:number;Measured?:boolean;Rx?:number;Tx?:number}
type Model=Features & {Nickname?:string;RTT?:number[][]|null;Links?:number[][]|null;Mesh:boolean;LocalIP:string;PeerIP:string;Handshake:number;Peers:Peer[]|null}
const labels=['等待握手','近期握手','握手过期']
function phase(p:Peer,now:number){
  return !p.Handshake?0:now>=p.Handshake&&now-p.Handshake<180?1:2
}
export function bytes(n?:number){
 if(n==null)return '—'
 const i=Math.min(4,Math.floor(Math.log2(Math.max(1,n))/10))
 return (n/1024**i).toFixed(i?1:0)+' '+['B','KiB','MiB','GiB','TiB'][i]
}

export function Topology({room=0,model,selected,onSelect,rates={},moving=[]}:{room?:number;model:Model;selected?:string;onSelect?:(ip:string)=>void;rates?:Record<string,{up:number;down:number}>;moving?:string[]}){
 const [weights,setWeights]=useState(true)
 const surface=useRef<HTMLDivElement>(null)
 const [size,setSize]=useState(0)
 useLayoutEffect(()=>{
   const el=surface.current!
   const observer=new ResizeObserver(()=>setSize(el.clientWidth))
   observer.observe(el)
   return ()=>observer.disconnect()
 },[])
 const [tip,setTip]=useState({x:0,y:0})
 function reveal(button:HTMLButtonElement,ip:string){
   const box=button.parentElement!.parentElement!.getBoundingClientRect()
   const b=button.getBoundingClientRect(),x=b.left-box.left+14,y=b.top-box.top+14
   setTip({x:Math.max(8,Math.min(box.width-254,x>box.width/2?x-266:x+20)),y:Math.max(8,Math.min(box.height-250,y-60))})
   setHover(ip)
 }
 const [hover,setHover]=useState('')
 const now=Math.floor(Date.now()/1000)
 const peers:Peer[]=model.Peers?.length?model.Peers:model.Mesh?[]:[{IP:model.PeerIP,Key:'',Endpoint:'',Handshake:model.Handshake}]
 const ips=[model.LocalIP,...peers.map(p=>p.IP)]
 const index=new Map(ips.map((ip,i)=>[ip,i]))
 const prefix=model.LocalIP.slice(0,model.LocalIP.lastIndexOf('.')+1)
 const remote=(model.Links??[]).map(pair=>pair.map(id=>index.get(prefix+id)??-1)).filter(([a,b])=>a>0&&b>0&&a!==b).sort(([a,b],[c,d])=>a-c||b-d)
 const edges=[...peers.map((_,i)=>[0,i+1]),...remote]
 const rtt=new Map<string,number>()
 for(const [a,b,us] of model.RTT??[])rtt.set(prefix+a+'>'+prefix+b,us)
 const sample=(a:string,b:string)=>rtt.get(a+'>'+b)
 const ms=(v?:number)=>v ? (v<100?'<0.1':(v/1000).toFixed(v<10000?2:1)):'—'
 const describe=(a:string,b:string)=>a+' → '+b+'  '+ms(sample(a,b))+' ms'
 const devices=subnetNodes(model,room).filter(d=>index.has(d.gateway))
 const subnets=devices.filter(d=>d.network).length
 const count=devices.length-subnets
 const leaves=devices.slice(0,subnets+32)
 const branches=leaves.map((d,i)=>{
 const parent=d.parent?leaves.findIndex(n=>n.gateway===d.gateway&&n.ip===d.parent):-1
 return [parent<0?index.get(d.gateway)!:ips.length+parent,ips.length+i]
 })
 const signature=JSON.stringify([ips.length,edges,branches])
 const pts=useMemo(()=>layout(ips.length,edges,branches),[signature])
 const host=leaves.find(d=>hover==='host:'+d.gateway+'|'+d.ip)
 const focus=index.get(hover)??-1
 const peer=peers[focus-1]
 const status=(i:number)=>i?phase(peers[i-1],now):3
 const width=Math.max(630,Math.ceil(Math.sqrt(ips.length)*80))
 const height=Math.max(344,Math.ceil(width*.46),weights&&ips.length>8?412:0)
 const weight=(a:number,b:number)=>Math.max(sample(ips[a],ips[b])??0,sample(ips[b],ips[a])??0)
 const tint=(us:number)=>us<50000?'#65e6ca':us<150000?'#ffca80':'#ff929f'
 const pixels=pts.map(p=>({x:p.x*(size||width)/800,y:p.y*height/360}))
 const tags:{x:number;y:number;a:number;b:number;us:number}[]=[]
 if(weights)for(const [a,b] of edges){
   if(focus>=0&&focus!==a&&focus!==b || ips.length>48&&a!==0&&focus<0)continue
   const us=weight(a,b)
   if(!us)continue
   const p=pixels[a],q=pixels[b]
   for(const t of [.5,.4,.6,.3,.7,.2,.8]){
     const x=p.x+(q.x-p.x)*t,y=p.y+(q.y-p.y)*t
     if(pixels.some(n=>Math.abs(n.x-x)<34&&Math.abs(n.y-y)<22))continue
     if(tags.some(n=>Math.abs(n.x-x)<47&&Math.abs(n.y-y)<23))continue
     tags.push({x,y,a,b,us})
     break
   }
 }
 const left=(i:number)=>pts[i].x/8+'%'
 const top=(i:number)=>pts[i].y/3.6+'%'
 return <section className="mapbox" aria-label="网络拓扑">
 <header><Waypoints size={19}/><b>网络拓扑</b>

 <small>{ips.length} 个节点{subnets?' · '+subnets+' 个子网':''}{count?' · '+count+' 台子网设备':''}</small>
 <button type="button" className="rtt-toggle" aria-pressed={weights} onClick={()=>setWeights(!weights)} title="显示两端实测往返延迟中的较高值，只有一端上报时使用该值">连线延迟 · ms</button>
</header>
 <div className="mapwindow"><div className="mapscroll" onScroll={()=>setHover('')} onMouseLeave={()=>setHover('')}>
 <div ref={surface} className="surface" style={{minWidth:width,height}}>
 <svg aria-hidden="true" className="absolute inset-0 size-full">
 {branches.map(([a,b])=><line key={'host-'+b} x1={left(a)} y1={top(a)} x2={left(b)} y2={top(b)} stroke="#bca5ff" strokeOpacity=".7" strokeDasharray="3 5"/>)}
 {edges.map(([a,b])=>{
  const lit=focus===a||focus===b
  if(ips.length>48&&a!==0&&!lit)return null
  const rate=rates[ips[b]];const speed=rate?rate.up+rate.down:0;const flow=a===0&&(speed>1024||moving.includes(ips[b]));const solid=a!==0||status(b)===1
  return <g key={a+'-'+b}><line x1={left(a)} y1={top(a)} x2={left(b)} y2={top(b)}
   stroke={weights&&weight(a,b)?tint(weight(a,b)):lit?'#9af5ec':a?'#6cabc8':solid?'#58cbd3':'#8195ae'} strokeDasharray={flow?'5 8':solid?'':'3 6'}
   className={flow?'flowing':undefined} strokeWidth={flow?2+Math.min(3,speed/5e6):lit?1.8:1.1} opacity={lit?.96:focus>=0?.12:a?.38:.52}/>
  <line x1={left(a)} y1={top(a)} x2={left(b)} y2={top(b)} stroke="transparent" strokeWidth="10"><title>{describe(ips[a],ips[b])+'\n'+describe(ips[b],ips[a])}</title></line></g>
 })}
 {tags.map(({a,b,x,y,us})=><g key={'rtt-'+a+'-'+b} transform={'translate('+x+','+y+')'} className="edge-weight">
 <title>{describe(ips[a],ips[b])+'\n'+describe(ips[b],ips[a])}</title>
 <rect x="-20" y="-9" width="40" height="18" rx="6" fill="#0b192b" stroke={tint(us)} strokeOpacity=".46"/>
 <text textAnchor="middle" y="4" fill={tint(us)} style={{font:'600 11px Consolas,monospace'}}>{us<100?'<0.1':us<10000?(us/1000).toFixed(1):Math.round(us/1000)}</text>
 </g>)}
 </svg>
 {ips.map((ip,i)=><button key={ip} type="button" aria-pressed={ip===selected} className={'dot p'+status(i)}
   style={{left:left(i),top:top(i)}} aria-label={ip+' '+(i?labels[status(i)]:'本机')}
   onMouseEnter={e=>reveal(e.currentTarget,ip)} onMouseLeave={()=>setHover('')} onFocus={e=>reveal(e.currentTarget,ip)} onBlur={()=>setHover('')}
   onClick={e=>{reveal(e.currentTarget,ip);if(i)onSelect?.(ip)}} onKeyDown={e=>{if(e.key==='Escape')setHover('')}}><i/></button>)}
 {leaves.map((d,i)=>{
 const key='host:'+d.gateway+'|'+d.ip
 return <button key={key} className={'dot '+(d.network?'prefix':'subnet')+(d.recent?' recent':'')} style={{left:left(ips.length+i),top:top(ips.length+i)}} aria-label={(d.network?'子网 ':'子网设备 ')+d.ip+' 经 '+d.gateway}
 onMouseEnter={e=>reveal(e.currentTarget,key)} onMouseLeave={()=>setHover('')} onFocus={e=>reveal(e.currentTarget,key)} onBlur={()=>setHover('')} onKeyDown={e=>{if(e.key==='Escape')setHover('')}}><i/></button>})}
 {!peers.length&&!leaves.length&&<div className="empty">等待其他设备加入</div>}
 </div></div>
 {host&&<aside role="tooltip" style={{left:tip.x,top:tip.y}}>
 <strong>{host.ip}</strong><em>{host.network?'子网':'子网设备'}</em>
 {host.real!==host.ip&&<p>真实地址 <code>{host.real}</code></p>}
 {host.dns&&<p className="break-all">{host.dns}</p>}
 <p>网关 <code>{host.gateway}</code></p>
 <p className="break-all">{host.policy}</p>
 <p>{host.network?(host.gateway===model.LocalIP?'本机共享':'已接入'):host.recent?'近 5 分钟有响应':'已配置 · 暂无响应记录'}</p></aside>}
 {focus>=0&&<aside role="tooltip" style={{left:tip.x,top:tip.y}}>
 <strong>{hover}</strong><em>{peer?labels[status(focus)]:'本机'}</em>
 {(peer?.Note||peer?.Nickname||(!peer&&model.Nickname))&&<p className="break-all">{peer?peer.Note||peer.Nickname:model.Nickname}</p>}
 {peer?<><p>往返延迟 · ms</p><p>本机发起 / 对方发起 <code>{ms(sample(ips[0],hover))} / {ms(sample(hover,ips[0]))}</code></p>
 <p>UDP 端点 <code>{peer.Endpoint||'未知'}</code></p>
 <p>握手 <code>{peer.Handshake?new Date(peer.Handshake*1000).toLocaleString('zh-CN',{hour12:false}):'尚无记录'}</code></p>
 <p>发送 / 接收 <code>{peer.Measured?bytes(peer.Tx)+' / '+bytes(peer.Rx):'暂无统计'}</code></p>{rates[hover]&&<p>实时 ↑ ↓ <code>{bytes(rates[hover].up)}/s · {bytes(rates[hover].down)}/s</code></p>}</>:<p>本机对端 <code>{peers.length} 台</code></p>}
 </aside>}
 </div>
 <footer>{['本机','近期握手','等待握手','握手过期'].map((v,i)=><span key={v} className={'p'+[3,1,0,2][i]}><i/>{v}</span>)}{subnets>0&&<span className="prefix"><i/>子网</span>}{count>0&&<span className="subnet"><i/>子网设备{count>32?'（显示前 32 台）':''}</span>}<small>{weights?'线值取较高 RTT（ms）· 悬停看双向':'悬停节点或连线查看延迟'}</small></footer>
</section>
}
