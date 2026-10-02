// Package policy holds the clearance policy records of pricingops's clearance work, and the rules, stores,
// and calculations around them.
package policy

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearancePolicyStatus where a clearance policy is in its life cycle.
type ClearancePolicyStatus string

const (
	ClearancePolicyStatusNew     ClearancePolicyStatus = "new"
	ClearancePolicyStatusQueued  ClearancePolicyStatus = "queued"
	ClearancePolicyStatusRunning ClearancePolicyStatus = "running"
	ClearancePolicyStatusDone    ClearancePolicyStatus = "done"
	ClearancePolicyStatusFailed  ClearancePolicyStatus = "failed"
)

// ClearancePolicy is one clearance policy, with what the planners need to act on it.
type ClearancePolicy struct {
	Code       string
	Name       string
	Rate       float64
	Channel    string
	Timezone   string
	EndsAt     int
	PromoCode  string
	Segment    string
	Attributes map[string]string
	Version    int
	Score      float64
	Status     ClearancePolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearancePolicy) IsTerminal() bool {
	switch c.Status {
	case ClearancePolicyStatusFailed:
		return true
	}
	return false
}

func (c *ClearancePolicy) CanMoveTo(next ClearancePolicyStatus) bool {
	switch c.Status {
	case ClearancePolicyStatusNew:
		switch next {
		case ClearancePolicyStatusRunning:
			return true
		}
		return false
	case ClearancePolicyStatusQueued:
		return next == ClearancePolicyStatusFailed
	case ClearancePolicyStatusRunning:
		switch next {
		case ClearancePolicyStatusDone, ClearancePolicyStatusFailed:
			return true
		}
		return false
	case ClearancePolicyStatusDone:
		return next == ClearancePolicyStatusFailed
	}
	return false
}

func (c *ClearancePolicy) MoveTo(next ClearancePolicyStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance policy %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *ClearancePolicy) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ClearancePolicy) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *ClearancePolicy) AdjustedLoad() float64 {
	return math.Round((c.Rate+float64(c.Version))*100) / 100
}

func (c *ClearancePolicy) Copy() *ClearancePolicy {
	return &ClearancePolicy{
		Code:       c.Code,
		Name:       c.Name,
		Rate:       c.Rate,
		Channel:    c.Channel,
		Timezone:   c.Timezone,
		EndsAt:     c.EndsAt,
		PromoCode:  c.PromoCode,
		Segment:    c.Segment,
		Attributes: c.Attributes,
		Version:    c.Version,
		Score:      c.Score,
		Status:     c.Status,
	}
}

func (c *ClearancePolicy) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearancePolicy starts a clearance policy in status new.
func NewClearancePolicy(code string, name string) *ClearancePolicy {
	return &ClearancePolicy{
		Code:       code,
		Name:       name,
		Rate:       0.0,
		Channel:    "",
		Timezone:   "",
		EndsAt:     0,
		PromoCode:  "",
		Segment:    "",
		Attributes: map[string]string{},
		Version:    0,
		Score:      0.0,
		Status:     ClearancePolicyStatusNew,
	}
}
