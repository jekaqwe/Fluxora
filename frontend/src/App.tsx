import { useEffect, useState } from "react";
import {
  Home,
  ArrowLeftRight,
  ChartNoAxesCombined,
  Target,
  Users,
  UserRound,
  Settings as SettingsIcon,
  LogOut,
  Menu,
  WalletCards,
  HandCoins,
  Bell,
  FileText,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  Sparkles,
  X,
  Smartphone,
} from "lucide-react";
import HomeScreen from "./screens/Home";
import Debts from "./screens/Debts";
import Notifications from "./screens/Notifications";
import Operations from "./screens/Operations";
import Accounts from "./screens/Accounts";
import Analytics from "./screens/Analytics";
import Goals from "./screens/Goals";
import Family from "./screens/Family";
import Profile from "./screens/Profile";
import Settings from "./screens/Settings";
import Report from "./screens/Report";
import Auth from "./screens/Auth";
import FluxoraAI from "./components/FluxoraAI";
import { ConfirmPopover } from "./screens/ui";
import logo from "./assets/fluxora-logo.png";
import "./App.css";

declare const __FLUXORA_BUILD_VERSION__: string;

type PageKey =
  | "home"
  | "operations"
  | "accounts"
  | "analytics"
  | "goals"
  | "debts"
  | "notifications"
  | "family"
  | "profile"
  | "settings"
  | "report";
const navigation = [
  { id: "home", label: "Главная", icon: Home },
  { id: "operations", label: "Операции", icon: ArrowLeftRight },
  { id: "accounts", label: "Счета", icon: WalletCards },
  { id: "analytics", label: "Аналитика", icon: ChartNoAxesCombined },
  { id: "debts", label: "Долги и кредиты", icon: HandCoins },
  { id: "goals", label: "Цели", icon: Target },
  { id: "family", label: "Семья", icon: Users },
  { id: "profile", label: "Профиль", icon: UserRound },
  { id: "notifications", label: "Уведомления", icon: Bell },
  { id: "settings", label: "Настройки", icon: SettingsIcon },
] as const;

function App() {
  const [currentPage, setCurrentPage] = useState<PageKey>(() => {
    const saved = localStorage.getItem("fluxora_current_page");
    return navigation.some((item) => item.id === saved) || saved === "report"
      ? (saved as PageKey)
      : "home";
  });
  const [isAuthenticated, setIsAuthenticated] = useState(false);
  const [showAndroidNotice, setShowAndroidNotice] = useState(() =>
    /Android/i.test(navigator.userAgent),
  );
  const [isCheckingAuth, setIsCheckingAuth] = useState(true);
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const [isSidebarExpanded, setIsSidebarExpanded] = useState(
    () => localStorage.getItem("fluxora_sidebar_expanded") !== "false",
  );
  const [unreadNotifications, setUnreadNotifications] = useState(0);
  const [achievementPopup, setAchievementPopup] = useState<any[]>([]);
  useEffect(() => {
    const onUnlocked = (event: Event) => {
      const detail = (event as CustomEvent<any[]>).detail;
      if (Array.isArray(detail) && detail.length) setAchievementPopup(detail);
    };
    window.addEventListener("fluxora:achievements-unlocked", onUnlocked);
    const check = async () => {
      try {
        const response = await fetch("/api/gamification", {
          credentials: "include",
          cache: "no-store",
        });
        if (!response.ok) return;
        const data = await response.json();
        if (Array.isArray(data.newlyUnlocked) && data.newlyUnlocked.length)
          window.dispatchEvent(
            new CustomEvent("fluxora:achievements-unlocked", {
              detail: data.newlyUnlocked,
            }),
          );
      } catch {}
    };
    void check();
    const timer = window.setInterval(check, 30000);
    const onFocus = () => {
      if (document.visibilityState === "visible") void check();
    };
    document.addEventListener("visibilitychange", onFocus);
    return () => {
      window.removeEventListener("fluxora:achievements-unlocked", onUnlocked);
      document.removeEventListener("visibilitychange", onFocus);
      window.clearInterval(timer);
    };
  }, []);
  const [showLogoutConfirmation, setShowLogoutConfirmation] = useState(false);
  const [premiumPromoOpen, setPremiumPromoOpen] = useState(false);
  const [showPremiumPromo] = useState(() => {
    const now = new Date();
    return now >= new Date(2026, 11, 3) && now < new Date(2026, 11, 15);
  });

  useEffect(() => {
    localStorage.setItem("fluxora_current_page", currentPage);
  }, [currentPage]);
  useEffect(() => {
    localStorage.setItem("fluxora_sidebar_expanded", String(isSidebarExpanded));
  }, [isSidebarExpanded]);
  useEffect(() => {
    const checkForUpdates = async () => {
      if (document.hidden) return;
      const activeElement = document.activeElement;
      const isEditing =
        activeElement instanceof HTMLElement &&
        activeElement.matches(
          "input, textarea, select, [contenteditable='true']",
        );
      if (isEditing) return;

      try {
        const response = await fetch(`/version.json?check=${Date.now()}`, {
          cache: "no-store",
        });
        if (!response.ok) return;
        const data = (await response.json()) as { version?: string };
        if (data.version && data.version !== __FLUXORA_BUILD_VERSION__) {
          window.location.reload();
        }
      } catch {
        // A temporary network error must not interrupt the current session.
      }
    };

    const interval = window.setInterval(checkForUpdates, 30000);
    const handleVisibilityChange = () => {
      if (!document.hidden) void checkForUpdates();
    };
    document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }, []);

  useEffect(() => {
    if (!isAuthenticated) {
      setUnreadNotifications(0);
      return;
    }
    const refreshUnread = () => {
      fetch("/api/notifications")
        .then((response) => (response.ok ? response.json() : null))
        .then((data) => {
          if (data && typeof data.unread === "number")
            setUnreadNotifications(data.unread);
        })
        .catch(() => {});
    };
    const source = new EventSource("/api/notifications/events");
    const syncNotificationViews = () => {
      refreshUnread();
      window.dispatchEvent(new Event("fluxora:notifications-server-updated"));
    };
    source.onopen = syncNotificationViews;
    source.addEventListener("notifications-updated", syncNotificationViews);
    refreshUnread();
    window.addEventListener("focus", refreshUnread);
    window.addEventListener("fluxora:notifications-updated", refreshUnread);
    return () => {
      source.removeEventListener(
        "notifications-updated",
        syncNotificationViews,
      );
      source.close();
      window.removeEventListener("focus", refreshUnread);
      window.removeEventListener(
        "fluxora:notifications-updated",
        refreshUnread,
      );
    };
  }, [isAuthenticated]);
  useEffect(() => {
    const initialize = async () => {
      try {
        const response = await fetch("/api/me", {
          credentials: "same-origin",
          cache: "no-store",
        });
        if (!response.ok) throw new Error("Unauthorized");
        await response.json();

        localStorage.removeItem("fluxora_theme");
        delete document.documentElement.dataset.theme;
        setIsAuthenticated(true);
      } catch {
        setIsAuthenticated(false);
      } finally {
        setIsCheckingAuth(false);
      }
    };

    void initialize();
  }, []);

  useEffect(() => {
    if (!isAuthenticated) return;

    const refreshInterval = 12 * 60 * 60 * 1000;
    const refreshSession = async () => {
      const performRefresh = async () => {
        const lastRefresh = Number(
          localStorage.getItem("fluxora_session_rotated_at") || "0",
        );
        if (
          Number.isFinite(lastRefresh) &&
          lastRefresh > 0 &&
          lastRefresh <= Date.now() &&
          Date.now() - lastRefresh < refreshInterval
        ) {
          return;
        }

        try {
          const response = await fetch("/api/auth/refresh", {
            method: "POST",
            credentials: "same-origin",
            cache: "no-store",
          });

          if (response.ok) {
            localStorage.setItem(
              "fluxora_session_rotated_at",
              String(Date.now()),
            );
            return;
          }

          if (response.status === 401) {
            // Another tab may have rotated the shared cookie first.
            const currentSession = await fetch("/api/me", {
              credentials: "same-origin",
              cache: "no-store",
            });
            if (currentSession.ok) {
              localStorage.setItem(
                "fluxora_session_rotated_at",
                String(Date.now()),
              );
            } else {
              setIsAuthenticated(false);
            }
          }
        } catch {
          // A temporary network error must not terminate a valid session.
        }
      };

      try {
        if (navigator.locks) {
          await navigator.locks.request(
            "fluxora-session-refresh",
            performRefresh,
          );
        } else {
          await performRefresh();
        }
      } catch {
        // Keep the current session if the browser cannot coordinate tabs.
      }
    };

    void refreshSession();
    const interval = window.setInterval(
      () => void refreshSession(),
      60 * 60 * 1000,
    );
    window.addEventListener("focus", refreshSession);

    return () => {
      window.clearInterval(interval);
      window.removeEventListener("focus", refreshSession);
    };
  }, [isAuthenticated]);

  const handleLogout = async () => {
    try {
      const response = await fetch("/api/logout", {
        method: "POST",
        credentials: "same-origin",
      });
      if (!response.ok) throw new Error("Logout failed");
      localStorage.setItem("fluxora_current_page", "home");
      localStorage.removeItem("fluxora_session_rotated_at");
      setCurrentPage("home");
      setIsAuthenticated(false);
      setIsMobileMenuOpen(false);
    } catch (error) {
      console.error("Ошибка выхода:", error);
      alert("Не удалось выйти из аккаунта. Попробуйте ещё раз.");
    }
  };
  const selectPage = (page: PageKey) => {
    setCurrentPage(page);
    setIsMobileMenuOpen(false);
  };

  useEffect(() => {
    if (!isMobileMenuOpen) return;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setIsMobileMenuOpen(false);
    };
    window.addEventListener("keydown", closeOnEscape);
    return () => {
      document.body.style.overflow = previousOverflow;
      window.removeEventListener("keydown", closeOnEscape);
    };
  }, [isMobileMenuOpen]);

  if (isCheckingAuth)
    return (
      <div className="auth-loading">
        <span className="loading-mark" />
      </div>
    );
  const androidNotice = showAndroidNotice ? (
    <aside
      className="android-compatibility-notice"
      role="status"
      aria-label="Информация о мобильной версии"
    >
      <span className="android-compatibility-icon">
        <Smartphone size={19} />
      </span>
      <span className="android-compatibility-copy">
        <strong>Fluxora пока не адаптирован для мобильных устройств</strong>
        <small>
          Сейчас приложение удобнее использовать на компьютере. Мобильная версия
          в разработке.
        </small>
      </span>
      <button
        type="button"
        className="android-compatibility-close"
        aria-label="Закрыть уведомление"
        onClick={() => setShowAndroidNotice(false)}
      >
        <X size={18} />
      </button>
    </aside>
  ) : null;

  if (!isAuthenticated)
    return (
      <>
        {androidNotice}
        <Auth onLogin={() => setIsAuthenticated(true)} />
      </>
    );

  let page;
  switch (currentPage) {
    case "home":
      page = <HomeScreen />;
      break;
    case "operations":
      page = <Operations />;
      break;
    case "accounts":
      page = <Accounts />;
      break;
    case "analytics":
      page = <Analytics />;
      break;
    case "goals":
      page = <Goals />;
      break;
    case "debts":
      page = <Debts />;
      break;
    case "notifications":
      page = <Notifications />;
      break;
    case "family":
      page = <Family />;
      break;
    case "profile":
      page = <Profile />;
      break;
    case "settings":
      page = <Settings />;
      break;
    case "report":
      page = <Report />;
      break;
  }

  return (
    <div
      className={`app-shell ${isSidebarExpanded ? "app-shell--sidebar-expanded" : ""}`}
    >
      {androidNotice}
      {isMobileMenuOpen && (
        <button
          className="sidebar-backdrop"
          type="button"
          aria-label="Закрыть меню"
          onClick={() => setIsMobileMenuOpen(false)}
        />
      )}
      <aside
        className={`app-sidebar ${isMobileMenuOpen ? "app-sidebar--open" : ""} ${isSidebarExpanded ? "app-sidebar--expanded" : ""}`}
      >
        <div className="sidebar-brand">
          <img src={logo} alt="Fluxora" />
          <span>Fluxora</span>
          <button
            type="button"
            className="sidebar-expand-toggle"
            aria-label={isSidebarExpanded ? "Свернуть меню" : "Раскрыть меню"}
            aria-expanded={isSidebarExpanded}
            onClick={() => setIsSidebarExpanded((expanded) => !expanded)}
          >
            {isSidebarExpanded ? (
              <ChevronLeft size={21} strokeWidth={2.2} />
            ) : (
              <ChevronRight size={21} strokeWidth={2.2} />
            )}
          </button>
        </div>
        <nav className="sidebar-nav" aria-label="Основная навигация">
          {navigation.map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              aria-label={label}
              aria-current={currentPage === id ? "page" : undefined}
              className={`sidebar-link ${currentPage === id ? "sidebar-link--active" : ""} ${id === "notifications" && unreadNotifications > 0 ? "sidebar-link--unread" : ""}`}
              onClick={() => selectPage(id)}
            >
              <Icon size={19} strokeWidth={1.9} />
              <span>{label}</span>
            </button>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <button
            type="button"
            aria-label="Репорт"
            aria-current={currentPage === "report" ? "page" : undefined}
            className={`sidebar-link ${currentPage === "report" ? "sidebar-link--active" : ""}`}
            onClick={() => selectPage("report")}
          >
            <FileText size={19} />
            <span>Репорт</span>
          </button>
          <button
            type="button"
            className="sidebar-link sidebar-logout"
            aria-label="Выход"
            onClick={() => setShowLogoutConfirmation(true)}
          >
            <LogOut size={19} />
            <span>Выход</span>
          </button>
        </div>
      </aside>
      {showLogoutConfirmation && (
        <ConfirmPopover
          title="Выйти из аккаунта?"
          message="Вы действительно хотите завершить текущий сеанс Fluxora?"
          confirmLabel="Выйти"
          onCancel={() => setShowLogoutConfirmation(false)}
          onConfirm={() => {
            setShowLogoutConfirmation(false);
            void handleLogout();
          }}
        />
      )}
      <main className="app-main">
        {showPremiumPromo && (
          <div className="premium-promo-wrap">
            <button
              type="button"
              className="premium-promo-banner"
              aria-expanded={premiumPromoOpen}
              onClick={() => setPremiumPromoOpen((open) => !open)}
            >
              <span className="premium-promo-icon">
                <Sparkles size={16} />
              </span>
              <span className="premium-promo-copy">
                <strong>Premium бесплатно с 7 по 14 декабря</strong>
                <small>Неделя полного доступа для всех пользователей</small>
              </span>
              <ChevronDown
                className={
                  premiumPromoOpen
                    ? "premium-promo-chevron is-open"
                    : "premium-promo-chevron"
                }
                size={18}
              />
            </button>
            {premiumPromoOpen && (
              <section
                className="premium-promo-popover"
                aria-label="Условия акции"
              >
                <button
                  type="button"
                  className="premium-promo-close"
                  aria-label="Закрыть"
                  onClick={() => setPremiumPromoOpen(false)}
                >
                  <X size={16} />
                </button>
                <span className="premium-promo-eyebrow">СТАРТ PREMIUM</span>
                <h3>Попробуйте Fluxora Premium бесплатно</h3>
                <p>
                  С 7 по 14 декабря 2026 года включительно всем пользователям
                  Fluxora открыт полный доступ к возможностям Premium без
                  оплаты.
                </p>
                <ul>
                  <li>AI-агент Флюксара</li>
                  <li>Расширенные лимиты счетов и продуктов</li>
                  <li>Семейные счета и больше финансовых целей</li>
                  <li>Дополнительная кастомизация интерфейса</li>
                  <li>Bank Sync - банковская синхронизация</li>
                </ul>
                <div className="premium-promo-footer">
                  <strong>После акции: 229 ₽ / месяц</strong>
                  <span>
                    Платная подписка начнет действовать с 15 декабря 2026 года.
                  </span>
                </div>
              </section>
            )}
          </div>
        )}
        <header className="mobile-header">
          <div className="mobile-header-brand">
            <img src={logo} alt="Fluxora" />
            <div>
              <strong>Fluxora</strong>
              <span>
                {currentPage === "report"
                  ? "Репорт"
                  : (navigation.find((item) => item.id === currentPage)
                      ?.label ?? "Главная")}
              </span>
            </div>
          </div>
        </header>
        {page}
      </main>
      <FluxoraAI />
      {achievementPopup.length > 0 && (
        <button
          className="global-achievement-backdrop"
          onClick={() => setAchievementPopup([])}
        >
          <section
            className="global-achievement-modal"
            role="dialog"
            aria-modal="true"
            onClick={(event) => event.stopPropagation()}
          >
            <button
              type="button"
              className="global-achievement-close"
              onClick={() => setAchievementPopup([])}
              aria-label="Закрыть"
            >
              <X size={18} />
            </button>
            <div className="global-achievement-icon">
              <Sparkles size={30} />
            </div>
            <span>НОВОЕ ДОСТИЖЕНИЕ</span>
            <h2>
              {achievementPopup.length === 1
                ? "Достижение открыто!"
                : "Новые достижения!"}
            </h2>
            {achievementPopup.map((item: any) => (
              <div className="global-achievement-item" key={item.key}>
                <strong>{item.title}</strong>
                <small>{item.description}</small>
                <b>+{item.xpAwarded} XP</b>
              </div>
            ))}
            <button
              type="button"
              className="pure-button global-achievement-ok"
              onClick={() => setAchievementPopup([])}
            >
              Отлично!
            </button>
          </section>
        </button>
      )}
      <nav className="mobile-bottom-nav" aria-label="Мобильная навигация">
        <button
          type="button"
          className={`mobile-nav-link ${currentPage === "home" ? "active" : ""}`}
          aria-current={currentPage === "home" ? "page" : undefined}
          onClick={() => selectPage("home")}
        >
          <Home size={20} />
          <span>Главная</span>
        </button>
        <button
          type="button"
          className={`mobile-nav-link ${currentPage === "operations" ? "active" : ""}`}
          aria-current={currentPage === "operations" ? "page" : undefined}
          onClick={() => selectPage("operations")}
        >
          <ArrowLeftRight size={20} />
          <span>Операции</span>
        </button>
        <button
          type="button"
          className={`mobile-nav-link ${currentPage === "accounts" ? "active" : ""}`}
          aria-current={currentPage === "accounts" ? "page" : undefined}
          onClick={() => selectPage("accounts")}
        >
          <WalletCards size={20} />
          <span>Счета</span>
        </button>
        <button
          type="button"
          className={`mobile-nav-link ${currentPage === "analytics" ? "active" : ""}`}
          aria-current={currentPage === "analytics" ? "page" : undefined}
          onClick={() => selectPage("analytics")}
        >
          <ChartNoAxesCombined size={20} />
          <span>Аналитика</span>
        </button>
        <button
          type="button"
          className={`mobile-nav-link ${isMobileMenuOpen || !["home", "operations", "accounts", "analytics"].includes(currentPage) ? "active" : ""}`}
          aria-label="Остальные разделы"
          aria-expanded={isMobileMenuOpen}
          onClick={() => setIsMobileMenuOpen((open) => !open)}
        >
          <Menu size={20} />
          <span>Ещё</span>
          {unreadNotifications > 0 && <i className="mobile-nav-unread" />}
        </button>
      </nav>
    </div>
  );
}
export default App;
