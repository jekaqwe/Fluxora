package main

import "testing"

func TestNotificationUpdatesAreScopedToUser(t *testing.T) {
	const firstUserID int64 = 987654321
	const secondUserID int64 = 987654322

	first, unsubscribeFirst, ok := subscribeToNotifications(firstUserID)
	if !ok {
		t.Fatal("first subscription should be allowed")
	}
	defer unsubscribeFirst()
	second, unsubscribeSecond, ok := subscribeToNotifications(secondUserID)
	if !ok {
		t.Fatal("second user's subscription should be allowed")
	}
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

func TestNotificationStreamsAreLimitedPerUser(t *testing.T) {
	const userID int64 = 987654323
	unsubscribers := make([]func(), 0, 5)
	for i := 0; i < 5; i++ {
		_, unsubscribe, ok := subscribeToNotifications(userID)
		if !ok {
			t.Fatalf("subscription %d should be allowed", i+1)
		}
		unsubscribers = append(unsubscribers, unsubscribe)
	}
	if _, unsubscribe, ok := subscribeToNotifications(userID); ok {
		unsubscribe()
		t.Fatal("sixth concurrent stream should be rejected")
	}
	unsubscribers[0]()
	if _, unsubscribe, ok := subscribeToNotifications(userID); !ok {
		t.Fatal("a new stream should be allowed after one closes")
	} else {
		unsubscribe()
	}
	for _, unsubscribe := range unsubscribers[1:] {
		unsubscribe()
	}
}
