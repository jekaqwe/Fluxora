import { useEffect, useState } from "react";
import { PageHeading, Panel } from "./ui";
import { Bell, Check, CheckCheck } from "lucide-react";
import "./Pure.css";

type Notification = {
  id: number;
  type: string;
  title: string;
  message: string;
  readAt?: string;
  createdAt: string;
  actionCompleted?: boolean;
};
export default function Notifications() {
  const [items, setItems] = useState<Notification[]>([]);
  const [unread, setUnread] = useState(0);
  const [error, setError] = useState("");
  const load = async () => {
    try {
      const r = await fetch("/api/notifications");
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось загрузить уведомления");
      setItems(d.items || []);
      setUnread(d.unread || 0);
      window.dispatchEvent(new Event("fluxora:notifications-updated"));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка уведомлений");
    }
  };
  useEffect(() => {
    void load();
    const handleServerUpdate = () => {
      void load();
    };
    window.addEventListener(
      "fluxora:notifications-server-updated",
      handleServerUpdate,
    );
    return () => {
      window.removeEventListener(
        "fluxora:notifications-server-updated",
        handleServerUpdate,
      );
    };
  }, []);
  const read = async (id: number) => {
    try {
      const r = await fetch(`/api/notifications/${id}`, { method: "PATCH" });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось отметить уведомление");
      setItems((old) =>
        old.map((x) =>
          x.id === id ? { ...x, readAt: new Date().toISOString() } : x,
        ),
      );
      setUnread((n) => Math.max(0, n - 1));
      window.dispatchEvent(new Event("fluxora:notifications-updated"));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка");
    }
  };
  const acceptFamilyInvite = async (id: number) => {
    try {
      const r = await fetch(`/api/notifications/${id}/accept`, {
        method: "POST",
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось принять приглашение");
      setItems((old) =>
        old.map((item) =>
          item.id === id
            ? {
                ...item,
                actionCompleted: true,
                readAt: item.readAt || new Date().toISOString(),
              }
            : item,
        ),
      );
      setUnread((n) =>
        Math.max(
          0,
          n - (items.find((item) => item.id === id && !item.readAt) ? 1 : 0),
        ),
      );
      setError("");
      window.dispatchEvent(new Event("fluxora:notifications-updated"));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка принятия приглашения");
    }
  };
  const readAll = async () => {
    try {
      const r = await fetch("/api/notifications/read-all", { method: "POST" });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось отметить уведомления");
      setItems((old) =>
        old.map((x) => ({
          ...x,
          readAt: x.readAt || new Date().toISOString(),
        })),
      );
      setUnread(0);
      window.dispatchEvent(new Event("fluxora:notifications-updated"));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка");
    }
  };
  return (
    <div className="pure-page">
      <PageHeading
        title="Уведомления"
        subtitle={`Непрочитанных: ${unread}`}
        action={
          <button
            className="pure-button"
            disabled={!unread}
            onClick={() => void readAll()}
          >
            <CheckCheck size={15} />
            Прочитать все
          </button>
        }
      />
      <Panel title="Центр уведомлений">
        {items.length === 0 ? (
          <div className="empty-note">Пока уведомлений нет.</div>
        ) : (
          <div className="transaction-list">
            {items.map((item) => (
              <div
                className="transaction-row"
                key={item.id}
                style={{ opacity: item.readAt ? 0.6 : 1 }}
              >
                <span
                  className={`transaction-icon ${item.readAt ? "" : "mint"}`}
                >
                  <Bell size={16} />
                </span>
                <span className="transaction-copy">
                  <strong>{item.title}</strong>
                  {item.type === "family_invite" && item.actionCompleted && (
                    <small style={{ display: "block" }}>
                      Приглашение принято
                    </small>
                  )}
                  <small>
                    {item.message} ·{" "}
                    {new Date(item.createdAt).toLocaleString("ru-RU")}
                  </small>
                </span>
                {item.type === "family_invite" && !item.actionCompleted && (
                  <button
                    className="pure-button"
                    onClick={() => void acceptFamilyInvite(item.id)}
                  >
                    Принять
                  </button>
                )}
                {!item.readAt && (
                  <button
                    className="pure-button ghost"
                    aria-label="Прочитать"
                    onClick={() => void read(item.id)}
                  >
                    <Check size={14} />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </Panel>
      {error && (
        <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
          {error}
        </p>
      )}
    </div>
  );
}
