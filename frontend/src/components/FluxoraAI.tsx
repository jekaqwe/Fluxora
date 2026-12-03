import { useState } from "react";
import type { FormEvent } from "react";
import { Bot, MessageCircle, Send, Sparkles, X } from "lucide-react";
type Message = { role: "assistant" | "user"; text: string };
export default function FluxoraAI() {
 const [open,setOpen]=useState(false),[input,setInput]=useState("");
 const [messages,setMessages]=useState<Message[]>([{role:"assistant",text:"Привет! Я финансовый помощник Fluxora. Помогу разобраться в личных финансах, планировании бюджета, накоплениях и финансовой грамотности. Выбери тему или задай свой вопрос."}]);
 const answer=(question:string)=>{
  const q=question.toLowerCase(); let response:string;
  if(/эконом|сэконом|сократ|сберечь/.test(q)) response="Начни с анализа регулярных расходов: подписок, комиссий и повторяющихся покупок. Раздели траты на обязательные и необязательные, выбери одну категорию для оптимизации и установи комфортный недельный лимит. Не сокращай важные расходы на здоровье и безопасность.";
  else if(/накоп|подушк|резерв/.test(q)) response="Финансовую подушку обычно формируют постепенно. Сначала поставь цель в размере одного месяца обязательных расходов, затем двигайся к резерву на 3–6 месяцев. Храни резерв в доступном и низкорисковом месте, отдельно от денег на повседневные покупки.";
  else if(/бюджет|лимит|план/.test(q)) response="Попробуй простой цикл: запланируй обязательные расходы, определи сумму накоплений сразу после получения дохода, а оставшееся распредели на переменные категории. Проверяй план раз в неделю и корректируй лимиты по фактическим данным.";
  else if(/грамот|инфляц|процент|сложн/.test(q)) response="Базовые навыки финансовой грамотности: вести учёт, понимать полную стоимость кредита, сравнивать эффективные ставки, учитывать инфляцию и иметь резерв. Сложный процент означает, что доход начинает приносить новый доход, если его не изымать.";
  else response="Хорошая отправная точка: регулярно учитывать операции, сравнивать план с фактом и формировать резерв. Я могу подсказать принципы экономии, планирования бюджета, накоплений и финансовой грамотности. Для персонального анализа конкретных операций понадобится подключить серверную AI-модель и безопасную передачу агрегированных данных.";
  setMessages(old=>[...old,{role:"user",text:question},{role:"assistant",text:response}]);setInput("");
 };
 const submit=(event:FormEvent<HTMLFormElement>)=>{event.preventDefault();if(input.trim())answer(input.trim());};
 return <><button className={"fluxora-ai-launcher"+(open?" is-open":"")} onClick={()=>setOpen(v=>!v)} aria-label="Открыть финансового помощника"><span className="ai-orbit"><Sparkles size={20}/></span><span className="ai-launcher-copy"><strong>Fluxora AI</strong><small>Финансовый помощник</small></span>{open?<X size={17}/>:<MessageCircle size={18}/>}</button>
 {open&&<section className="fluxora-ai-window" aria-label="Диалог с финансовым помощником"><header className="fluxora-ai-header"><div className="ai-avatar"><Bot size={21}/><i/></div><div><strong>Fluxora AI</strong><small><span/> Помощник по личным финансам</small></div><button onClick={()=>setOpen(false)} aria-label="Закрыть"><X size={18}/></button></header>
 <div className="fluxora-ai-context"><Sparkles size={14}/> Помощь с бюджетом, накоплениями и финансовой грамотностью</div>
 <div className="fluxora-ai-messages">{messages.map((m,i)=><div key={i} className={"fluxora-ai-message "+m.role}><span>{m.role==="assistant"?<Bot size={14}/>:"Вы"}</span><p>{m.text}</p></div>)}</div>
 <div className="fluxora-ai-prompts"><span>Быстрые вопросы</span><div>{["Где можно сэкономить?","Как создать подушку?","Объясни финансовую грамотность"].map(q=><button key={q} onClick={()=>answer(q)}>{q}</button>)}</div></div>
 <form className="fluxora-ai-input" onSubmit={submit}><input value={input} onChange={e=>setInput(e.target.value)} placeholder="Спроси о своих финансах…" aria-label="Сообщение помощнику"/><button type="submit" disabled={!input.trim()} aria-label="Отправить"><Send size={17}/></button></form>
 <div className="fluxora-ai-disclaimer">Подсказки носят информационный характер и не являются индивидуальной инвестиционной рекомендацией.</div></section>}</>;
}
