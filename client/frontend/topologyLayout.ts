type Point={x:number;y:number}
function forceLayout(n:number,edges:number[][]):Point[]{
 
 // Deterministic seed keeps the graph steady while counters refresh.
 const pts=Array.from({length:n},(_,i)=>{
  const t=i*2.39996+.29, r=Math.sqrt(i/(n-1))
  return {x:400+340*Math.cos(t)*r,y:180+145*Math.sin(t)*r}
 })
 const k=Math.sqrt(720*300/n)
 for(let step=0;step<65;step++){
  const delta=pts.map(p=>({x:(400-p.x)*.06,y:(180-p.y)*.14}))
  function push(i:number,j:number,attract:boolean){
    const x=pts[i].x-pts[j].x,y=pts[i].y-pts[j].y,d=Math.max(Math.hypot(x,y),1)
    const w=attract?-d/k*.22:k*k/(d*d)*.19+Math.max(0,34-d)*.12
    delta[i].x+=x*w;delta[j].x-=x*w;delta[i].y+=y*w;delta[j].y-=y*w
  }
  for(let i=0;i<n;i++)for(let j=0;j<i;j++)push(i,j,false)
  for(const [i,j] of edges)push(i,j,true)
  pts.forEach((p,i)=>{
    if(i===0)return
    const {x,y}=delta[i],f=Math.min(.25,(65-step)*.15/Math.max(.01,Math.hypot(x,y)))
    p.x=Math.max(52,Math.min(748,p.x+x*f))
    p.y=Math.max(42,Math.min(318,p.y+y*f))
  })
 }
 const gap=Math.min(38,240/Math.sqrt(n)+7)
 const placed:Point[]=[]
 for(const p of pts){
   const free=(x:number,y:number)=>placed.every(q=>Math.abs(q.x-x)>=gap||Math.abs(q.y-y)>=gap)
   if(!free(p.x,p.y)){
     let best=Infinity, target=p
     for(let y=22;y<=340;y+=gap/2)for(let x=26;x<=775;x+=gap/2){
       const d=(x-p.x)**2+(y-p.y)**2
       if(d<best&&free(x,y)){best=d;target={x,y}}
     }
     Object.assign(p,target)
   }
   placed.push(p)
 }
 return pts
}
// Keep the mesh independent of short-lived subnet observations.
export function layout(n:number,edges:number[][],branches:number[][]):Point[]{
 if(n+branches.length>60)return forceLayout(n+branches.length,[...edges,...branches])
 const pts:Point[]=[{x:400,y:180}]
 if(n===2)pts.splice(0,1,{x:250,y:180},{x:550,y:180})
 if(n===3)pts.push({x:232,y:96},{x:568,y:96})
 if(n>3&&n<=10){
   for(let i=0;i<n-1;i++){
     const t=2*Math.PI*i/(n-1)-Math.PI/2+(n%2?.34:0)
     pts.push({x:400+216*Math.cos(t),y:180+98*Math.sin(t)})
   }
 }
 if(n>10){
   const mesh=forceLayout(n,edges)
   for(const p of mesh.slice(1))pts.push({x:400+(p.x-400)*.83,y:180+(p.y-180)*.82})
 }
 const lines=edges.slice()
 const gap=Math.min(54,340/Math.sqrt(n+branches.length))
 const clearance=(p:Point,a:Point,b:Point)=>{
   const dx=b.x-a.x,dy=b.y-a.y
   const t=Math.max(0,Math.min(1,((p.x-a.x)*dx+(p.y-a.y)*dy)/(dx*dx+dy*dy||1)))
   return Math.hypot(p.x-a.x-dx*t,p.y-a.y-dy*t)
 }
 const side=(a:Point,b:Point,c:Point)=>(b.x-a.x)*(c.y-a.y)-(b.y-a.y)*(c.x-a.x)
 for(const [parent,id] of branches){
   const root=pts[parent]
   const outward=Math.atan2(n===3&&parent<n?1.5*(180-root.y):root.y-180,root.x-400)
   let best=Infinity,chosen=root
   // Prefer short outward branches, bending around the frame and existing links.
   for(const length of [116,96,76,144,56,180,220,36,266,320,380]){
     for(let k=0;k<32;k++){
       const angle=outward+k*Math.PI/16
       const p={x:root.x+length*Math.cos(angle),y:root.y+length*Math.sin(angle)}
       if(p.x<64||p.x>736||p.y<46||p.y>314)continue
       let cost=Math.abs(length-116)+38*(1-Math.cos(angle-outward))
       cost+=Math.max(0,80-Math.min(p.y,360-p.y))*1.6
       cost+=Math.max(0,106-Math.min(p.x,800-p.x))
       if(cost>=best)continue
       for(let i=0;i<pts.length&&cost<best;i++){
         if(i===parent)continue
         const q=pts[i]
         cost+=Math.max(0,gap-Math.hypot(q.x-p.x,q.y-p.y))*60
         cost+=Math.max(0,Math.min(31,gap*.65)-clearance(q,root,p))*15
       }
       for(const [a,b] of lines){
         if(cost>=best)break
         const u=pts[a],v=pts[b]
         if(side(root,p,u)*side(root,p,v)<0&&side(u,v,root)*side(u,v,p)<0)cost+=200
         cost+=Math.max(0,26-clearance(p,u,v))*8
       }
       if(cost<best){best=cost;chosen=p}
     }
   }
   pts.push(chosen)
   lines.push([parent,id])
 }
 return pts
}

