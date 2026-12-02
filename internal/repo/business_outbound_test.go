package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBusinessOutboundDeliveryRespectsWorkspaceAndSubscriptionState(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	space := domain.Project{ID: "outbound-space", Name: "outbound"}
	saveSpace := func() {
		t.Helper()
		if err := store.PutProject(space); err != nil {
			t.Fatal(err)
		}
	}
	saveSpace()
	sub := domain.BusinessSubscription{ID: "subscription", ProjectID: space.ID, Name: "outbound"}
	if err := store.CreateBusinessSubscription(&sub); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	item := domain.BusinessDelivery{ID: "delivery", ProjectID: space.ID, SubscriptionID: sub.ID, Status: "pending", DueAt: now}
	if err := store.CreateBusinessTestDelivery(item); err != nil {
		t.Fatal(err)
	}
	assertDue := func(count int) {
		t.Helper()
		found, err := store.DueBusinessDeliveries(now)
		if err != nil || len(found) != count {
			t.Fatalf("found %d deliveries, want %d: %v", len(found), count, err)
		}
	}
	assertClaim := func(want bool) {
		t.Helper()
		claimed, err := store.ClaimBusinessDelivery(item, now)
		if err != nil || claimed != want {
			t.Fatalf("claimed = %t, want %t: %v", claimed, want, err)
		}
	}
	assertDue(1)
	space.BusinessFrozen = true
	saveSpace()
	assertDue(0)
	assertClaim(false)
	space.BusinessFrozen, space.ArchivedAt = false, &now
	saveSpace()
	assertDue(0)
	assertClaim(false)
	space.ArchivedAt = nil
	saveSpace()
	if err := store.SetBusinessSubscriptionStatus(space.ID, sub.ID, true); err != nil {
		t.Fatal(err)
	}
	assertDue(0)
	assertClaim(false)
	if err := store.SetBusinessSubscriptionStatus(space.ID, sub.ID, false); err != nil {
		t.Fatal(err)
	}
	assertDue(1)
	assertClaim(true)
	assertClaim(false)
	assertDue(0)
}
