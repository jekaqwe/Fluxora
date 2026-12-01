import { useEffect, useState } from "react";
import {
  UserRound,
  ShieldCheck,
  Bell,
  Palette,
  Eye,
  Link2,
  LockKeyhole,
  MonitorSmartphone,
  LogOut,
} from "lucide-react";
import { PageHeading, Panel } from "./ui";
import "./Pure.css";
type ProfileField = "firstName" | "lastName" | "username";
type UserProfile = {
  firstName: string;
  lastName: string;
  username: string;
  email: string;
  firstNameAvailableAt: string | null;
  lastNameAvailableAt: string | null;
  usernameAvailableAt: string | null;
};
type ProfileDraft = Pick<UserProfile, ProfileField>;
type Session = {
  id: number;
  createdAt: string;
  expiresAt: string;
  current: boolean;
};
const sections = [
  { id: "account", label: "Аккаунт", Icon: UserRound },
  { id: "security", label: "Безопасность", Icon: ShieldCheck },
  { id: "notifications", label: "Уведомления", Icon: Bell },
  { id: "appearance", label: "Оформление", Icon: Palette },
  { id: "privacy", label: "Приватность", Icon: Eye },
  { id: "integrations", label: "Интеграции", Icon: Link2 },
];
function Settings() {
  const [section, setSection] = useState("account");
  const [user, setUser] = useState<UserProfile | null>(null);
  const [draft, setDraft] = useState<ProfileDraft>({
    firstName: "",
    lastName: "",
    username: "",
  });
  const [savingField, setSavingField] = useState<ProfileField | null>(null);
  const [confirmField, setConfirmField] = useState<ProfileField | null>(null);
  const [profileMessage, setProfileMessage] = useState("");
  const [prefsError, setPrefsError] = useState("");
  const [integrationStatus, setIntegrationStatus] = useState<{
    s3: { configured: boolean; note: string };
    email: { configured: boolean; note: string };
  } | null>(null);
  const [integrationError, setIntegrationError] = useState("");
  const [profileError, setProfileError] = useState("");
  const [prefs, setPrefs] = useState(() => {
    try {
      return JSON.parse(localStorage.getItem("fluxora_preferences") || "{}");
    } catch {
      return {};
    }
  });
  const [theme, setTheme] = useState(
    localStorage.getItem("fluxora_theme") || "light",
  );
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [repeatNewPassword, setRepeatNewPassword] = useState("");
  const [passwordMessage, setPasswordMessage] = useState("");
  const [passwordError, setPasswordError] = useState("");
  const [savingPassword, setSavingPassword] = useState(false);
  const [deletePassword, setDeletePassword] = useState("");
  const [deleteConfirmation, setDeleteConfirmation] = useState("");
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  const [deleteMessage, setDeleteMessage] = useState("");
  const [sessions, setSessions] = useState<Session[]>([]);
  const [sessionError, setSessionError] = useState("");
  const [revokingSessions, setRevokingSessions] = useState(false);
  const [showEmailDevModal, setShowEmailDevModal] = useState(false);
  const deleteAccount = async () => {
    setDeleteError("");
    setDeleteMessage("");
    setDeleteBusy(true);
    try {
      const response = await fetch("/api/account/delete", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          password: deletePassword,
          confirmation: deleteConfirmation,
        }),
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось удалить аккаунт");
      setDeleteMessage(data.message || "Аккаунт удалён");
      setDeletePassword("");
      setDeleteConfirmation("");
      if (data.cleanupWarning || data.ledgerWarning) {
        window.alert(
          data.message ||
            "Аккаунт удалён, но требуется внимание к резервным копиям или файлам.",
        );
      }
      window.location.assign("/");
    } catch (error) {
      setDeleteError(
        error instanceof Error ? error.message : "Ошибка удаления аккаунта",
      );
    } finally {
      setDeleteBusy(false);
    }
  };
  const changePassword = async () => {
    setPasswordMessage("");
    setPasswordError("");
    if (newPassword !== repeatNewPassword) {
      setPasswordError("Новые пароли не совпадают");
      return;
    }
    if (newPassword === currentPassword) {
      setPasswordError("Новый пароль не должен совпадать с текущим");
      return;
    }
    setSavingPassword(true);
    try {
      const response = await fetch("/api/account/password", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ currentPassword, newPassword }),
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось изменить пароль");
      setPasswordMessage(data.message || "Пароль изменён");
      setCurrentPassword("");
      setNewPassword("");
      setRepeatNewPassword("");
    } catch (error) {
      setPasswordError(
        error instanceof Error ? error.message : "Ошибка смены пароля",
      );
    } finally {
      setSavingPassword(false);
    }
  };
  useEffect(() => {
    if (section !== "security") return;
    fetch("/api/account/sessions")
      .then((r) => {
        if (!r.ok) throw new Error("Не удалось загрузить сессии");
        return r.json();
      })
      .then(setSessions)
      .catch((e) => setSessionError(e.message));
  }, [section]);
  const revokeSession = async (id: number) => {
    setSessionError("");
    try {
      const r = await fetch(`/api/account/sessions/${id}`, {
        method: "DELETE",
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось завершить сессию");
      setSessions((old) => old.filter((s) => s.id !== id));
    } catch (e) {
      setSessionError(e instanceof Error ? e.message : "Ошибка сессии");
    }
  };
  const revokeOtherSessions = async () => {
    setRevokingSessions(true);
    setSessionError("");
    try {
      const r = await fetch("/api/account/sessions/revoke-others", {
        method: "POST",
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось завершить сессии");
      setSessions((old) => old.filter((s) => s.current));
    } catch (e) {
      setSessionError(e instanceof Error ? e.message : "Ошибка сессий");
    } finally {
      setRevokingSessions(false);
    }
  };
  useEffect(() => {
    fetch("/api/settings/preferences")
      .then((r) => {
        if (!r.ok) throw new Error("Не удалось загрузить настройки");
        return r.json();
      })
      .then((data) => {
        setTheme(data.theme || "light");
        document.documentElement.dataset.theme =
          data.theme === "auto"
            ? window.matchMedia("(prefers-color-scheme: dark)").matches
              ? "dark"
              : "light"
            : data.theme || "light";
        localStorage.setItem("fluxora_theme", data.theme || "light");
        const merged = {
          ...(data.notifications || {}),
          ...(data.privacy || {}),
        };
        setPrefs(merged);
        localStorage.setItem("fluxora_preferences", JSON.stringify(merged));
      })
      .catch((e) => console.error(e));
  }, []);
  useEffect(() => {
    if (section !== "integrations") return;
    setIntegrationError("");
    fetch("/api/settings/integrations")
      .then((r) => {
        if (!r.ok) throw new Error("Не удалось проверить настройки интеграций");
        return r.json();
      })
      .then(setIntegrationStatus)
      .catch((e) =>
        setIntegrationError(
          e instanceof Error ? e.message : "Ошибка проверки интеграций",
        ),
      );
  }, [section]);
  useEffect(() => {
    fetch("/api/profile")
      .then((r) => {
        if (!r.ok) throw new Error("Не удалось загрузить аккаунт");
        return r.json();
      })
      .then((data: UserProfile) => {
        setUser(data);
        setDraft({
          firstName: data.firstName,
          lastName: data.lastName,
          username: data.username,
        });
      })
      .catch((e) => console.error(e));
  }, []);
  const saveProfileField = async (field: ProfileField) => {
    setProfileError("");
    setProfileMessage("");
    setSavingField(field);
    try {
      const response = await fetch("/api/profile", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ [field]: draft[field] }),
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось сохранить изменения");
      setUser(data);
      setDraft({
        firstName: data.firstName,
        lastName: data.lastName,
        username: data.username,
      });
      setProfileMessage("Изменения сохранены");
    } catch (error) {
      setProfileError(
        error instanceof Error ? error.message : "Ошибка сохранения",
      );
    } finally {
      setSavingField(null);
    }
  };
  const cooldownText = (date: string | null) => {
    if (!date) return "Можно изменить";
    const remaining = new Date(date).getTime() - Date.now();
    if (remaining <= 0) return "Можно изменить";
    return (
      "Можно изменить: " +
      new Date(date).toLocaleString("ru-RU", {
        dateStyle: "short",
        timeStyle: "short",
      })
    );
  };
  const isCooling = (date: string | null) =>
    !!date && new Date(date).getTime() > Date.now();
  const toggle = async (key: string) => {
    const next = { ...prefs, [key]: !(prefs[key] ?? true) };
    setPrefs(next);
    localStorage.setItem("fluxora_preferences", JSON.stringify(next));
    setPrefsError("");
    const patch =
      section === "notifications"
        ? { notifications: { [key]: next[key] } }
        : { privacy: { [key]: next[key] } };
    try {
      const r = await fetch("/api/settings/preferences", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch),
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось сохранить настройку");
    } catch (e) {
      setPrefs(prefs);
      localStorage.setItem("fluxora_preferences", JSON.stringify(prefs));
      setPrefsError(
        e instanceof Error ? e.message : "Ошибка сохранения настроек",
      );
    }
  };
  const saveTheme = async (value: string) => {
    setTheme(value);
    localStorage.setItem("fluxora_theme", value);
    document.documentElement.dataset.theme =
      value === "auto"
        ? window.matchMedia("(prefers-color-scheme: dark)").matches
          ? "dark"
          : "light"
        : value;
    setPrefsError("");
    try {
      const r = await fetch("/api/settings/preferences", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ theme: value }),
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось сохранить тему");
    } catch (e) {
      setPrefsError(e instanceof Error ? e.message : "Ошибка сохранения темы");
    }
  };
  const isOn = (key: string) => prefs[key] ?? true;
  return (
    <div className="pure-page">
      <PageHeading
        title="Настройки"
        subtitle="Управляйте аккаунтом и параметрами Fluxora"
      />
      <div
        className="pure-grid two"
        style={{ gridTemplateColumns: "292.16px minmax(0,1fr)" }}
      >
        <Panel title="Разделы настроек" className="settings-sections-panel">
          <nav className="setting-nav">
            {sections.map(({ id, label, Icon }) => (
              <button
                key={id}
                className={section === id ? "active" : ""}
                onClick={() => setSection(id)}
              >
                <Icon size={15} />
                {label}
              </button>
            ))}
          </nav>
        </Panel>
        <Panel
          title={sections.find((s) => s.id === section)?.label || "Настройки"}
          subtitle="Параметры вашего аккаунта и приложения"
        >
          {section === "account" && (
            <>
              <div className="pure-grid two">
                {(["firstName", "lastName", "username"] as ProfileField[]).map(
                  (field) => {
                    const labels: Record<ProfileField, string> = {
                      firstName: "Имя",
                      lastName: "Фамилия",
                      username: "Логин",
                    };
                    const availableAt =
                      field === "firstName"
                        ? user?.firstNameAvailableAt
                        : field === "lastName"
                          ? user?.lastNameAvailableAt
                          : user?.usernameAvailableAt;
                    return (
                      <div className="setting-field" key={field}>
                        {labels[field]}
                        <input
                          value={draft[field]}
                          placeholder="Загрузка…"
                          onChange={(e) =>
                            setDraft((old) => ({
                              ...old,
                              [field]: e.target.value,
                            }))
                          }
                          disabled={!user || savingField !== null}
                        />
                        <small className="muted">
                          {cooldownText(availableAt || null)}
                        </small>
                        <button
                          type="button"
                          className="pure-button secondary"
                          style={{ marginTop: 8, alignSelf: "flex-start" }}
                          disabled={
                            !user ||
                            savingField !== null ||
                            isCooling(availableAt || null) ||
                            draft[field].trim() === "" ||
                            draft[field] === user[field]
                          }
                          onClick={() => setConfirmField(field)}
                        >
                          {savingField === field
                            ? "Сохранение…"
                            : "Сохранить " + labels[field].toLowerCase()}
                        </button>
                      </div>
                    );
                  },
                )}
                <div
                  className="setting-field"
                  style={{ gridColumn: "2", gap: 5 }}
                >
                  <span className="muted" style={{ fontSize: 11 }}>
                    Текущий email
                  </span>
                  <input
                    type="email"
                    value={user?.email || ""}
                    placeholder="Загрузка…"
                    readOnly
                    aria-label="Текущий email"
                    style={{
                      height: 36,
                      boxSizing: "border-box",
                      fontSize: 13,
                    }}
                  />
                  <button
                    type="button"
                    className="pure-button secondary"
                    style={{
                      marginTop: 8,
                      alignSelf: "flex-start",
                      position: "relative",
                      top: 8,
                    }}
                    onClick={() => setShowEmailDevModal(true)}
                  >
                    Изменить Email
                  </button>
                </div>
                {showEmailDevModal && (
                  <div
                    role="presentation"
                    onClick={() => setShowEmailDevModal(false)}
                    style={{
                      position: "fixed",
                      inset: 0,
                      zIndex: 1000,
                      background: "rgba(0,0,0,.65)",
                      display: "grid",
                      placeItems: "center",
                      padding: 20,
                    }}
                  >
                    <div
                      role="dialog"
                      aria-modal="true"
                      aria-labelledby="email-dev-title"
                      onClick={(e) => e.stopPropagation()}
                      style={{
                        width: "min(360px,100%)",
                        padding: 24,
                        borderRadius: 16,
                        background: "var(--panel, #171923)",
                        border: "1px solid var(--border, #343746)",
                        boxShadow: "0 20px 60px rgba(0,0,0,.4)",
                        textAlign: "center",
                      }}
                    >
                      <strong id="email-dev-title">Пока в разработке</strong>
                      <p
                        className="muted"
                        style={{ margin: "12px 0 18px", fontSize: 13 }}
                      >
                        Изменение email станет доступно позже.
                      </p>
                      <button
                        type="button"
                        className="pure-button"
                        onClick={() => setShowEmailDevModal(false)}
                      >
                        Понятно
                      </button>
                    </div>
                  </div>
                )}
              </div>
              {confirmField && (
                <div
                  role="presentation"
                  onClick={() => setConfirmField(null)}
                  style={{
                    position: "fixed",
                    inset: 0,
                    zIndex: 1100,
                    background: "rgba(0,0,0,.65)",
                    display: "grid",
                    placeItems: "center",
                    padding: 20,
                  }}
                >
                  <div
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="profile-confirm-title"
                    onClick={(e) => e.stopPropagation()}
                    style={{
                      width: "min(360px,100%)",
                      padding: 24,
                      borderRadius: 16,
                      background: "var(--panel, #171923)",
                      border: "1px solid var(--border, #343746)",
                      boxShadow: "0 20px 60px rgba(0,0,0,.4)",
                      textAlign: "center",
                    }}
                  >
                    <strong id="profile-confirm-title">
                      Подтвердить изменение?
                    </strong>
                    <p
                      className="muted"
                      style={{ margin: "12px 0 18px", fontSize: 13 }}
                    >
                      Изменить поле «
                      {
                        {
                          firstName: "Имя",
                          lastName: "Фамилия",
                          username: "Логин",
                        }[confirmField]
                      }
                      »?
                    </p>
                    <div
                      style={{
                        display: "flex",
                        justifyContent: "center",
                        gap: 10,
                      }}
                    >
                      <button
                        type="button"
                        className="pure-button secondary"
                        onClick={() => setConfirmField(null)}
                      >
                        Отмена
                      </button>
                      <button
                        type="button"
                        className="pure-button"
                        disabled={savingField !== null}
                        onClick={() => {
                          const field = confirmField;
                          setConfirmField(null);
                          void saveProfileField(field);
                        }}
                      >
                        Подтвердить
                      </button>
                    </div>
                  </div>
                </div>
              )}
              {profileError && (
                <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
                  {profileError}
                </p>
              )}
              {profileMessage && (
                <p role="status" style={{ color: "#86efac", fontSize: 12 }}>
                  {profileMessage}
                </p>
              )}
              <div className="empty-note">
                Имя, фамилия и логин изменяются независимо друг от друга. Для
                каждого поля действует отдельное ограничение: один раз в 14
                дней.
              </div>
            </>
          )}
          {section === "security" && (
            <>
              <div className="toggle-row">
                <span>
                  <strong>Пароль</strong>
                  <br />
                  <small className="muted">
                    Для смены подтвердите текущий пароль
                  </small>
                </span>
                <LockKeyhole size={18} />
              </div>
              <label className="setting-field">
                Текущий пароль
                <input
                  type="password"
                  autoComplete="current-password"
                  value={currentPassword}
                  onChange={(e) => setCurrentPassword(e.target.value)}
                />
              </label>
              <label className="setting-field">
                Новый пароль
                <input
                  type="password"
                  autoComplete="new-password"
                  minLength={8}
                  maxLength={72}
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  placeholder="От 8 до 72 символов"
                />
              </label>
              <label className="setting-field">
                Повторите новый пароль
                <input
                  type="password"
                  autoComplete="new-password"
                  minLength={8}
                  maxLength={72}
                  value={repeatNewPassword}
                  onChange={(e) => setRepeatNewPassword(e.target.value)}
                  placeholder="Повторите новый пароль"
                />
              </label>
              <button
                type="button"
                className="pure-button"
                disabled={
                  savingPassword ||
                  !currentPassword ||
                  newPassword.length < 8 ||
                  newPassword.length > 72 ||
                  !repeatNewPassword
                }
                onClick={changePassword}
              >
                {savingPassword ? "Сохранение…" : "Изменить пароль"}
              </button>
              {passwordError && (
                <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
                  {passwordError}
                </p>
              )}
              {passwordMessage && (
                <p role="status" style={{ color: "#86efac", fontSize: 12 }}>
                  {passwordMessage}
                </p>
              )}
              <p className="muted" style={{ fontSize: 10 }}>
                Пароль хранится в базе только в виде bcrypt-хеша.
              </p>
              <div style={{ marginTop: 18 }}>
                <div
                  className="form-row"
                  style={{ justifyContent: "space-between" }}
                >
                  <strong>Активные сессии</strong>
                  <button
                    className="pure-button ghost"
                    disabled={revokingSessions || sessions.length < 2}
                    onClick={() => void revokeOtherSessions()}
                  >
                    <LogOut size={14} />
                    Завершить остальные
                  </button>
                </div>
                {sessions.map((s) => (
                  <div className="member-row" key={s.id}>
                    <div className="transaction-icon">
                      <MonitorSmartphone size={16} />
                    </div>
                    <div className="member-copy">
                      <strong>
                        {s.current ? "Текущая сессия" : "Активная сессия"}
                      </strong>
                      <small>
                        Создана: {new Date(s.createdAt).toLocaleString("ru-RU")}{" "}
                        · Истекает:{" "}
                        {new Date(s.expiresAt).toLocaleDateString("ru-RU")}
                      </small>
                    </div>
                    {!s.current && (
                      <button
                        className="pure-button ghost"
                        onClick={() => void revokeSession(s.id)}
                      >
                        Завершить
                      </button>
                    )}
                  </div>
                ))}
                {sessionError && (
                  <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
                    {sessionError}
                  </p>
                )}
              </div>
              <div
                className="empty-note"
                style={{ marginTop: 18, borderColor: "#a33" }}
              >
                <strong>Удаление аккаунта</strong>
                <p>
                  Личные данные, счета, операции и файлы будут удалены из
                  активной системы. Семейные операции сохранятся с обезличенным
                  автором. Резервные копии могут хранить данные до 7 дней.
                </p>
                <label className="setting-field">
                  Подтвердите текущим паролем
                  <input
                    type="password"
                    autoComplete="current-password"
                    value={deletePassword}
                    onChange={(e) => setDeletePassword(e.target.value)}
                  />
                </label>
                <label className="setting-field">
                  Введите DELETE для подтверждения
                  <input
                    value={deleteConfirmation}
                    onChange={(e) => setDeleteConfirmation(e.target.value)}
                    placeholder="DELETE"
                  />
                </label>
                <button
                  type="button"
                  className="pure-button"
                  style={{
                    background: "#dc2626",
                    borderColor: "#dc2626",
                    color: "#fff",
                  }}
                  disabled={
                    deleteBusy ||
                    !deletePassword ||
                    deleteConfirmation !== "DELETE"
                  }
                  onClick={() => void deleteAccount()}
                >
                  {deleteBusy ? "Удаление…" : "Безвозвратно удалить аккаунт"}
                </button>
                {deleteError && (
                  <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
                    {deleteError}
                  </p>
                )}
                {deleteMessage && (
                  <>
                    <p role="status">{deleteMessage}</p>
                    <button
                      type="button"
                      className="pure-button secondary"
                      onClick={() => window.location.reload()}
                    >
                      Вернуться ко входу
                    </button>
                  </>
                )}
              </div>
            </>
          )}
          {section === "notifications" && (
            <>
              {[
                [
                  "operations",
                  "Уведомления об операциях",
                  "Сообщать о новых доходах и расходах",
                ],
                [
                  "goals",
                  "Прогресс целей",
                  "Напоминать о важных этапах накоплений",
                ],
                [
                  "family",
                  "Семейные события",
                  "Получать обновления общего бюджета",
                ],
              ].map(([k, t, d]) => (
                <div className="toggle-row" key={k}>
                  <span>
                    <strong>{t}</strong>
                    <br />
                    <small className="muted">{d}</small>
                  </span>
                  <button
                    type="button"
                    aria-label={t}
                    aria-pressed={isOn(k)}
                    className={`toggle ${isOn(k) ? "on" : ""}`}
                    onClick={() => toggle(k)}
                  />
                </div>
              ))}
            </>
          )}
          {section === "appearance" && (
            <>
              <div className="toggle-row">
                <span>
                  <strong>Тема оформления</strong>
                  <br />
                  <small className="muted">
                    Выберите внешний вид интерфейса
                  </small>
                </span>
              </div>
              <div className="filter-pills" style={{ marginTop: 16 }}>
                {["light", "dark", "auto"].map((t) => (
                  <button
                    key={t}
                    className={`filter-pill ${theme === t ? "active" : ""}`}
                    onClick={() => void saveTheme(t)}
                  >
                    {t === "light" ? "Светлая" : t === "dark" ? "Тёмная" : "Системная"}
                  </button>
                ))}
              </div>
              <p className="muted" style={{ fontSize: 10, marginTop: 12 }}>
                Тема и параметры сохраняются в аккаунте и синхронизируются между
                устройствами.
              </p>
            </>
          )}
          {section === "privacy" && (
            <>
              {[
                [
                  "profile",
                  "Публичный профиль",
                  "Разрешить другим видеть имя и достижения",
                ],
                ["achievements", "Достижения", "Показывать полученные награды"],
                [
                  "activity",
                  "Активность",
                  "Показывать события в ленте профиля",
                ],
              ].map(([k, t, d]) => (
                <div className="toggle-row" key={k}>
                  <span>
                    <strong>{t}</strong>
                    <br />
                    <small className="muted">{d}</small>
                  </span>
                  <button
                    type="button"
                    aria-label={t}
                    aria-pressed={isOn(k)}
                    className={`toggle ${isOn(k) ? "on" : ""}`}
                    onClick={() => toggle(k)}
                  />
                </div>
              ))}
              <div className="empty-note" style={{ marginTop: 14 }}>
                Финансовые суммы и история операций не публикуются в профиле.
              </div>
            </>
          )}
          {prefsError && (
            <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
              {prefsError}
            </p>
          )}
          {section === "integrations" && (
            <div className="pure-grid two">
              <div className="empty-note">
                <strong>REG.RU S3</strong>
                <p
                  style={{
                    margin: "8px 0",
                    color: integrationStatus?.s3.configured
                      ? "#08a47f"
                      : "#e99a4c",
                  }}
                >
                  {!integrationStatus
                    ? "Проверка…"
                    : integrationStatus.s3.configured
                      ? "Переменные настроены"
                      : "Требуется настройка"}
                </p>
                <small>
                  {integrationStatus?.s3.note || "Проверка конфигурации…"}
                </small>
              </div>
              <div className="empty-note">
                <strong>Email / SMTP</strong>
                <p
                  style={{
                    margin: "8px 0",
                    color: integrationStatus?.email.configured
                      ? "#08a47f"
                      : "#e99a4c",
                  }}
                >
                  {!integrationStatus
                    ? "Проверка…"
                    : integrationStatus.email.configured
                      ? "Переменные настроены"
                      : "Требуется настройка"}
                </p>
                <small>
                  {integrationStatus?.email.note || "Проверка конфигурации…"}
                </small>
              </div>
              <p
                className="muted"
                style={{ gridColumn: "1 / -1", fontSize: 11 }}
              >
                Статус показывает только наличие переменных окружения. Реальная
                доступность S3 и доставка тестового письма проверяются отдельно.
                Настройка выполняется на сервере в корневом файле .env.
                Секретные ключи здесь не отображаются.
              </p>
              {integrationError && (
                <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
                  {integrationError}
                </p>
              )}
            </div>
          )}
        </Panel>
      </div>
    </div>
  );
}
export default Settings;
