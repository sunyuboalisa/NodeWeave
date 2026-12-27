'use strict'
const el=id=>document.getElementById(id)
let session='',selected,original
el('host').textContent=location.host
function notice(text='',bad=false){el('notice').textContent=text;el('notice').className=bad?'error':''}
function clearSession(){session='';selected=original=null;el('editor').close();el('dashboard').hidden=el('logout').hidden=true;el('login').hidden=false;el('rooms').replaceChildren();el('policy').reset();el('auth').reset()}
async function api(path,data={},key=session){
 const res=await fetch(path,{method:'POST',redirect:'error',credentials:'omit',headers:{Authorization:'Bearer '+key,'Content-Type':'application/json'},body:JSON.stringify(data)})
 if(res.status===401)clearSession()
 if(!res.ok)throw Error(({400:'请检查输入格式和设备授权 ID',401:'凭据无效或会话已过期，请重新登录',403:'无权管理该网络，请刷新列表',409:'名称或网段冲突',410:'网络已移除，请刷新',412:'网络已更新，请刷新',422:'网段容量不足',429:'会话数已满，请稍后登录'})[res.status]||'操作失败，请检查服务器状态')
 if(res.status!==204)return res.json()
}
async function run(fn){
 notice();el('problem').textContent=''
 const disabled=[...document.querySelectorAll('button:enabled,input[type=file]')]
 disabled.forEach(b=>b.disabled=true)
 try{await fn()}catch(e){if(el('editor').open)el('problem').textContent=e.message;else notice(e.message,true)}
 finally{disabled.forEach(b=>b.disabled=false);check()}
}
async function login(raw){
 el('key').value=''
 if(raw.startsWith('NDA1-'))raw=atob(raw.slice(5).replaceAll('-','+').replaceAll('_','/'))
 const a=JSON.parse(raw).Credential
 if(!a||a.Address!==location.host||!/^[-_A-Za-z0-9]{43}$/.test(a.Token))throw Error('请使用本服务器的管理员文件或访问密钥')
 session=(await api('login',{},a.Token)).session
 el('login').hidden=true;el('dashboard').hidden=el('logout').hidden=false
 await refresh()
}
el('auth').onsubmit=e=>{e.preventDefault();run(()=>login(el('key').value.trim()))}
el('file').onchange=e=>{const f=e.target.files[0];e.target.value='';if(f)run(async()=>{if(f.size>4096)throw Error('管理员文件无效');await login(await f.text())})}
el('logout').onclick=()=>run(async()=>{try{await api('logout')}finally{clearSession()}})
el('refresh').onclick=()=>run(refresh)
function mode(){el('listLabel').hidden=el('mode').value!=='authorized';el('privateLabel').hidden=el('mode').value!=='private'}
el('mode').onchange=mode
async function refresh(){
 const d=await api('overview'),p=d.Policy
 original=p
 el('address').textContent=d.Address+'　·　已运行 '+Math.floor(d.Uptime/3600)+' 小时 '+Math.floor(d.Uptime/60)%60+' 分钟　·　每网最多 '+d.Capacity+' 台设备'
 el('networks').textContent=d.Networks.length
 for(const k of ['Members','Online'])el(k.toLowerCase()).textContent=d.Networks.reduce((s,n)=>s+n[k],0)
 el('mode').value=p.mode;el('limit').value=p.limit;el('allowed').value=(p.allowed||[]).join('\n');el('private').value=p.privateID||'';mode()
 el('rooms').replaceChildren();el('empty').hidden=!!d.Networks.length
 for(const n of d.Networks){
 const row=el('rooms').insertRow(),name=row.insertCell(),sub=document.createElement('small')
 name.textContent=n.Name;sub.textContent=n.CIDR;name.append(sub)
 row.insertCell().textContent=n.Online+' / '+n.Members
 row.insertCell().textContent=n.Capacity
 const last=row.insertCell()
 if(n.Legacy){const b=document.createElement('button');b.textContent='管理旧网络';b.onclick=()=>edit(n);last.append(b)}else last.textContent='创建者'
 }
}
el('policy').onsubmit=e=>{e.preventDefault();run(async()=>{
 if(!original)throw Error('请刷新后重试')
 const p={mode:el('mode').value,limit:Number(el('limit').value),allowed:[...new Set(el('allowed').value.trim().split(/\s+/).filter(Boolean))],privateID:el('private').value.trim()}
 await api('policy',p);await refresh();notice('创建策略已保存')
})}
function check(){el('destroy').disabled=!selected||el('confirm').value!==selected.Name}
function edit(n){
 selected=n;el('name').value=n.Name;el('cidr').value=n.CIDR;el('confirm').value='';el('problem').textContent=''
 el('warning').textContent='此操作不可恢复。请输入「'+n.Name+'」确认。'
 el('editor').querySelector('details').open=false;check();el('editor').showModal()
}
el('confirm').oninput=check
el('cancel').onclick=()=>el('editor').close()
function change(action){run(async()=>{
 const n=selected
 await api(action,{ID:n.ID,Code:n.Revision,PreviousName:n.Name,PreviousCIDR:n.CIDR,Name:el('name').value,CIDR:el('cidr').value,Confirm:el('confirm').value})
 el('editor').close();await refresh();notice(action==='update'?'网络已更新':'网络已销毁')
})}
el('change').onsubmit=e=>{e.preventDefault();change('update')}
el('destroy').onclick=()=>change('destroy')

