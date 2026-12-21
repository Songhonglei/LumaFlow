package domain

import (
	"fmt"
	"slices"
	"time"
)

// Each principal grants one time-limited, non-transitive proxy per space.
type BusinessDelegation struct {
	ProjectID   string    `gorm:"size:64;primaryKey" json:"projectId"`
	PrincipalID int64     `gorm:"primaryKey;autoIncrement:false" json:"principalId"`
	DelegateID  int64     `json:"delegateId"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (n BusinessNode) Reviewers(run BusinessRun) []int64 {
	if len(n.Assignees) == 0 {
		actor := n.Assignee
		if id := run.ApprovalAssignees[n.ID]; id > 0 {
			actor = id
		}
		if actor <= 0 {
			return nil
		}
		return []int64{actor}
	}
	ids := slices.Clone(n.Assignees)
	for i, id := range ids {
		if next := run.ApprovalAssignees[fmt.Sprintf("%s@%d", n.ID, id)]; next > 0 {
			ids[i] = next
		}
	}
	return ids
}

func (r BusinessRun) GateID(nodeID string, attempt int) string {
	return fmt.Sprintf("%s:%d:%s:%d", r.ID, r.Attempt, nodeID, attempt)
}

// A partial vote settles exactly one seat. Only the unsuffixed decision
// may advance the engine. A delegate cannot fill two seats at one gate.
func (r BusinessRun) PendingReviewers(n BusinessNode, attempt int, decisions []BusinessDecision) []int64 {
	ids := n.Reviewers(r)
	key := r.GateID(n.ID, attempt)
	for _, d := range decisions {
		if d.ID == key {
			return nil
		}
		if d.Partial && d.ID == fmt.Sprintf("%s@%d", key, d.PrincipalID) {
			ids = slices.DeleteFunc(ids, func(id int64) bool { return id == d.PrincipalID })
		}
	}
	return ids
}

func (r BusinessRun) ReviewSeat(n BusinessNode, attempt int, decisions []BusinessDecision, actor int64) int64 {
	ids := r.PendingReviewers(n, attempt, decisions)
	if slices.Contains(ids, actor) {
		return actor
	}
	if actor == r.OwnerID || slices.Contains(n.Reviewers(r), actor) {
		return 0
	}
	for _, d := range decisions {
		if d.ActorID == actor && d.ID == fmt.Sprintf("%s@%d", r.GateID(n.ID, attempt), d.PrincipalID) {
			return 0
		}
	}
	for _, id := range ids {
		if id != r.OwnerID && r.Proxies[id] == actor {
			return id
		}
	}
	return 0
}
