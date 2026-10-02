package churndraft

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnPolicyStatus where a churn policy is in its life cycle.
type ChurnPolicyStatus string

const (
	ChurnPolicyStatusNew     ChurnPolicyStatus = "new"
	ChurnPolicyStatusQueued  ChurnPolicyStatus = "queued"
	ChurnPolicyStatusRunning ChurnPolicyStatus = "running"
	ChurnPolicyStatusDone    ChurnPolicyStatus = "done"
	ChurnPolicyStatusFailed  ChurnPolicyStatus = "failed"
)

// ChurnPolicy is a churn policy as the churn team keeps it.
type ChurnPolicy struct {
	Code      string
	Name      string
	PromoCode string
	Unit      string
	Limit     int
	UpdatedAt int
	Status    ChurnPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnPolicy) IsTerminal() bool {
	switch c.Status {
	case ChurnPolicyStatusFailed:
		return true
	}
	return false
}

func (c *ChurnPolicy) CanMoveTo(next ChurnPolicyStatus) bool {
	switch c.Status {
	case ChurnPolicyStatusNew:
		switch next {
		case ChurnPolicyStatusFailed:
			return true
		}
		return false
	case ChurnPolicyStatusQueued:
		switch next {
		case ChurnPolicyStatusDone:
			return true
		}
		return false
	case ChurnPolicyStatusRunning:
		switch next {
		case ChurnPolicyStatusDone, ChurnPolicyStatusFailed:
			return true
		}
		return false
	case ChurnPolicyStatusDone:
		switch next {
		case ChurnPolicyStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnPolicy) MoveTo(next ChurnPolicyStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn policy %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnPolicy) Label() string {
	return fmt.Sprintf("%v %v", "churn policy", c.Code)
}

func (c *ChurnPolicy) WeightedTotal() float64 {
	return math.Round((float64(c.Limit)+float64(c.UpdatedAt))*100) / 100
}

func (c *ChurnPolicy) Copy() *ChurnPolicy {
	return &ChurnPolicy{
		Code:      c.Code,
		Name:      c.Name,
		PromoCode: c.PromoCode,
		Unit:      c.Unit,
		Limit:     c.Limit,
		UpdatedAt: c.UpdatedAt,
		Status:    c.Status,
	}
}

func (c *ChurnPolicy) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewChurnPolicy starts a churn policy in status new.
func NewChurnPolicy(code string, name string) *ChurnPolicy {
	return &ChurnPolicy{
		Code:      code,
		Name:      name,
		PromoCode: "",
		Unit:      "",
		Limit:     0,
		UpdatedAt: 0,
		Status:    ChurnPolicyStatusNew,
	}
}
