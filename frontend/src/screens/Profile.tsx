import { useEffect, useState, type ChangeEvent } from "react";
import {
  UserRound,
  Trophy,
  Star,
  TrendingUp,
  CalendarDays,
  Camera,
  Trash2,
  LockKeyhole,
  CheckCircle2,
  Flame,
  Target,
  PiggyBank,
  Users,
  Sparkles,
} from "lucide-react";
import { PageHeading, Panel, Progress } from "./ui";
import "./Pure.css";
import "./Profile.css";

type UserProfile = {
  id: number;
  firstName: string;
  lastName: string;
  username: string;
  email: string;
  avatarUrl: string | null;
};
type Achievement = {
  key: string;
  title: string;
  description: string;
  xpAwarded: number;
  awardedAt: string;
};
type AchievementCatalogItem = {
  key: string;
  title: string;
  description: string;
  xp: number;
  unlocked: boolean;
  awardedAt: string | null;
};
type Gamification = {
  xp: number;
  level: number;
  operations: number;
  currentStreak: number;
  achievements: Achievement[];
  catalog: AchievementCatalogItem[];
  newlyUnlocked: Achievement[];
};

const achievementIcons = {
  first_operation: CheckCircle2,
  ten_operations: Star,
  hundred_operations: Trophy,
  first_goal_completed: Target,
  first_savings: PiggyBank,
  first_family_budget: Users,
  thirty_day_streak: Flame,
  ai_first_chat: Sparkles,
  ai_ten_chats: Star,
  premium_member: Trophy,
  family_full_roster: Users,
};

function formatAchievementDate(value: string) {
  return new Intl.DateTimeFormat("ru-RU", {
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(new Date(value));
}

function Profile() {
  const [user, setUser] = useState<UserProfile | null>(null);
  const [game, setGame] = useState<Gamification | null>(null);
  const [avatarBusy, setAvatarBusy] = useState(false);
  const [avatarError, setAvatarError] = useState("");

  const loadProfile = async () => {
    const r = await fetch("/api/profile");
    if (!r.ok) throw new Error("Не удалось загрузить профиль");
    setUser(await r.json());
  };
  const loadGame = async () => {
    const r = await fetch("/api/gamification");
    if (!r.ok) throw new Error("Не удалось загрузить достижения");
    const data: Gamification = await r.json();
    setGame(data);
    if (data.newlyUnlocked?.length)
      window.dispatchEvent(
        new CustomEvent("fluxora:achievements-unlocked", {
          detail: data.newlyUnlocked,
        }),
      );
  };
  useEffect(() => {
    void loadProfile().catch((e) => setAvatarError(e.message));
    void loadGame().catch((e) => setAvatarError(e.message));
  }, []);

  const handleAvatarChange = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    setAvatarError("");
    setAvatarBusy(true);
    try {
      const form = new FormData();
      form.append("avatar", file);
      const r = await fetch("/api/profile/avatar", {
        method: "PUT",
        body: form,
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось загрузить аватар");
      setUser((x) => (x ? { ...x, avatarUrl: d.avatarUrl } : x));
    } catch (e) {
      setAvatarError(
        e instanceof Error ? e.message : "Ошибка загрузки аватара",
      );
    } finally {
      setAvatarBusy(false);
    }
  };
  const deleteAvatar = async () => {
    setAvatarBusy(true);
    setAvatarError("");
    try {
      const r = await fetch("/api/profile/avatar", { method: "DELETE" });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось удалить аватар");
      setUser((x) => (x ? { ...x, avatarUrl: null } : x));
    } catch (e) {
      setAvatarError(e instanceof Error ? e.message : "Ошибка удаления");
    } finally {
      setAvatarBusy(false);
    }
  };

  const name = user ? user.firstName + " " + user.lastName : "Загрузка профиля";
  const progress = game ? game.xp % 100 : 0;
  const earnedXP =
    game?.achievements.reduce((sum, item) => sum + item.xpAwarded, 0) ?? 0;

  return (
    <div className="pure-page profile-page-v2" style={{ padding: 16 }}>
      <PageHeading
        title="Профиль"
        subtitle="Ваш путь, достижения и активность"
      />
      <Panel className="profile-hero">
        <div className="profile-avatar">
          {user?.avatarUrl ? (
            <img
              src={user.avatarUrl}
              alt="Аватар"
              style={{
                width: "100%",
                height: "100%",
                objectFit: "cover",
                borderRadius: "50%",
              }}
            />
          ) : (
            <UserRound />
          )}
        </div>
        <div className="profile-name" style={{ flex: 1 }}>
          <h2>{name}</h2>
          <p>
            @{user?.username ?? "username"} ·{" "}
            {game ? "Уровень " + game.level : "Уровень…"}
          </p>
          <div style={{ maxWidth: 280, marginTop: 13 }}>
            <Progress value={progress} />
            <small className="muted">
              {progress} / 100 XP до следующего уровня · Всего {game?.xp ?? 0}{" "}
              XP
            </small>
          </div>
        </div>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
          <label
            className="pure-button secondary"
            style={{
              cursor: avatarBusy ? "wait" : "pointer",
              opacity: avatarBusy ? 0.6 : 1,
            }}
          >
            <Camera size={15} />
            {avatarBusy ? "Загрузка…" : "Изменить фото"}
            <input
              type="file"
              accept="image/jpeg,image/png,image/webp,image/gif"
              hidden
              disabled={avatarBusy}
              onChange={handleAvatarChange}
            />
          </label>
          {user?.avatarUrl && (
            <button
              type="button"
              className="pure-button secondary"
              disabled={avatarBusy}
              onClick={() => void deleteAvatar()}
            >
              <Trash2 size={15} />
              Удалить фото
            </button>
          )}
        </div>
      </Panel>
      {avatarError && (
        <p role="alert" className="profile-error">
          {avatarError}
        </p>
      )}

      <div className="pure-grid three profile-stats" style={{ marginTop: 16 }}>
        <div className="stat-card">
          <span className="muted" style={{ fontSize: 11 }}>
            Операции
          </span>
          <strong>{game?.operations ?? "…"}</strong>
        </div>
        <div className="stat-card">
          <span className="muted" style={{ fontSize: 11 }}>
            Достижения
          </span>
          <strong>
            {game?.achievements.length ?? "…"}/{game?.catalog.length ?? 11}
          </strong>
        </div>
        <div className="stat-card">
          <span className="muted" style={{ fontSize: 11 }}>
            Дней подряд
          </span>
          <strong>{game?.currentStreak ?? "…"}</strong>
        </div>
      </div>

      <div
        className="pure-grid two profile-main-grid"
        style={{ marginTop: 16 }}
      >
        <Panel title="Уровень и опыт" subtitle="Опыт начисляется за достижения">
          <div className="profile-level-heading">
            <div className="transaction-icon mint">
              <TrendingUp size={20} />
            </div>
            <div>
              <strong className="profile-level-number">
                Уровень {game?.level ?? 1}
              </strong>
              <div className="muted">{game?.xp ?? 0} XP всего</div>
            </div>
          </div>
          <div style={{ marginTop: 18 }}>
            <div className="legend-row">
              <span>Прогресс уровня</span>
              <strong>{progress}%</strong>
            </div>
            <Progress value={progress} />
          </div>
          <div className="profile-level-foot">
            До следующего уровня осталось <strong>{100 - progress} XP</strong>
          </div>
          <div className="profile-xp-summary">
            <Sparkles size={16} />
            За достижения получено <strong>{earnedXP} XP</strong>
          </div>
        </Panel>
        <Panel
          title="Активность"
          subtitle="Последовательные дни финансовых действий"
        >
          <div className="profile-streak-card">
            <div className="profile-streak-icon">
              <Flame size={25} />
            </div>
            <div>
              <strong>
                {game?.currentStreak ?? 0}{" "}
                {game?.currentStreak === 1 ? "день" : "дней"} подряд
              </strong>
              <small>
                Операции, движения по целям и семейная активность поддерживают
                серию
              </small>
            </div>
          </div>
          <div className="profile-streak-hint">
            <CalendarDays size={15} />
            Серия продолжается, если активность была сегодня или вчера.
          </div>
        </Panel>
      </div>

      <div style={{ marginTop: 16 }}>
        <Panel
          title="Коллекция достижений"
          subtitle="Открывайте награды за реальные финансовые действия"
          action={
            <span className="profile-achievement-counter">
              {game?.achievements.length ?? 0} из {game?.catalog.length ?? 11}
            </span>
          }
        >
          <div className="profile-achievement-grid">
            {(game?.catalog ?? []).map((achievement) => {
              const Icon =
                achievementIcons[
                  achievement.key as keyof typeof achievementIcons
                ] ?? Trophy;
              return (
                <article
                  className={
                    "profile-achievement-card" +
                    (achievement.unlocked ? " is-unlocked" : " is-locked")
                  }
                  key={achievement.key}
                >
                  <div className="profile-achievement-art">
                    {achievement.unlocked ? (
                      <Icon size={25} />
                    ) : (
                      <LockKeyhole size={22} />
                    )}
                    {achievement.unlocked && (
                      <span className="profile-achievement-check">
                        <CheckCircle2 size={13} />
                      </span>
                    )}
                  </div>
                  <div className="profile-achievement-copy">
                    <strong>{achievement.title}</strong>
                    <p>{achievement.description}</p>
                    {achievement.unlocked && achievement.awardedAt ? (
                      <small className="profile-achievement-date">
                        Получено {formatAchievementDate(achievement.awardedAt)}
                      </small>
                    ) : (
                      <small className="profile-achievement-locked">
                        Пока не открыто
                      </small>
                    )}
                  </div>
                  <span className="profile-achievement-xp">
                    +{achievement.xp} XP
                  </span>
                </article>
              );
            })}
            {!game && <div className="empty-note">Загружаем достижения…</div>}
          </div>
        </Panel>
      </div>
    </div>
  );
}

export default Profile;
