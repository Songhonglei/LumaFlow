package httpapi

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

func workPageSize(c *gin.Context, fallback int) (int, bool, bool) {
	value, paged := c.GetQuery("pageSize")
	if !paged {
		return fallback, false, true
	}
	size, err := strconv.Atoi(value)
	if err != nil || size < 1 || size > 100 {
		workAbort(c, 400, "每页条数须为 1 到 100")
		return 0, true, false
	}
	return size, true, true
}

func workDateRange(c *gin.Context) (from, until time.Time, ok bool) {
	parse := func(key string) (time.Time, error) {
		value := c.Query(key)
		if value == "" {
			return time.Time{}, nil
		}
		return time.Parse(time.RFC3339, value)
	}
	from, startErr := parse("from")
	until, endErr := parse("until")
	if startErr != nil || endErr != nil || (!from.IsZero() && !until.IsZero() && !from.Before(until)) {
		workAbort(c, 400, "请检查开始和结束日期")
		return from, until, false
	}
	return from.UTC(), until.UTC(), true
}

type workPerson struct {
	Name    string `json:"name,omitempty"`
	Account string `json:"account,omitempty"`
}

func (h *businessWorkflowHandlers) workPeople() map[int64]workPerson {
	users := h.repo.Users()
	ids := make([]int64, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
	}
	profiles, _ := h.repo.BusinessProfiles(ids)
	people := make(map[int64]workPerson, len(users))
	for _, user := range users {
		people[user.ID] = workPerson{Name: profiles[user.ID].DisplayName, Account: user.LoginName}
	}
	return people
}

func (h *businessWorkflowHandlers) workPerson(id int64) workPerson {
	user, found := h.repo.User(id)
	if !found {
		return workPerson{}
	}
	profile, _ := h.repo.BusinessProfile(id)
	return workPerson{Name: profile.DisplayName, Account: user.LoginName}
}
