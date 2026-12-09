package repo

import (
	"errors"
	"fmt"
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

func TestBusinessOutboundRunEventsAreScopedAndDeduplicated(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	now := time.Now().UTC().Truncate(time.Second)
	events := []string{"approval.waiting", "run.succeeded"}
	subscriptions := []domain.BusinessSubscription{
		{ID: "all", ProjectID: "scope", Events: events},
		{ID: "matching", ProjectID: "scope", FlowID: "chosen", Events: events},
		{ID: "other-flow", ProjectID: "scope", FlowID: "other", Events: events},
		{ID: "other-space", ProjectID: "other", Events: events},
		{ID: "paused", ProjectID: "scope", Disabled: true, Events: events},
		{ID: "other-event", ProjectID: "scope", Events: []string{"run.failed"}},
	}
	for i := range subscriptions {
		if err := store.CreateBusinessSubscription(&subscriptions[i]); err != nil {
			t.Fatal(err)
		}
	}
	run := domain.Run{
		ID: "luma-sample-run-2",
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID: "chosen-v3", Business: true, Version: 3, ProjectID: "scope",
			Nodes: []domain.WorkflowNode{{ID: "verify", Type: "approval"}, {ID: "agent", Type: "agent"}},
		},
		ExecutionContext: domain.TelemetryContext{ResponsibleUserID: 1},
	}
	appendEvent := func(node, kind string, seq int64) {
		t.Helper()
		event := domain.RunEvent{Type: kind, NodeID: node, Timestamp: now}
		if err := enqueueBusinessRunOutcome(store.db, run, event, seq); err != nil {
			t.Fatal(err)
		}
	}
	appendEvent("agent", "gate.waiting", 1)
	appendEvent("verify", "gate.waiting", 2)
	appendEvent("verify", "gate.waiting", 2)
	appendEvent("", "run.succeeded", 3)
	for i, sub := range subscriptions {
		items, err := store.BusinessDeliveries(sub.ProjectID, sub.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if i < 2 {
			want = 2
		}
		if len(items) != want {
			t.Fatalf("%s got %d delivery records, want %d", sub.ID, len(items), want)
		}
		for _, item := range items {
			if item.RunID != "sample-run" || item.Attempt != 2 || item.FlowID != "chosen" ||
				(item.Event == "approval.waiting" && item.NodeID != "verify") {
				t.Fatalf("wrong delivery: %#v", item)
			}
		}
	}
}

func TestBusinessDeliveryQueryPaginatesAndKeepsOriginalChannel(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	now := time.Now().UTC().Truncate(time.Second)
	original := domain.BusinessNotificationChannel{ID: "first-channel", Name: "原渠道"}
	replacement := domain.BusinessNotificationChannel{ID: "new-channel", Name: "新渠道"}
	for _, channel := range []domain.BusinessNotificationChannel{original, replacement} {
		if err := store.DB.Create(&channel).Error; err != nil {
			t.Fatal(err)
		}
	}
	flow := domain.BusinessFlow{ID: "delivery-flow", ProjectID: "delivery-space", Name: "月结复核"}
	if err := store.DB.Create(&flow).Error; err != nil {
		t.Fatal(err)
	}
	sub := domain.BusinessSubscription{ID: "delivery-settings", ProjectID: flow.ProjectID, Name: "月结通知", ChannelID: original.ID}
	if err := store.CreateBusinessSubscription(&sub); err != nil {
		t.Fatal(err)
	}
	for i := range 33 {
		status := "sent"
		if i == 32 {
			status = "failed"
		}
		// Pre-existing deliveries do not carry a channel snapshot.
		if err := store.CreateBusinessTestDelivery(domain.BusinessDelivery{ID: fmt.Sprintf("delivery-%03d", i), SubscriptionID: sub.ID, ProjectID: flow.ProjectID, FlowID: flow.ID,
			CreatedAt: now, Event: "run.succeeded", Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	sub.ChannelID = replacement.ID
	if err := store.UpdateBusinessSubscription(&sub, domain.BusinessAuditEvent{Action: "notification.subscription.update"}); err != nil {
		t.Fatal(err)
	}
	query := BusinessDeliveryQuery{Project: flow.ProjectID, Channel: original.ID, FlowName: "结复", From: now, Until: now.Add(time.Second)}
	rows, err := store.BusinessDeliveryPage(query)
	if err != nil || len(rows) != 31 {
		t.Fatalf("first page: %d, %v", len(rows), err)
	}
	if row := rows[0]; row.ChannelName != original.Name || row.ID != "delivery-032" || row.CanRetry {
		t.Fatalf("unexpected old-channel delivery: %+v", row)
	}
	if err := store.RetryBusinessDelivery(sub.ProjectID, sub.ID, rows[0].ID, now); !errors.Is(err, ErrBusinessRevision) {
		t.Fatalf("should reject redirecting an old delivery, got %v", err)
	}
	query.Before = rows[29].ID
	rows, err = store.BusinessDeliveryPage(query)
	if err != nil || len(rows) != 3 || rows[0].ID != "delivery-002" {
		t.Fatalf("second page: %+v, %v", rows, err)
	}
	query.Channel, query.Before = replacement.ID, ""
	rows, err = store.BusinessDeliveryPage(query)
	if err != nil || len(rows) != 0 {
		t.Fatalf("new channel matched old deliveries: %+v, %v", rows, err)
	}
}
