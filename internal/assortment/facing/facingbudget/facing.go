package facingbudget

import (
	"fmt"
	"math"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingPolicyStatus where a facing policy is in its life cycle.
type FacingPolicyStatus string

const (
	FacingPolicyStatusRequested FacingPolicyStatus = "requested"
	FacingPolicyStatusGranted   FacingPolicyStatus = "granted"
	FacingPolicyStatusRevoked   FacingPolicyStatus = "revoked"
	FacingPolicyStatusExpired   FacingPolicyStatus = "expired"
)

// FacingPolicy is a facing policy. Its code is unique within a tenant.
type FacingPolicy struct {
	Code     string
	Title    string
	Score    float64
	EndsAt   int
	Segment  string
	Reviewer string
	StartsAt int
	Checksum string
	Status   FacingPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingPolicy) IsTerminal() bool {
	switch f.Status {
	case FacingPolicyStatusExpired:
		return true
	}
	return false
}

func (f *FacingPolicy) CanMoveTo(next FacingPolicyStatus) bool {
	switch f.Status {
	case FacingPolicyStatusRequested:
		return next == FacingPolicyStatusRevoked
	case FacingPolicyStatusGranted:
		switch next {
		case FacingPolicyStatusExpired:
			return true
		}
		return false
	case FacingPolicyStatusRevoked:
		switch next {
		case FacingPolicyStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FacingPolicy) MoveTo(next FacingPolicyStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing policy %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *FacingPolicy) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FacingPolicy) EffectiveValue() float64 {
	return math.Round((float64(f.StartsAt)+f.Score)*100) / 100
}

func (f *FacingPolicy) Copy() *FacingPolicy {
	return &FacingPolicy{
		Code:     f.Code,
		Title:    f.Title,
		Score:    f.Score,
		EndsAt:   f.EndsAt,
		Segment:  f.Segment,
		Reviewer: f.Reviewer,
		StartsAt: f.StartsAt,
		Checksum: f.Checksum,
		Status:   f.Status,
	}
}

func (f *FacingPolicy) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFacingPolicy starts a facing policy in status requested.
func NewFacingPolicy(code string, title string) *FacingPolicy {
	return &FacingPolicy{
		Code:     code,
		Title:    title,
		Score:    0.0,
		EndsAt:   0,
		Segment:  "",
		Reviewer: "",
		StartsAt: 0,
		Checksum: "",
		Status:   FacingPolicyStatusRequested,
	}
}
