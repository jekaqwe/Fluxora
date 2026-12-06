import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { UserRound, MessageCircle, Send, Sparkles, X } from "lucide-react";

type Message = { role: "assistant" | "user"; text: string };

async function readAIResponse(response: Response): Promise<any> {
  const raw = await response.text();
  let data: any = null;
  try {
    data = raw ? JSON.parse(raw) : null;
  } catch {
    throw new Error(
      response.ok
        ? "Сервер вернул некорректный ответ. Попробуй ещё раз."
        : `Ошибка сервера (HTTP ${response.status}).`,
    );
  }
  if (!response.ok)
    throw new Error(data?.error || `Ошибка сервера (HTTP ${response.status}).`);
  if (!data || typeof data !== "object")
    throw new Error("Сервер вернул пустой ответ. Попробуй ещё раз.");
  return data;
}

export default function FluxoraAI() {
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState("");
  const [messages, setMessages] = useState<Message[]>([
    {
      role: "assistant",
      text: "Привет… 💜 Рада тебя видеть! Чем я могу помочь?",
    },
  ]);
  const [pending, setPending] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const [hasUnread, setHasUnread] = useState(false);
  const messagesRef = useRef<HTMLDivElement>(null);
  const chatOpenRef = useRef(open);

  const markFluxaraRead = async () => {
    try {
      await fetch("/api/ai/chat/read", {
        method: "POST",
        credentials: "include",
      });
      setHasUnread(false);
      window.dispatchEvent(new Event("fluxora:notifications-updated"));
    } catch {}
  };
  const refreshFluxaraUnread = async () => {
    try {
      const response = await fetch("/api/notifications", {
        credentials: "include",
      });
      if (!response.ok) return;
      const data = await response.json();
      const unread =
        Array.isArray(data.items) &&
        data.items.some(
          (item: any) =>
            (item.type === "ai_message" || item.type === "ai_reminder") &&
            !item.readAt,
        );
      setHasUnread(Boolean(unread));
    } catch {}
  };

  useEffect(() => {
    void refreshFluxaraUnread();
    const refresh = () => void refreshFluxaraUnread();
    window.addEventListener("fluxora:notifications-server-updated", refresh);
    window.addEventListener("fluxora:notifications-updated", refresh);
    return () => {
      window.removeEventListener(
        "fluxora:notifications-server-updated",
        refresh,
      );
      window.removeEventListener("fluxora:notifications-updated", refresh);
    };
  }, []);

  useEffect(() => {
    chatOpenRef.current = open;
    if (open) void markFluxaraRead();
  }, [open]);

  useEffect(() => {
    const timer = window.setInterval(
      async () => {
        try {
          const response = await fetch("/api/ai/chat/reminder", {
            method: "POST",
            credentials: "include",
            headers: { Accept: "application/json" },
          });
          if (!response.ok) return;
          const data = await response.json();
          if (data.created) {
            if (chatOpenRef.current) {
              setMessages((old) => [
                ...old,
                { role: "assistant", text: data.message },
              ]);
              void markFluxaraRead();
            } else {
              setHasUnread(true);
              void refreshFluxaraUnread();
            }
          }
        } catch {}
      },
      60 * 60 * 1000,
    );
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!open) return;
    const container = messagesRef.current;
    if (!container) return;
    container.scrollTo({ top: container.scrollHeight, behavior: "smooth" });
  }, [open, messages, pending]);

  useEffect(() => {
    if (!open || loaded) return;
    let active = true;
    fetch("/api/ai/chat", {
      method: "GET",
      credentials: "include",
      headers: { Accept: "application/json" },
    })
      .then(async (r) => {
        const data = await readAIResponse(r);
        return data;
      })
      .then((data) => {
        if (active && Array.isArray(data.messages) && data.messages.length)
          setMessages(
            data.messages.map((m: any) => ({ role: m.role, text: m.content })),
          );
      })
      .catch((e) => {
        if (active) setError(e.message || "Не удалось загрузить историю");
      })
      .finally(() => {
        if (active) setLoaded(true);
      });
    return () => {
      active = false;
    };
  }, [open, loaded]);

  const send = async (question: string) => {
    const text = question.trim();
    if (!text || pending) return;
    setInput("");
    setError("");
    setMessages((old) => [...old, { role: "user", text }]);
    setPending(true);
    try {
      const response = await fetch("/api/ai/chat", {
        method: "POST",
        credentials: "include",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({ message: text }),
      });
      const data = await readAIResponse(response);

      setMessages((old) => [...old, { role: "assistant", text: data.answer }]);
      await markFluxaraRead();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось связаться с Флюксара",
      );
    } finally {
      setPending(false);
    }
  };
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void send(input);
  };
  return (
    <>
      <button
        className={"fluxora-ai-launcher" + (open ? " is-open" : "")}
        onClick={() => setOpen((v) => (pending ? true : !v))}
        aria-label="Открыть Флюксара"
      >
        <span className="ai-orbit">
          <Sparkles size={20} />
        </span>
        <span className="ai-launcher-copy">
          <strong>Флюксара</strong>
          <small>Финансовая помощница Fluxora</small>
        </span>
        {open ? <X size={17} /> : <MessageCircle size={18} />}
        {!open && hasUnread && (
          <i
            className="fluxora-ai-unread-dot"
            aria-label="Новое сообщение от Флюксары"
          />
        )}
      </button>
      {open && (
        <section
          className="fluxora-ai-window"
          aria-label="Диалог с финансовым помощником"
        >
          <header className="fluxora-ai-header">
            <div className="ai-avatar">
              <UserRound size={21} />
              <i />
            </div>
            <div>
              <strong>Флюксара</strong>
              <small>
                <span /> Qwen 3.5 9B · финансовая помощница
              </small>
            </div>
            <button onClick={() => setOpen(false)} aria-label="Закрыть">
              <X size={18} />
            </button>
          </header>
          <div className="fluxora-ai-context">
            <Sparkles size={14} /> Флюксара анализирует твои финансы
          </div>
          <div className="fluxora-ai-messages" ref={messagesRef}>
            {messages.map((m, i) => (
              <div key={i} className={"fluxora-ai-message " + m.role}>
                <span>
                  {m.role === "assistant" ? <UserRound size={14} /> : "Вы"}
                </span>
                <p>{m.text}</p>
              </div>
            ))}
            {pending && (
              <div className="fluxora-ai-message assistant">
                <span>
                  <UserRound size={14} />
                </span>
                <p className="fluxora-ai-typing">
                  <span>Анализирую данные</span>
                  <span
                    className="fluxora-ai-typing-dots"
                    aria-label="Флюксара думает"
                  >
                    <i />
                    <i />
                    <i />
                  </span>
                </p>
              </div>
            )}
          </div>
          {error && (
            <div className="fluxora-ai-error" role="alert">
              {error}
            </div>
          )}
          <div className="fluxora-ai-prompts">
            <span>Быстрые вопросы</span>
            <div>
              {[
                "Сколько я потратил в этом месяце?",
                "Какие категории расходов самые большие?",
                "Как изменились мои расходы?",
              ].map((q) => (
                <button key={q} disabled={pending} onClick={() => void send(q)}>
                  {q}
                </button>
              ))}
            </div>
          </div>
          <form className="fluxora-ai-input" onSubmit={submit}>
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder="Спроси о своих финансах…"
              aria-label="Сообщение помощнику"
              disabled={pending}
            />
            <button
              type="submit"
              disabled={!input.trim() || pending}
              aria-label="Отправить"
            >
              <Send size={17} />
            </button>
          </form>
          <div className="fluxora-ai-disclaimer">
            Флюксара отвечает на основе данных твоего аккаунта.
          </div>
        </section>
      )}
    </>
  );
}
