package transferreservation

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

// LegacyTransferSegmentStatus where a legacy transfer segment is in its life cycle.
type LegacyTransferSegmentStatus string

const (
	LegacyTransferSegmentStatusProposed  LegacyTransferSegmentStatus = "proposed"
	LegacyTransferSegmentStatusApproved  LegacyTransferSegmentStatus = "approved"
	LegacyTransferSegmentStatusRejected  LegacyTransferSegmentStatus = "rejected"
	LegacyTransferSegmentStatusWithdrawn LegacyTransferSegmentStatus = "withdrawn"
)

// LegacyTransferSegment is one legacy transfer segment, with what the planners need to act on it.
type LegacyTransferSegment struct {
	Code        string
	Title       string
	ExternalRef string
	Visible     bool
	Limit       int
	Attributes  map[string]string
	Currency    string
	Status      LegacyTransferSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyTransferSegment) IsTerminal() bool {
	switch l.Status {
	case LegacyTransferSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyTransferSegment) CanMoveTo(next LegacyTransferSegmentStatus) bool {
	switch l.Status {
	case LegacyTransferSegmentStatusProposed:
		switch next {
		case LegacyTransferSegmentStatusApproved:
			return true
		}
		return false
	case LegacyTransferSegmentStatusApproved:
		return next == LegacyTransferSegmentStatusRejected || next == LegacyTransferSegmentStatusWithdrawn
	case LegacyTransferSegmentStatusRejected:
		return next == LegacyTransferSegmentStatusWithdrawn
	}
	return false
}

func (l *LegacyTransferSegment) MoveTo(next LegacyTransferSegmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy transfer segment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyTransferSegment) Label() string {
	return fmt.Sprintf("%v %v", "legacy transfer segment", l.Code)
}

func (l *LegacyTransferSegment) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LegacyTransferSegment) MeasuredValue() float64 {
	return float64(l.Limit)
}

func (l *LegacyTransferSegment) Copy() *LegacyTransferSegment {
	return &LegacyTransferSegment{
		Code:        l.Code,
		Title:       l.Title,
		ExternalRef: l.ExternalRef,
		Visible:     l.Visible,
		Limit:       l.Limit,
		Attributes:  l.Attributes,
		Currency:    l.Currency,
		Status:      l.Status,
	}
}

func (l *LegacyTransferSegment) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyTransferSegment starts a legacy transfer segment in status proposed.
func NewLegacyTransferSegment(code string, title string) *LegacyTransferSegment {
	return &LegacyTransferSegment{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		Visible:     false,
		Limit:       0,
		Attributes:  map[string]string{},
		Currency:    "",
		Status:      LegacyTransferSegmentStatusProposed,
	}
}

// LegacyTransferSegmentRule is a rule a legacy transfer segment must pass. Check returns its problems, or
// none.
type LegacyTransferSegmentRule interface {
	Check(item *LegacyTransferSegment) []string
}

type LegacyTransferSegmentRequiredCodeRule struct {
	Message string
}

var _ LegacyTransferSegmentRule = (*LegacyTransferSegmentRequiredCodeRule)(nil)

func (l *LegacyTransferSegmentRequiredCodeRule) Check(item *LegacyTransferSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyTransferSegmentCodeLengthRule struct {
	MaxLength int
}

var _ LegacyTransferSegmentRule = (*LegacyTransferSegmentCodeLengthRule)(nil)

func (l *LegacyTransferSegmentCodeLengthRule) Check(item *LegacyTransferSegment) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyTransferSegmentExternalRefLengthRule struct {
	MaxLength int
}

var _ LegacyTransferSegmentRule = (*LegacyTransferSegmentExternalRefLengthRule)(nil)

func (l *LegacyTransferSegmentExternalRefLengthRule) Check(item *LegacyTransferSegment) []string {
	size := len(item.ExternalRef)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyTransferSegmentValidator runs every rule of a legacy transfer segment.
type LegacyTransferSegmentValidator struct {
	Rules []LegacyTransferSegmentRule
}

func (l *LegacyTransferSegmentValidator) Validate(item *LegacyTransferSegment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyTransferSegmentValidator) RequireValid(item *LegacyTransferSegment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyTransferSegmentValidator) ValidateAll(items []*LegacyTransferSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyTransferSegmentValidator() *LegacyTransferSegmentValidator {
	return &LegacyTransferSegmentValidator{
		Rules: []LegacyTransferSegmentRule{
			&LegacyTransferSegmentRequiredCodeRule{Message: "legacy transfer segment needs a value"},
			&LegacyTransferSegmentCodeLengthRule{MaxLength: 32},
			&LegacyTransferSegmentExternalRefLengthRule{MaxLength: 86400},
		},
	}
}

// LegacyTransferSegmentReport totals of legacy transfer segments by title.
type LegacyTransferSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyTransferSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyTransferSegmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyTransferSegmentReport(title string, items []*LegacyTransferSegment, clockValue clock.Clock) *LegacyTransferSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &LegacyTransferSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LegacyTransferSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// LegacyTransferSegmentBudgetFit counts how many amounts fit in a budget of 55166.0, in order.
func LegacyTransferSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55166.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeLegacyTransferSegmentCode puts a legacy transfer segment code in its canonical LTS- form.
func NormalizeLegacyTransferSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LTS-") {
		return clean
	}
	return fmt.Sprintf("LTS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LegacyTransferSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
