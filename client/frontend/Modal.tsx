import {useEffect,useRef,type ReactNode} from 'react'
import {X} from 'lucide-react'
export function Modal({title,busy,close,children,compact=false}:{compact?:boolean;title:string;busy:boolean;close:()=>void;children:ReactNode}){
 const ref=useRef<HTMLDialogElement>(null)
 useEffect(()=>{const d=ref.current!;d.showModal();return()=>d.close()},[])
 return <dialog data-compact={compact} ref={ref} aria-label={title} onCancel={e=>{e.preventDefault();if(!busy)close()}} className="network-modal m-auto rounded-2xl p-6 w-[min(600px,92vw)] max-h-[85vh] shadow-xl text-slate-800 backdrop:bg-slate-950/40">
 <header className="flex items-center justify-between gap-3"><h2 className="text-lg font-semibold truncate">{title}</h2>
 <button aria-label="关闭" disabled={busy} onClick={close} className="rounded-md p-1 hover:bg-slate-100"><X size={19}/></button></header>
 <div className="modal-content">{children}</div></dialog>
}

