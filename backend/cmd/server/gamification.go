package main

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type achievementInfo struct {
	Key         string    `json:"key"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	XPAwarded   int       `json:"xpAwarded"`
	AwardedAt   time.Time `json:"awardedAt"`
}
type achievementCatalogItem struct {
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	XP          int        `json:"xp"`
	Unlocked    bool       `json:"unlocked"`
	AwardedAt   *time.Time `json:"awardedAt"`
}

type gamificationResponse struct {
	XP            int64                    `json:"xp"`
	Level         int                      `json:"level"`
	Operations    int64                    `json:"operations"`
	CurrentStreak int                      `json:"currentStreak"`
	Achievements  []achievementInfo        `json:"achievements"`
	Catalog       []achievementCatalogItem `json:"catalog"`
	NewlyUnlocked []achievementInfo        `json:"newlyUnlocked"`
}
type notificationResponse struct {
	ID              int64      `json:"id"`
	Type            string     `json:"type"`
	Title           string     `json:"title"`
	Message         string     `json:"message"`
	RelatedType     *string    `json:"relatedType,omitempty"`
	RelatedID       *int64     `json:"relatedId,omitempty"`
	ReadAt          *time.Time `json:"readAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	ActionCompleted bool       `json:"actionCompleted"`
}
type achievementDefinition struct {
	key, title, description string
	xp                      int
}

var achievementDefinitions = []achievementDefinition{
	{"first_operation", "Первая операция", "Вы добавили первую финансовую операцию", 10},
	{"ten_operations", "Десять операций", "Вы добавили 10 финансовых операций", 20},
	{"hundred_operations", "Сто операций", "Вы добавили 100 финансовых операций", 50},
	{"first_goal_completed", "Первая цель", "Вы завершили первую финансовую цель", 30},
	{"first_savings", "Первые накопления", "Вы впервые пополнили цель", 20},
	{"first_family_budget", "Семейный бюджет", "Вы создали или приняли семейный бюджет", 20},
	{"thirty_day_streak", "30 дней подряд", "Вы сохраняли финансовую активность 30 дней подряд", 100},
	{"ai_first_chat", "Первый контакт", "Вы впервые пообщались с Флюксарой", 15},
	{"ai_ten_chats", "На одной волне", "Вы отправили Флюксаре 10 сообщений", 40},
	{"premium_member", "Премиум-класс", "Вы стали пользователем Fluxora Premium", 75},
	{"family_full_roster", "Полный состав", "Ваша семейная группа собрала всех 6 участников", 60},
}

func awardAchievement(ctx context.Context, tx pgx.Tx, userID int64, def achievementDefinition) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO user_achievements(user_id,achievement_key,xp_awarded) VALUES($1,$2,$3) ON CONFLICT(user_id,achievement_key) DO NOTHING`, userID, def.key, def.xp)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE users SET xp=xp+$2,level=((xp+$2)/100)+1 WHERE id=$1`, userID, def.xp)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO notifications(user_id,notification_type,title,message,related_type) VALUES($1,'achievement',$2,$3,'achievement')`, userID, "Новое достижение: "+def.title, def.description+" · +"+strconv.Itoa(def.xp)+" XP")
	if err != nil {
		return false, err
	}
	return true, nil
}
func calculateActivityStreak(dates []time.Time, today time.Time) int {
	if len(dates) == 0 {
		return 0
	}
	today = today.UTC().Truncate(24 * time.Hour)
	expected := dates[0].UTC().Truncate(24 * time.Hour)
	if expected.Before(today.AddDate(0, 0, -1)) {
		return 0
	}
	streak := 0
	last := time.Time{}
	for _, value := range dates {
		day := value.UTC().Truncate(24 * time.Hour)
		if day.Equal(last) {
			continue
		}
		if !day.Equal(expected) {
			break
		}
		streak++
		last = day
		expected = expected.AddDate(0, 0, -1)
	}
	return streak
}

func gamificationHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
		return
	}
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	tx, err := database.Begin(r.Context())
	if err != nil {
		http.Error(w, `{"error":"Не удалось обновить достижения"}`, 500)
		return
	}
	defer tx.Rollback(r.Context())
	var operations int64
	var completedGoals, savings, family, aiFirst, aiTen, premium, familyFullRoster bool
	if err := tx.QueryRow(r.Context(), `SELECT (SELECT COUNT(*) FROM transactions WHERE user_id=$1)+(SELECT COUNT(*) FROM family_transactions WHERE author_user_id=$1)`, userID).Scan(&operations); err != nil {
		http.Error(w, `{"error":"Не удалось проверить операции"}`, 500)
		return
	}
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM goals WHERE user_id=$1 AND status='completed' UNION SELECT 1 FROM family_goals fg JOIN family_members fm ON fm.family_id=fg.family_id WHERE fm.user_id=$1 AND fg.status='completed')`, userID).Scan(&completedGoals); err != nil {
		http.Error(w, `{"error":"Не удалось проверить цели"}`, 500)
		return
	}
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM goal_entries WHERE user_id=$1 AND entry_type='contribution' UNION SELECT 1 FROM family_goal_entries WHERE author_user_id=$1 AND entry_type='contribution')`, userID).Scan(&savings); err != nil {
		http.Error(w, `{"error":"Не удалось проверить накопления"}`, 500)
		return
	}
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM family_members WHERE user_id=$1)`, userID).Scan(&family); err != nil {
		http.Error(w, `{"error":"Не удалось проверить семейный бюджет"}`, 500)
		return
	}
	if err := tx.QueryRow(r.Context(), `SELECT COUNT(*)>0,COUNT(*)>=10 FROM fluxora_ai_messages WHERE user_id=$1 AND role='user'`, userID).Scan(&aiFirst,&aiTen); err != nil { http.Error(w, `{"error":"Не удалось проверить активность Флюксары"}`, 500); return }
	if err := tx.QueryRow(r.Context(), `SELECT subscription_tier='premium' FROM users WHERE id=$1`, userID).Scan(&premium); err != nil { http.Error(w, `{"error":"Не удалось проверить Premium"}`, 500); return }
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM family_members owner JOIN family_members members ON members.family_id=owner.family_id WHERE owner.user_id=$1 AND owner.role='owner' GROUP BY owner.family_id HAVING COUNT(*)>=6)`, userID).Scan(&familyFullRoster); err != nil { http.Error(w, `{"error":"Не удалось проверить состав семьи"}`, 500); return }
	rows, err := tx.Query(r.Context(), `SELECT DISTINCT activity_date FROM (
  SELECT operation_date AS activity_date FROM transactions WHERE user_id=$1
  UNION SELECT operation_date FROM family_transactions WHERE author_user_id=$1
  UNION SELECT created_at::date FROM goal_entries WHERE user_id=$1
  UNION SELECT created_at::date FROM family_goal_entries WHERE author_user_id=$1
  UNION SELECT joined_at::date FROM family_members WHERE user_id=$1
 ) activity WHERE activity_date<=CURRENT_DATE ORDER BY activity_date DESC`, userID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось рассчитать активность"}`, 500)
		return
	}
	dates := make([]time.Time, 0)
	for rows.Next() {
		var d time.Time
		if rows.Scan(&d) == nil {
			dates = append(dates, d)
		}
	}
	rows.Close()
	streak := calculateActivityStreak(dates, time.Now().UTC())
	checks := map[string]bool{"first_operation": operations >= 1, "ten_operations": operations >= 10, "hundred_operations": operations >= 100, "first_goal_completed": completedGoals, "first_savings": savings, "first_family_budget": family, "thirty_day_streak": streak >= 30, "ai_first_chat": aiFirst, "ai_ten_chats": aiTen, "premium_member": premium, "family_full_roster": familyFullRoster}
	newlyUnlockedKeys := make(map[string]bool)
	for _, def := range achievementDefinitions {
		if checks[def.key] {
			awarded, err := awardAchievement(r.Context(), tx, userID, def)
			if err != nil {
				http.Error(w, `{"error":"Не удалось начислить достижение"}`, 500)
				return
			}
			if awarded {
				newlyUnlockedKeys[def.key] = true
			}
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, `{"error":"Не удалось сохранить достижения"}`, 500)
		return
	}
	result := gamificationResponse{
		Operations: operations, CurrentStreak: streak,
		Achievements:  make([]achievementInfo, 0),
		Catalog:       make([]achievementCatalogItem, 0, len(achievementDefinitions)),
		NewlyUnlocked: make([]achievementInfo, 0, len(newlyUnlockedKeys)),
	}
	if err := database.QueryRow(r.Context(), `SELECT xp,level FROM users WHERE id=$1`, userID).Scan(&result.XP, &result.Level); err != nil {
		http.Error(w, `{"error":"Не удалось загрузить уровень"}`, 500)
		return
	}
	unlocked := make(map[string]achievementInfo)
	achievementRows, err := database.Query(r.Context(), `SELECT achievement_key,xp_awarded,awarded_at FROM user_achievements WHERE user_id=$1`, userID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось загрузить достижения"}`, 500)
		return
	}
	for achievementRows.Next() {
		var key string
		var item achievementInfo
		if err := achievementRows.Scan(&key, &item.XPAwarded, &item.AwardedAt); err != nil {
			achievementRows.Close()
			http.Error(w, `{"error":"Ошибка чтения достижений"}`, 500)
			return
		}
		item.Key = key
		unlocked[key] = item
	}
	if err := achievementRows.Err(); err != nil {
		achievementRows.Close()
		http.Error(w, `{"error":"Ошибка чтения достижений"}`, 500)
		return
	}
	achievementRows.Close()

	for _, def := range achievementDefinitions {
		item := achievementCatalogItem{
			Key: def.key, Title: def.title, Description: def.description,
			XP: def.xp,
		}
		if earned, ok := unlocked[def.key]; ok {
			earned.Title = def.title
			earned.Description = def.description
			item.Unlocked = true
			awardedAt := earned.AwardedAt
			item.AwardedAt = &awardedAt
			result.Achievements = append(result.Achievements, earned)
			if newlyUnlockedKeys[def.key] {
				result.NewlyUnlocked = append(result.NewlyUnlocked, earned)
			}
		}
		result.Catalog = append(result.Catalog, item)
	}
	_ = json.NewEncoder(w).Encode(result)
}
func notificationsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, `{"error":"Пользователь не авторизован"}`, 401)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/accept") && r.Method == http.MethodPost {
		raw := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/notifications/"), "/accept")
		notificationID, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || notificationID <= 0 {
			http.Error(w, `{"error":"Некорректное уведомление"}`, 400)
			return
		}
		tx, err := database.Begin(r.Context())
		if err != nil {
			http.Error(w, `{"error":"Не удалось принять приглашение"}`, 500)
			return
		}
		defer tx.Rollback(r.Context())
		var familyID int64
		var inviteEmail string
		err = tx.QueryRow(r.Context(), `SELECT fi.family_id,fi.email
			FROM notifications n
			JOIN family_invitations fi ON fi.id=n.related_id
			WHERE n.id=$1 AND n.user_id=$2 AND n.notification_type='family_invite'
			  AND n.related_type='family_invitation' AND fi.accepted_at IS NULL AND fi.expires_at>NOW()
			FOR UPDATE OF fi`, notificationID, userID).Scan(&familyID, &inviteEmail)
		if err != nil {
			if err == pgx.ErrNoRows {
				http.Error(w, `{"error":"Приглашение недействительно, уже принято или истекло"}`, 404)
				return
			}
			http.Error(w, `{"error":"Не удалось проверить приглашение"}`, 500)
			return
		}
		var userEmail string
		if err := tx.QueryRow(r.Context(), `SELECT email FROM users WHERE id=$1`, userID).Scan(&userEmail); err != nil {
			http.Error(w, `{"error":"Пользователь не найден"}`, 404)
			return
		}
		if !strings.EqualFold(inviteEmail, userEmail) {
			http.Error(w, `{"error":"Приглашение предназначено для другого email"}`, 403)
			return
		}
		_, err = tx.Exec(r.Context(), `INSERT INTO family_members(family_id,user_id,role) VALUES($1,$2,'member')`, familyID, userID)
		if err != nil {
			http.Error(w, `{"error":"Вы уже состоите в семейной группе или приглашение недоступно"}`, 409)
			return
		}
		_, err = tx.Exec(r.Context(), `UPDATE family_invitations SET accepted_at=NOW() WHERE id=(SELECT related_id FROM notifications WHERE id=$1 AND user_id=$2)`, notificationID, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось подтвердить приглашение"}`, 500)
			return
		}
		_, err = tx.Exec(r.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,NOW()) WHERE id=$1 AND user_id=$2`, notificationID, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось обновить уведомление"}`, 500)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, `{"error":"Не удалось завершить принятие приглашения"}`, 500)
			return
		}
		family, _ := loadFamily(database, userID)
		_ = json.NewEncoder(w).Encode(family)
		return
	}
	if r.URL.Path == "/api/notifications" {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, `{"error":"Метод не поддерживается"}`, 405)
			return
		}
		rows, err := database.Query(r.Context(), `SELECT n.id,n.notification_type,n.title,n.message,n.related_type,n.related_id,n.read_at,n.created_at,
   CASE WHEN n.notification_type='family_invite' AND n.related_type='family_invitation'
     THEN EXISTS(SELECT 1 FROM family_invitations fi WHERE fi.id=n.related_id AND fi.accepted_at IS NOT NULL)
     ELSE false END
   FROM notifications n WHERE n.user_id=$1
   AND CASE
    WHEN notification_type = 'family_invite' THEN true
    WHEN notification_type IN ('family_goal','family_transaction','family_invitation','family_activity') THEN COALESCE((SELECT (preferences->'notifications'->>'family')::boolean FROM user_preferences WHERE user_id=$1),true)
    WHEN notification_type IN ('goal','goal_entry','goal_completed','achievement','savings_goal') THEN COALESCE((SELECT (preferences->'notifications'->>'goals')::boolean FROM user_preferences WHERE user_id=$1),true)
    WHEN notification_type IN ('transaction','recurring_created','recurring_missed','debt_payment') THEN COALESCE((SELECT (preferences->'notifications'->>'operations')::boolean FROM user_preferences WHERE user_id=$1),true)
    ELSE true END
   ORDER BY created_at DESC,id DESC LIMIT 100`, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось загрузить уведомления"}`, 500)
			return
		}
		defer rows.Close()
		items := make([]notificationResponse, 0)
		for rows.Next() {
			var x notificationResponse
			if err := rows.Scan(&x.ID, &x.Type, &x.Title, &x.Message, &x.RelatedType, &x.RelatedID, &x.ReadAt, &x.CreatedAt, &x.ActionCompleted); err != nil {
				http.Error(w, `{"error":"Ошибка чтения уведомлений"}`, 500)
				return
			}
			items = append(items, x)
		}
		var unread int64
		_ = database.QueryRow(r.Context(), `SELECT COUNT(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL
   AND CASE
    WHEN notification_type = 'family_invite' THEN true
    WHEN notification_type IN ('family_goal','family_transaction','family_invitation','family_activity') THEN COALESCE((SELECT (preferences->'notifications'->>'family')::boolean FROM user_preferences WHERE user_id=$1),true)
    WHEN notification_type IN ('goal','goal_entry','goal_completed','achievement','savings_goal') THEN COALESCE((SELECT (preferences->'notifications'->>'goals')::boolean FROM user_preferences WHERE user_id=$1),true)
    WHEN notification_type IN ('transaction','recurring_created','recurring_missed','debt_payment') THEN COALESCE((SELECT (preferences->'notifications'->>'operations')::boolean FROM user_preferences WHERE user_id=$1),true)
    ELSE true END`, userID).Scan(&unread)
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "unread": unread})
		return
	}
	if r.URL.Path == "/api/notifications/read-all" && r.Method == http.MethodPost {
		_, err := database.Exec(r.Context(), `UPDATE notifications SET read_at=NOW() WHERE user_id=$1 AND read_at IS NULL`, userID)
		if err != nil {
			http.Error(w, `{"error":"Не удалось отметить уведомления"}`, 500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
		return
	}
	raw := strings.TrimPrefix(r.URL.Path, "/api/notifications/")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || r.Method != http.MethodPatch {
		http.Error(w, `{"error":"Некорректный адрес уведомления"}`, 400)
		return
	}
	tag, err := database.Exec(r.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,NOW()) WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		http.Error(w, `{"error":"Не удалось отметить уведомление"}`, 500)
		return
	}
	if tag.RowsAffected() == 0 {
		http.Error(w, `{"error":"Уведомление не найдено"}`, 404)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
}
