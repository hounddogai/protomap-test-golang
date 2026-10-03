// Package notice holds the listing notice records of assortment's listing work, and the rules, stores, and
// calculations around them.
package notice

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingNoticeStatus where a listing notice is in its life cycle.
type ListingNoticeStatus string

const (
	ListingNoticeStatusProposed  ListingNoticeStatus = "proposed"
	ListingNoticeStatusApproved  ListingNoticeStatus = "approved"
	ListingNoticeStatusRejected  ListingNoticeStatus = "rejected"
	ListingNoticeStatusWithdrawn ListingNoticeStatus = "withdrawn"
)

// ListingNotice is one listing notice, with what the planners need to act on it.
type ListingNotice struct {
	Code         string
	Name         string
	ContactEmail string
	Unit         string
	StartsAt     int
	Brand        string
	VendorID     string
	Notes        string
	BasketSize   int
	Archived     bool
	Status       ListingNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingNotice) IsTerminal() bool {
	switch l.Status {
	case ListingNoticeStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingNotice) CanMoveTo(next ListingNoticeStatus) bool {
	switch l.Status {
	case ListingNoticeStatusProposed:
		switch next {
		case ListingNoticeStatusApproved:
			return true
		}
		return false
	case ListingNoticeStatusApproved:
		return next == ListingNoticeStatusRejected || next == ListingNoticeStatusWithdrawn
	case ListingNoticeStatusRejected:
		switch next {
		case ListingNoticeStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingNotice) MoveTo(next ListingNoticeStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing notice %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *ListingNotice) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *ListingNotice) ProjectedVolume() float64 {
	return math.Round(float64(l.StartsAt)*float64(l.BasketSize)*100) / 100
}

func (l *ListingNotice) Copy() *ListingNotice {
	return &ListingNotice{
		Code:         l.Code,
		Name:         l.Name,
		ContactEmail: l.ContactEmail,
		Unit:         l.Unit,
		StartsAt:     l.StartsAt,
		Brand:        l.Brand,
		VendorID:     l.VendorID,
		Notes:        l.Notes,
		BasketSize:   l.BasketSize,
		Archived:     l.Archived,
		Status:       l.Status,
	}
}

func (l *ListingNotice) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewListingNotice starts a listing notice in status proposed.
func NewListingNotice(code string, name string) *ListingNotice {
	return &ListingNotice{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		Unit:         "",
		StartsAt:     0,
		Brand:        "",
		VendorID:     "",
		Notes:        "",
		BasketSize:   0,
		Archived:     false,
		Status:       ListingNoticeStatusProposed,
	}
}

// ListingNoticeRule is a rule a listing notice must pass. Check returns its problems, or none.
type ListingNoticeRule interface {
	Check(item *ListingNotice) []string
}

type ListingNoticeNameLengthRule struct {
	MaxLength int
}

var _ ListingNoticeRule = (*ListingNoticeNameLengthRule)(nil)

func (l *ListingNoticeNameLengthRule) Check(item *ListingNotice) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingNoticeRequiredUnitRule struct {
	Message string
}

var _ ListingNoticeRule = (*ListingNoticeRequiredUnitRule)(nil)

func (l *ListingNoticeRequiredUnitRule) Check(item *ListingNotice) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingNoticeRequiredCodeRule struct {
	Message string
}

var _ ListingNoticeRule = (*ListingNoticeRequiredCodeRule)(nil)

func (l *ListingNoticeRequiredCodeRule) Check(item *ListingNotice) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingNoticeAllowedContactEmailRule struct {
	Allowed []string
}

var _ ListingNoticeRule = (*ListingNoticeAllowedContactEmailRule)(nil)

func (l *ListingNoticeAllowedContactEmailRule) Check(item *ListingNotice) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is stale", item.ContactEmail)}
	}
	return []string{}
}

// ListingNoticeValidator runs every rule of a listing notice.
type ListingNoticeValidator struct {
	Rules []ListingNoticeRule
}

func (l *ListingNoticeValidator) Validate(item *ListingNotice) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingNoticeValidator) RequireValid(item *ListingNotice) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingNoticeValidator) ValidateAll(items []*ListingNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingNoticeValidator() *ListingNoticeValidator {
	return &ListingNoticeValidator{
		Rules: []ListingNoticeRule{
			&ListingNoticeNameLengthRule{MaxLength: 32},
			&ListingNoticeRequiredUnitRule{Message: "listing notice needs an entry"},
			&ListingNoticeRequiredCodeRule{Message: "listing notice needs this field"},
			&ListingNoticeAllowedContactEmailRule{Allowed: []string{"rolling"}},
		},
	}
}

// ListingNoticeStep is one step of the listing notice calculation.
type ListingNoticeStep interface {
	Describe() string
	Adjust(item *ListingNotice, value float64) float64
}

type CapListingNoticeAdjuster struct {
	Cap float64
}

var _ ListingNoticeStep = (*CapListingNoticeAdjuster)(nil)

func (c *CapListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingNoticeAdjuster) Adjust(item *ListingNotice, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumListingNoticeAdjuster struct {
	Minimum float64
}

var _ ListingNoticeStep = (*MinimumListingNoticeAdjuster)(nil)

func (m *MinimumListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingNoticeAdjuster) Adjust(item *ListingNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingNoticeAdjuster struct {
	Percent float64
}

var _ ListingNoticeStep = (*PercentListingNoticeAdjuster)(nil)

func (p *PercentListingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingNoticeAdjuster) Adjust(item *ListingNotice, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type UnitListingNoticeAdjuster struct {
	Factors map[string]float64
}

var _ ListingNoticeStep = (*UnitListingNoticeAdjuster)(nil)

func (u *UnitListingNoticeAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitListingNoticeAdjuster) Adjust(item *ListingNotice, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ListingNoticeEngine runs the listing notice steps in order and keeps a trace of each.
type ListingNoticeEngine struct {
	Steps   []ListingNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingNoticeEngine) Run(item *ListingNotice) float64 {
	current := item.ProjectedVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *ListingNoticeEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingNoticeEngine) EvaluateAll(items []*ListingNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultListingNoticeEngine() *ListingNoticeEngine {
	return &ListingNoticeEngine{
		Steps: []ListingNoticeStep{
			&CapListingNoticeAdjuster{Cap: 23567.0},
			&MinimumListingNoticeAdjuster{Minimum: 37.8},
			&PercentListingNoticeAdjuster{Percent: -11.1},
			&UnitListingNoticeAdjuster{Factors: map[string]float64{"south": 1.26, "retail": 0.71}},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 93279.2,
	}
}

func ListingNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func MergeListingNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
