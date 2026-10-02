package preference

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskPolicyStatus where a task policy is in its life cycle.
type TaskPolicyStatus string

const (
	TaskPolicyStatusRequested TaskPolicyStatus = "requested"
	TaskPolicyStatusGranted   TaskPolicyStatus = "granted"
	TaskPolicyStatusRevoked   TaskPolicyStatus = "revoked"
	TaskPolicyStatusExpired   TaskPolicyStatus = "expired"
)

// TaskPolicy is a task policy as the task team keeps it.
type TaskPolicy struct {
	Code        string
	Title       string
	Attributes  map[string]string
	Budget      float64
	Description string
	Label       string
	FloorValue  float64
	ExpiresAt   int
	Status      TaskPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tp *TaskPolicy) IsTerminal() bool {
	switch tp.Status {
	case TaskPolicyStatusExpired:
		return true
	}
	return false
}

func (tp *TaskPolicy) CanMoveTo(next TaskPolicyStatus) bool {
	switch tp.Status {
	case TaskPolicyStatusRequested:
		switch next {
		case TaskPolicyStatusRevoked:
			return true
		}
		return false
	case TaskPolicyStatusGranted:
		return next == TaskPolicyStatusRevoked || next == TaskPolicyStatusExpired
	case TaskPolicyStatusRevoked:
		switch next {
		case TaskPolicyStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tp *TaskPolicy) MoveTo(next TaskPolicyStatus) error {
	if !tp.CanMoveTo(next) {
		return fmt.Errorf("task policy %v cannot move from %v to %v", tp.Code, tp.Status, next)
	}
	tp.Status = next
	tp.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (tp *TaskPolicy) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", tp.Code, tp.Title)
}

func (tp *TaskPolicy) Attribute(key string, fallback string) string {
	found, ok := tp.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (tp *TaskPolicy) ProjectedVolume() float64 {
	return math.Round(tp.FloorValue*tp.Budget*100) / 100
}

func (tp *TaskPolicy) Copy() *TaskPolicy {
	return &TaskPolicy{
		Code:        tp.Code,
		Title:       tp.Title,
		Attributes:  tp.Attributes,
		Budget:      tp.Budget,
		Description: tp.Description,
		Label:       tp.Label,
		FloorValue:  tp.FloorValue,
		ExpiresAt:   tp.ExpiresAt,
		Status:      tp.Status,
	}
}

func (tp *TaskPolicy) GroupKey() string {
	return text.Normalize(tp.Title)
}

// NewTaskPolicy starts a task policy in status requested.
func NewTaskPolicy(code string, title string) *TaskPolicy {
	return &TaskPolicy{
		Code:        code,
		Title:       title,
		Attributes:  map[string]string{},
		Budget:      0.0,
		Description: "",
		Label:       "",
		FloorValue:  0.0,
		ExpiresAt:   0,
		Status:      TaskPolicyStatusRequested,
	}
}
