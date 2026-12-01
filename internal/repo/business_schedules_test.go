package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBusinessScheduleReservesEachOccurrenceOnce(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	spaceID := "schedule-occurrence"
	if err := store.PutProject(domain.Project{ID: spaceID, Name: "schedule"}); err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Truncate(time.Minute).Add(-8 * time.Minute)
	schedule := domain.BusinessSchedule{
		ID: "schedule-a", ProjectID: spaceID, Name: "schedule", FlowName: "flow",
		OwnerID: 1, ReleaseID: "release", Version: 1, Cron: "* * * * *", TimeZone: "UTC", NextAt: past,
	}
	if err := store.CreateBusinessSchedule(&schedule); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	next := now.Truncate(time.Minute).Add(time.Minute)
	definition := domain.BusinessFlow{ProjectID: spaceID}
	for i := 0; i < 2; i++ {
		due, err := store.DueBusinessSchedules(now)
		if err != nil || (i == 0 && len(due) != 1) || (i == 1 && len(due) != 0) {
			t.Fatalf("scan %d: %v %v", i, due, err)
		}
		run, err := store.ClaimBusinessSchedule(schedule, next, domain.BusinessRun{
			ID: "run-a", ProjectID: spaceID, ScheduleID: schedule.ID, OwnerID: 1,
			ReleaseID: schedule.ReleaseID, Attempt: 1, RequestKey: "occurrence-a", RequestHash: "input",
		}, definition, "")
		if err != nil || (i == 0 && run.ID != "run-a") || (i == 1 && run.ID != "") {
			t.Fatalf("claim %d: %q %v", i, run.ID, err)
		}
	}
	saved, err := store.BusinessSchedules(spaceID)
	if err != nil || len(saved) != 1 || saved[0].LastRunID != "run-a" ||
		saved[0].LastAt == nil || !saved[0].LastAt.Equal(past) || !saved[0].NextAt.Equal(next) {
		t.Fatalf("unexpected saved schedule: %+v %v", saved, err)
	}
	runs, err := store.BusinessRuns(spaceID)
	if err != nil || len(runs) != 1 || runs[0].ScheduleID != schedule.ID {
		t.Fatalf("unexpected scheduled runs: %+v %v", runs, err)
	}
}
