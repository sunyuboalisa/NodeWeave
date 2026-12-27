// node --experimental-strip-types --test topologyLayout.test.mjs
import test from 'node:test'
import assert from 'node:assert/strict'
import {layout} from './topologyLayout.ts'
test('mesh stays fixed as the subnet becomes active',()=>{
 const edges=[[0,1],[0,2],[1,2]]
 const base=layout(3,edges,[])
 const full=layout(3,edges,[[2,3],[1,4],[3,5]])
 assert.deepEqual(full.slice(0,3),base)
 assert.deepEqual(base[0],{x:400,y:180})
 assert.ok(base[1].y<150&&base[2].y<150)
 assert.ok(full.every(p=>p.x>=64&&p.x<=736&&p.y>=46&&p.y<=314))
})
test('sparse, dense and single-gateway networks',()=>{
 for(const n of [1,2,3,5,10,17,40,65]){
   const edges=Array.from({length:n-1},(_,i)=>[0,i+1])
   for(const k of [0,2,12,32]){
     const branches=Array.from({length:k},(_,i)=>[n-1,n+i])
     const pts=layout(n,edges,branches)
     assert.equal(pts.length,n+k)
     assert.ok(pts.every(p=>p.x>0&&p.x<800&&p.y>0&&p.y<360))
     for(const [i,p] of pts.entries())for(const q of pts.slice(0,i))
       assert.ok(Math.hypot(p.x-q.x,p.y-q.y)>20,'spacing '+n+' / '+k)
   }
 }
})
