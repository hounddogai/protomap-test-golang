// Package draft holds the default endless aisle draft records of omnichannel's endless aisle work, and the
// rules, stores, and calculations around them.
package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultEndlessAisleDraftStatus where a default endless aisle draft is in its life cycle.
type DefaultEndlessAisleDraftStatus string

const (
	DefaultEndlessAisleDraftStatusOpen     DefaultEndlessAisleDraftStatus = "open"
	DefaultEndlessAisleDraftStatusInReview DefaultEndlessAisleDraftStatus = "in_review"
	DefaultEndlessAisleDraftStatusResolved DefaultEndlessAisleDraftStatus = "resolved"
	DefaultEndlessAisleDraftStatusReopened DefaultEndlessAisleDraftStatus = "reopened"
	DefaultEndlessAisleDraftStatusArchived DefaultEndlessAisleDraftStatus = "archived"
)

// DefaultEndlessAisleDraft is the record of a default endless aisle draft and its current status.
type DefaultEndlessAisleDraft struct {
	Code      string
	Label     string
	Ceiling   float64
	VendorID  string
	UnitPrice float64
	Archived  bool
	Status    DefaultEndlessAisleDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultEndlessAisleDraft) IsTerminal() bool {
	switch d.Status {
	case DefaultEndlessAisleDraftStatusArchived:
		return true
	}
	return false
}

func (d *DefaultEndlessAisleDraft) CanMoveTo(next DefaultEndlessAisleDraftStatus) bool {
	switch d.Status {
	case DefaultEndlessAisleDraftStatusOpen:
		return next == DefaultEndlessAisleDraftStatusResolved || next == DefaultEndlessAisleDraftStatusArchived
	case DefaultEndlessAisleDraftStatusInReview:
		return next == DefaultEndlessAisleDraftStatusResolved || next == DefaultEndlessAisleDraftStatusArchived
	case DefaultEndlessAisleDraftStatusResolved:
		return next == DefaultEndlessAisleDraftStatusReopened
	case DefaultEndlessAisleDraftStatusReopened:
		switch next {
		case DefaultEndlessAisleDraftStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultEndlessAisleDraft) MoveTo(next DefaultEndlessAisleDraftStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default endless aisle draft %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultEndlessAisleDraft) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DefaultEndlessAisleDraft) EffectiveValue() float64 {
	return math.Round(d.Ceiling*d.UnitPrice*100) / 100
}

func (d *DefaultEndlessAisleDraft) Copy() *DefaultEndlessAisleDraft {
	return &DefaultEndlessAisleDraft{
		Code:      d.Code,
		Label:     d.Label,
		Ceiling:   d.Ceiling,
		VendorID:  d.VendorID,
		UnitPrice: d.UnitPrice,
		Archived:  d.Archived,
		Status:    d.Status,
	}
}

func (d *DefaultEndlessAisleDraft) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultEndlessAisleDraft starts a default endless aisle draft in status open.
func NewDefaultEndlessAisleDraft(code string, label string) *DefaultEndlessAisleDraft {
	return &DefaultEndlessAisleDraft{
		Code:      code,
		Label:     label,
		Ceiling:   0.0,
		VendorID:  "",
		UnitPrice: 0.0,
		Archived:  false,
		Status:    DefaultEndlessAisleDraftStatusOpen,
	}
}

// DefaultEndlessAisleDraftRule is a rule a default endless aisle draft must pass. Check returns its problems,
// or none.
type DefaultEndlessAisleDraftRule interface {
	Check(item *DefaultEndlessAisleDraft) []string
}

type DefaultEndlessAisleDraftVendorIDLengthRule struct {
	MaxLength int
}

var _ DefaultEndlessAisleDraftRule = (*DefaultEndlessAisleDraftVendorIDLengthRule)(nil)

func (d *DefaultEndlessAisleDraftVendorIDLengthRule) Check(item *DefaultEndlessAisleDraft) []string {
	size := len(item.VendorID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultEndlessAisleDraftAllowedVendorIDRule struct {
	Allowed []string
}

var _ DefaultEndlessAisleDraftRule = (*DefaultEndlessAisleDraftAllowedVendorIDRule)(nil)

func (d *DefaultEndlessAisleDraftAllowedVendorIDRule) Check(item *DefaultEndlessAisleDraft) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is unknown", item.VendorID)}
	}
	return []string{}
}

type DefaultEndlessAisleDraftRequiredCodeRule struct {
	Message string
}

var _ DefaultEndlessAisleDraftRule = (*DefaultEndlessAisleDraftRequiredCodeRule)(nil)

func (d *DefaultEndlessAisleDraftRequiredCodeRule) Check(item *DefaultEndlessAisleDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultEndlessAisleDraftRequiredLabelRule struct {
	Message string
}

var _ DefaultEndlessAisleDraftRule = (*DefaultEndlessAisleDraftRequiredLabelRule)(nil)

func (d *DefaultEndlessAisleDraftRequiredLabelRule) Check(item *DefaultEndlessAisleDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultEndlessAisleDraftValidator runs every rule of a default endless aisle draft.
type DefaultEndlessAisleDraftValidator struct {
	Rules []DefaultEndlessAisleDraftRule
}

func (d *DefaultEndlessAisleDraftValidator) Validate(item *DefaultEndlessAisleDraft) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultEndlessAisleDraftValidator) RequireValid(item *DefaultEndlessAisleDraft) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultEndlessAisleDraftValidator) ValidateAll(items []*DefaultEndlessAisleDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultEndlessAisleDraftValidator() *DefaultEndlessAisleDraftValidator {
	return &DefaultEndlessAisleDraftValidator{
		Rules: []DefaultEndlessAisleDraftRule{
			&DefaultEndlessAisleDraftVendorIDLengthRule{MaxLength: 86400},
			&DefaultEndlessAisleDraftAllowedVendorIDRule{Allowed: []string{}},
			&DefaultEndlessAisleDraftRequiredCodeRule{Message: "default endless aisle draft needs a value"},
			&DefaultEndlessAisleDraftRequiredLabelRule{Message: "default endless aisle draft needs a value"},
		},
	}
}

func MergeDefaultEndlessAisleDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultEndlessAisleDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func DefaultEndlessAisleDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyDefaultEndlessAisleDraft names the band a default endless aisle draft score falls in.
func ClassifyDefaultEndlessAisleDraft(score float64) string {
	if score < 42.1 {
		return "low"
	}
	if score < 47.5 {
		return "critical"
	}
	if score < 91.5 {
		return "high"
	}
	return "medium"
}
