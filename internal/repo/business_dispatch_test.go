package repo

import (
	"os"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"github.com/google/uuid"
)

func TestMySQLBusinessLaunchClaim(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("isolated MySQL not configured")
	}
	store, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	testBusinessLaunchClaim(t, store)
}

func TestBusinessLaunchClaim(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	testBusinessLaunchClaim(t, store)
}

func testBusinessLaunchClaim(t *testing.T, s *Store) {
	id := uuid.NewString()
	run := domain.BusinessRun{ID: id, ProjectID: id, Attempt: 1, RequestKey: id, ReleaseID: "release", OwnerID: 1}
	if err := s.DB.Create(&run).Error; err != nil {
		t.Fatal(err)
	}
	defer s.DB.Delete(&run)
	var group sync.WaitGroup
	claims := make(chan int64, 64)
	start := make(chan struct{})
	now := time.Now()
	for range 64 {
		group.Go(func() {
			<-start
			deadline, err := s.ClaimBusinessLaunch(run, now, false)
			if err != nil {
				t.Error(err)
			}
			if deadline > 0 {
				claims <- deadline
			}
		})
	}
	close(start)
	group.Wait()
	if len(claims) != 1 {
		t.Fatalf("got %d winners", len(claims))
	}
	deadline, err := s.ClaimBusinessLaunch(run, now.Add(3*time.Minute), false)
	if err != nil || deadline == 0 {
		t.Fatalf("expired claim: %v, %d", err, deadline)
	}
	for _, tc := range []struct {
		status string
		size   int
	}{{"queued", 1}, {"failed", 0}, {"needs_input", 0}} {
		rows, err := s.BusinessRunsPage(BusinessRunQuery{ProjectIDs: []string{id}, Status: tc.status})
		if err != nil || len(rows) != tc.size {
			t.Fatalf("%s count %d %v", tc.status, len(rows), err)
		}
		states, err := s.BusinessRunListStates(rows)
		if err != nil || len(states) != tc.size {
			t.Fatalf("states=%d error=%v", len(states), err)
		}
	}
}
