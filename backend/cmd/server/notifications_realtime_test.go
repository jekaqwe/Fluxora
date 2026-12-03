package main

import "testing"

func TestNotificationUpdatesAreScopedToUser(t *testing.T) {
	const firstUserID int64 = 987654321
	const secondUserID int64 = 987654322

	first, unsubscribeFirst := subscribeToNotifications(firstUserID)
	defer unsubscribeFirst()
	second, unsubscribeSecond := subscribeToNotifications(secondUserID)
	defer unsubscribeSecond()

	publishNotificationUpdate(firstUserID)

	select {
	case <-first:
	default:
		t.Fatal("expected an update for the subscribed user")
	}
	select {
	case <-second:
		t.Fatal("received an update for a different user")
	default:
	}
}
