package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var notificationSubscribers = struct {
	sync.Mutex
	byUser map[int64]map[chan struct{}]struct{}
}{byUser: make(map[int64]map[chan struct{}]struct{})}

func subscribeToNotifications(userID int64) (chan struct{}, func(), bool) {
	ch := make(chan struct{}, 1)
	notificationSubscribers.Lock()
	if len(notificationSubscribers.byUser[userID]) >= 5 {
		notificationSubscribers.Unlock()
		return nil, func() {}, false
	}
	if notificationSubscribers.byUser[userID] == nil {
		notificationSubscribers.byUser[userID] = make(map[chan struct{}]struct{})
	}
	notificationSubscribers.byUser[userID][ch] = struct{}{}
	notificationSubscribers.Unlock()

	unsubscribe := func() {
		notificationSubscribers.Lock()
		delete(notificationSubscribers.byUser[userID], ch)
		if len(notificationSubscribers.byUser[userID]) == 0 {
			delete(notificationSubscribers.byUser, userID)
		}
		notificationSubscribers.Unlock()
	}
	return ch, unsubscribe, true
}

func publishNotificationUpdate(userID int64) {
	notificationSubscribers.Lock()
	defer notificationSubscribers.Unlock()
	for ch := range notificationSubscribers.byUser[userID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func publishAllNotificationUpdates() {
	notificationSubscribers.Lock()
	defer notificationSubscribers.Unlock()
	for _, subscribers := range notificationSubscribers.byUser {
		for ch := range subscribers {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

func startNotificationListener(databaseURL string) {
	go func() {
		for {
			conn, err := pgx.Connect(context.Background(), databaseURL)
			if err != nil {
				log.Printf("notifications listener: connect failed: %v", err)
				time.Sleep(3 * time.Second)
				continue
			}
			if _, err := conn.Exec(context.Background(), "LISTEN fluxora_notifications"); err != nil {
				log.Printf("notifications listener: LISTEN failed: %v", err)
				_ = conn.Close(context.Background())
				time.Sleep(3 * time.Second)
				continue
			}
			log.Println("PostgreSQL notifications listener started")
			publishAllNotificationUpdates()
			for {
				notification, waitErr := conn.WaitForNotification(context.Background())
				if waitErr != nil {
					log.Printf("notifications listener: connection lost: %v", waitErr)
					break
				}
				userID, parseErr := strconv.ParseInt(notification.Payload, 10, 64)
				if parseErr == nil {
					publishNotificationUpdate(userID)
				}
			}
			_ = conn.Close(context.Background())
			time.Sleep(3 * time.Second)
		}
	}()
}

func notificationsEventsHandler(w http.ResponseWriter, r *http.Request, database *pgxpool.Pool) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, err := authenticatedUserID(r, database)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	updates, unsubscribe, subscribed := subscribeToNotifications(userID)
	if !subscribed {
		http.Error(w, "too many notification streams", http.StatusTooManyRequests)
		return
	}
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 3000\nevent: ready\ndata: {}\n\n"); err != nil {
		return
	}
	flusher.Flush()

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-updates:
			if _, err := fmt.Fprint(w, "event: notifications-updated\ndata: {}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
