package segment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryVarianceMappingStatus where a primary variance mapping is in its life cycle.
type PrimaryVarianceMappingStatus string

const (
	PrimaryVarianceMappingStatusOpen     PrimaryVarianceMappingStatus = "open"
	PrimaryVarianceMappingStatusInReview PrimaryVarianceMappingStatus = "in_review"
	PrimaryVarianceMappingStatusResolved PrimaryVarianceMappingStatus = "resolved"
	PrimaryVarianceMappingStatusReopened PrimaryVarianceMappingStatus = "reopened"
	PrimaryVarianceMappingStatusArchived PrimaryVarianceMappingStatus = "archived"
)

// PrimaryVarianceMapping is a primary variance mapping. Its code is unique within a tenant.
type PrimaryVarianceMapping struct {
	Code         string
	Label        string
	Source       string
	ExternalRef  string
	Country      string
	ShelfCode    string
	PackSize     int
	LeadTimeDays int
	Status       PrimaryVarianceMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryVarianceMapping) IsTerminal() bool {
	switch p.Status {
	case PrimaryVarianceMappingStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryVarianceMapping) CanMoveTo(next PrimaryVarianceMappingStatus) bool {
	switch p.Status {
	case PrimaryVarianceMappingStatusOpen:
		return next == PrimaryVarianceMappingStatusResolved
	case PrimaryVarianceMappingStatusInReview:
		switch next {
		case PrimaryVarianceMappingStatusResolved, PrimaryVarianceMappingStatusReopened:
			return true
		}
		return false
	case PrimaryVarianceMappingStatusResolved:
		switch next {
		case PrimaryVarianceMappingStatusReopened, PrimaryVarianceMappingStatusArchived:
			return true
		}
		return false
	case PrimaryVarianceMappingStatusReopened:
		switch next {
		case PrimaryVarianceMappingStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryVarianceMapping) MoveTo(next PrimaryVarianceMappingStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary variance mapping %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryVarianceMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PrimaryVarianceMapping) AdjustedVolume() float64 {
	return math.Round(float64(p.PackSize)*float64(p.LeadTimeDays)*100) / 100
}

func (p *PrimaryVarianceMapping) Copy() *PrimaryVarianceMapping {
	return &PrimaryVarianceMapping{
		Code:         p.Code,
		Label:        p.Label,
		Source:       p.Source,
		ExternalRef:  p.ExternalRef,
		Country:      p.Country,
		ShelfCode:    p.ShelfCode,
		PackSize:     p.PackSize,
		LeadTimeDays: p.LeadTimeDays,
		Status:       p.Status,
	}
}

func (p *PrimaryVarianceMapping) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPrimaryVarianceMapping starts a primary variance mapping in status open.
func NewPrimaryVarianceMapping(code string, label string) *PrimaryVarianceMapping {
	return &PrimaryVarianceMapping{
		Code:         code,
		Label:        label,
		Source:       "",
		ExternalRef:  "",
		Country:      "",
		ShelfCode:    "",
		PackSize:     0,
		LeadTimeDays: 0,
		Status:       PrimaryVarianceMappingStatusOpen,
	}
}

// PrimaryVarianceMappingRule is a rule a primary variance mapping must pass. Check returns its problems, or
// none.
type PrimaryVarianceMappingRule interface {
	Check(item *PrimaryVarianceMapping) []string
}

type PrimaryVarianceMappingRequiredExternalRefRule struct {
	Message string
}

var _ PrimaryVarianceMappingRule = (*PrimaryVarianceMappingRequiredExternalRefRule)(nil)

func (p *PrimaryVarianceMappingRequiredExternalRefRule) Check(item *PrimaryVarianceMapping) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryVarianceMappingRequiredLabelRule struct {
	Message string
}

var _ PrimaryVarianceMappingRule = (*PrimaryVarianceMappingRequiredLabelRule)(nil)

func (p *PrimaryVarianceMappingRequiredLabelRule) Check(item *PrimaryVarianceMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryVarianceMappingRequiredCodeRule struct {
	Message string
}

var _ PrimaryVarianceMappingRule = (*PrimaryVarianceMappingRequiredCodeRule)(nil)

func (p *PrimaryVarianceMappingRequiredCodeRule) Check(item *PrimaryVarianceMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryVarianceMappingExternalRefLengthRule struct {
	MaxLength int
}

var _ PrimaryVarianceMappingRule = (*PrimaryVarianceMappingExternalRefLengthRule)(nil)

func (p *PrimaryVarianceMappingExternalRefLengthRule) Check(item *PrimaryVarianceMapping) []string {
	size := len(item.ExternalRef)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryVarianceMappingSourceLengthRule struct {
	MaxLength int
}

var _ PrimaryVarianceMappingRule = (*PrimaryVarianceMappingSourceLengthRule)(nil)

func (p *PrimaryVarianceMappingSourceLengthRule) Check(item *PrimaryVarianceMapping) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryVarianceMappingCodePrefixRule struct {
	Prefix string
}

var _ PrimaryVarianceMappingRule = (*PrimaryVarianceMappingCodePrefixRule)(nil)

func (p *PrimaryVarianceMappingCodePrefixRule) Check(item *PrimaryVarianceMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PrimaryVarianceMappingValidator runs every rule of a primary variance mapping.
type PrimaryVarianceMappingValidator struct {
	Rules []PrimaryVarianceMappingRule
}

func (p *PrimaryVarianceMappingValidator) Validate(item *PrimaryVarianceMapping) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (p *PrimaryVarianceMappingValidator) RequireValid(item *PrimaryVarianceMapping) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryVarianceMappingValidator) ValidateAll(items []*PrimaryVarianceMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryVarianceMappingValidator() *PrimaryVarianceMappingValidator {
	return &PrimaryVarianceMappingValidator{
		Rules: []PrimaryVarianceMappingRule{
			&PrimaryVarianceMappingRequiredExternalRefRule{Message: "primary variance mapping needs this field"},
			&PrimaryVarianceMappingRequiredLabelRule{Message: "primary variance mapping needs this field"},
			&PrimaryVarianceMappingRequiredCodeRule{Message: "primary variance mapping needs a value"},
			&PrimaryVarianceMappingExternalRefLengthRule{MaxLength: 255},
			&PrimaryVarianceMappingSourceLengthRule{MaxLength: 86400},
			&PrimaryVarianceMappingCodePrefixRule{Prefix: "X"},
		},
	}
}

// PrimaryVarianceMappingReport totals of primary variance mappings by source.
type PrimaryVarianceMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryVarianceMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryVarianceMappingReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryVarianceMappingReport(title string, items []*PrimaryVarianceMapping, clockValue clock.Clock) *PrimaryVarianceMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &PrimaryVarianceMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PrimaryVarianceMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PrimaryVarianceMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PrimaryVarianceMappingBudgetFit counts how many amounts fit in a budget of 86059.0, in order.
func PrimaryVarianceMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86059.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePrimaryVarianceMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
