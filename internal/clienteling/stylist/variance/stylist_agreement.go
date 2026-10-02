package variance

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistAgreementStatus where a stylist agreement is in its life cycle.
type StylistAgreementStatus string

const (
	StylistAgreementStatusIdle     StylistAgreementStatus = "idle"
	StylistAgreementStatusWarming  StylistAgreementStatus = "warming"
	StylistAgreementStatusReady    StylistAgreementStatus = "ready"
	StylistAgreementStatusDraining StylistAgreementStatus = "draining"
	StylistAgreementStatusStopped  StylistAgreementStatus = "stopped"
)

// StylistAgreement is one stylist agreement, with what the planners need to act on it.
type StylistAgreement struct {
	Code     string
	Name     string
	Ratio    float64
	Discount float64
	Checksum string
	Score    float64
	Pinned   bool
	PackSize int
	SKU      string
	Priority int
	Status   StylistAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistAgreement) IsTerminal() bool {
	switch s.Status {
	case StylistAgreementStatusStopped:
		return true
	}
	return false
}

func (s *StylistAgreement) CanMoveTo(next StylistAgreementStatus) bool {
	switch s.Status {
	case StylistAgreementStatusIdle:
		return next == StylistAgreementStatusDraining || next == StylistAgreementStatusStopped
	case StylistAgreementStatusWarming:
		switch next {
		case StylistAgreementStatusReady:
			return true
		}
		return false
	case StylistAgreementStatusReady:
		switch next {
		case StylistAgreementStatusDraining, StylistAgreementStatusStopped:
			return true
		}
		return false
	case StylistAgreementStatusDraining:
		switch next {
		case StylistAgreementStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *StylistAgreement) MoveTo(next StylistAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistAgreement) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *StylistAgreement) NetLoad() float64 {
	return math.Round(float64(s.Priority)*s.Ratio*100) / 100
}

func (s *StylistAgreement) Copy() *StylistAgreement {
	return &StylistAgreement{
		Code:     s.Code,
		Name:     s.Name,
		Ratio:    s.Ratio,
		Discount: s.Discount,
		Checksum: s.Checksum,
		Score:    s.Score,
		Pinned:   s.Pinned,
		PackSize: s.PackSize,
		SKU:      s.SKU,
		Priority: s.Priority,
		Status:   s.Status,
	}
}

func (s *StylistAgreement) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStylistAgreement starts a stylist agreement in status idle.
func NewStylistAgreement(code string, name string) *StylistAgreement {
	return &StylistAgreement{
		Code:     code,
		Name:     name,
		Ratio:    0.0,
		Discount: 0.0,
		Checksum: "",
		Score:    0.0,
		Pinned:   false,
		PackSize: 0,
		SKU:      "",
		Priority: 0,
		Status:   StylistAgreementStatusIdle,
	}
}

// StylistAgreementRule is a rule a stylist agreement must pass. Check returns its problems, or none.
type StylistAgreementRule interface {
	Check(item *StylistAgreement) []string
}

type StylistAgreementRatioRangeRule struct {
	Min float64
	Max float64
}

var _ StylistAgreementRule = (*StylistAgreementRatioRangeRule)(nil)

func (s *StylistAgreementRatioRangeRule) Check(item *StylistAgreement) []string {
	value := item.Ratio
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistAgreementCodeLengthRule struct {
	MaxLength int
}

var _ StylistAgreementRule = (*StylistAgreementCodeLengthRule)(nil)

func (s *StylistAgreementCodeLengthRule) Check(item *StylistAgreement) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistAgreementPinnedGuardRule struct {
	Limit float64
}

var _ StylistAgreementRule = (*StylistAgreementPinnedGuardRule)(nil)

func (s *StylistAgreementPinnedGuardRule) Check(item *StylistAgreement) []string {
	if item.Pinned && item.Ratio > s.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while pinned", item.Ratio, s.Limit)}
	}
	return []string{}
}

type StylistAgreementNameLengthRule struct {
	MaxLength int
}

var _ StylistAgreementRule = (*StylistAgreementNameLengthRule)(nil)

func (s *StylistAgreementNameLengthRule) Check(item *StylistAgreement) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StylistAgreementValidator runs every rule of a stylist agreement.
type StylistAgreementValidator struct {
	Rules []StylistAgreementRule
}

func (s *StylistAgreementValidator) Validate(item *StylistAgreement) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistAgreementValidator) RequireValid(item *StylistAgreement) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistAgreementValidator) ValidateAll(items []*StylistAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistAgreementValidator() *StylistAgreementValidator {
	return &StylistAgreementValidator{
		Rules: []StylistAgreementRule{
			&StylistAgreementRatioRangeRule{Min: 1.7, Max: 2408.3},
			&StylistAgreementCodeLengthRule{MaxLength: 1000},
			&StylistAgreementPinnedGuardRule{Limit: 8.2},
			&StylistAgreementNameLengthRule{MaxLength: 1000},
		},
	}
}

func StylistAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ClassifyStylistAgreement names the band a stylist agreement score falls in.
func ClassifyStylistAgreement(score float64) string {
	if score < 13.5 {
		return "high"
	}
	if score < 63.8 {
		return "medium"
	}
	if score < 77.8 {
		return "watch"
	}
	if score < 90.1 {
		return "critical"
	}
	return "low"
}
