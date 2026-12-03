import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { Bot, MessageCircle, Send, Sparkles, X, LoaderCircle } from "lucide-react";

type Message = { role: "assistant" | "user"; text: string };

async function readAIResponse(response: Response): Promise<any> {
 const raw = await response.text();
 let data: any = null;
 try { data = raw ? JSON.parse(raw) : null; }
 catch { throw new Error(response.ok ? "Сервер вернул некорректный ответ. Попробуй ещё раз." : `Ошибка сервера (HTTP ${response.status}).`); }
 if (!response.ok) throw new Error(data?.error || `Ошибка сервера (HTTP ${response.status}).`);
 if (!data || typeof data !== "object") throw new Error("Сервер вернул пустой ответ. Попробуй ещё раз.");
 return data;
}

export default function FluxoraAI() {
 const [open,setOpen]=useState(false);
 const [input,setInput]=useState("");
 const [messages,setMessages]=useState<Message[]>([{role:"assistant",text:"Привет! Я Fluxora AI. Теперь я могу анализировать твои финансовые данные, операции, счета, бюджеты, цели и долги. Задай вопрос о своих финансах."}]);
 const [pending,setPending]=useState(false);
 const [loaded,setLoaded]=useState(false);
 const [error,setError]=useState("");

 useEffect(()=>{
  if(!open||loaded)return;
  let active=true;
  fetch("/api/ai/chat",{method:"GET",credentials:"include",headers:{Accept:"application/json"}})
   .then(async r=>{const data=await readAIResponse(r);return data;})
   .then(data=>{if(active&&Array.isArray(data.messages)&&data.messages.length)setMessages(data.messages.map((m:any)=>({role:m.role,text:m.content})));})
   .catch(e=>{if(active)setError(e.message||"Не удалось загрузить историю");})
   .finally(()=>{if(active)setLoaded(true);});
  return()=>{active=false;};
 },[open,loaded]);

 const send=async(question:string)=>{
  const text=question.trim();if(!text||pending)return;
  setInput("");setError("");setMessages(old=>[...old,{role:"user",text}]);setPending(true);
  try{
   const response=await fetch("/api/ai/chat",{method:"POST",credentials:"include",headers:{"Content-Type":"application/json","Accept":"application/json"},body:JSON.stringify({message:text})});
   const data=await readAIResponse(response);

   setMessages(old=>[...old,{role:"assistant",text:data.answer}]);
  }catch(e){setError(e instanceof Error?e.message:"Не удалось связаться с Fluxora AI");}
  finally{setPending(false);}
 };
 const submit=(event:FormEvent<HTMLFormElement>)=>{event.preventDefault();void send(input);};
 return <><button className={"fluxora-ai-launcher"+(open?" is-open":"")} onClick={()=>setOpen(v=>!v)} aria-label="Открыть финансового помощника"><span className="ai-orbit"><Sparkles size={20}/></span><span className="ai-launcher-copy"><strong>Fluxora AI</strong><small>Финансовый помощник</small></span>{open?<X size={17}/>:<MessageCircle size={18}/>}</button>
 {open&&<section className="fluxora-ai-window" aria-label="Диалог с финансовым помощником"><header className="fluxora-ai-header"><div className="ai-avatar"><Bot size={21}/><i/></div><div><strong>Fluxora AI</strong><small><span/> Qwen 3.5 9B · финансовый аналитик</small></div><button onClick={()=>setOpen(false)} aria-label="Закрыть"><X size={18}/></button></header>
 <div className="fluxora-ai-context"><Sparkles size={14}/> Анализ твоих финансовых данных</div>
 <div className="fluxora-ai-messages">{messages.map((m,i)=><div key={i} className={"fluxora-ai-message "+m.role}><span>{m.role==="assistant"?<Bot size={14}/>:"Вы"}</span><p>{m.text}</p></div>)}{pending&&<div className="fluxora-ai-message assistant"><span><Bot size={14}/></span><p className="fluxora-ai-typing"><LoaderCircle size={14}/> Анализирую данные…</p></div>}</div>
 {error&&<div className="fluxora-ai-error" role="alert">{error}</div>}
 <div className="fluxora-ai-prompts"><span>Быстрые вопросы</span><div>{["Сколько я потратил в этом месяце?","Какие категории расходов самые большие?","Как изменились мои расходы?"].map(q=><button key={q} disabled={pending} onClick={()=>void send(q)}>{q}</button>)}</div></div>
 <form className="fluxora-ai-input" onSubmit={submit}><input value={input} onChange={e=>setInput(e.target.value)} placeholder="Спроси о своих финансах…" aria-label="Сообщение помощнику" disabled={pending}/><button type="submit" disabled={!input.trim()||pending} aria-label="Отправить"><Send size={17}/></button></form>
 <div className="fluxora-ai-disclaimer">Ответы формируются ИИ на основе данных твоего аккаунта.</div></section>}</>;
}
