package checkpoint

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffMetricStatus where a handoff metric is in its life cycle.
type HandoffMetricStatus string

const (
	HandoffMetricStatusCreated   HandoffMetricStatus = "created"
	HandoffMetricStatusValidated HandoffMetricStatus = "validated"
	HandoffMetricStatusPublished HandoffMetricStatus = "published"
	HandoffMetricStatusRetired   HandoffMetricStatus = "retired"
)

// HandoffMetric is the record of a handoff metric and its current status.
type HandoffMetric struct {
	Code      string
	Label     string
	SKU       string
	ExpiresAt int
	Quantity  int
	Source    string
	Status    HandoffMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffMetric) IsTerminal() bool {
	switch h.Status {
	case HandoffMetricStatusRetired:
		return true
	}
	return false
}

func (h *HandoffMetric) CanMoveTo(next HandoffMetricStatus) bool {
	switch h.Status {
	case HandoffMetricStatusCreated:
		return next == HandoffMetricStatusValidated || next == HandoffMetricStatusPublished
	case HandoffMetricStatusValidated:
		switch next {
		case HandoffMetricStatusPublished:
			return true
		}
		return false
	case HandoffMetricStatusPublished:
		switch next {
		case HandoffMetricStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffMetric) MoveTo(next HandoffMetricStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff metric %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffMetric) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handoff metric", h.Code)
}

func (h *HandoffMetric) WeightedTotal() float64 {
	return math.Round((float64(h.ExpiresAt)+float64(h.Quantity))*100) / 100
}

func (h *HandoffMetric) Copy() *HandoffMetric {
	return &HandoffMetric{
		Code:      h.Code,
		Label:     h.Label,
		SKU:       h.SKU,
		ExpiresAt: h.ExpiresAt,
		Quantity:  h.Quantity,
		Source:    h.Source,
		Status:    h.Status,
	}
}

func (h *HandoffMetric) GroupKey() string {
	return text.Normalize(h.Source)
}

// NewHandoffMetric starts a handoff metric in status created.
func NewHandoffMetric(code string, label string) *HandoffMetric {
	return &HandoffMetric{
		Code:      code,
		Label:     label,
		SKU:       "",
		ExpiresAt: 0,
		Quantity:  0,
		Source:    "",
		Status:    HandoffMetricStatusCreated,
	}
}

// HandoffMetricRule is a rule a handoff metric must pass. Check returns its problems, or none.
type HandoffMetricRule interface {
	Check(item *HandoffMetric) []string
}

type HandoffMetricCodePrefixRule struct {
	Prefix string
}

var _ HandoffMetricRule = (*HandoffMetricCodePrefixRule)(nil)

func (h *HandoffMetricCodePrefixRule) Check(item *HandoffMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffMetricSourceLengthRule struct {
	MaxLength int
}

var _ HandoffMetricRule = (*HandoffMetricSourceLengthRule)(nil)

func (h *HandoffMetricSourceLengthRule) Check(item *HandoffMetric) []string {
	size := len(item.Source)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffMetricLabelLengthRule struct {
	MaxLength int
}

var _ HandoffMetricRule = (*HandoffMetricLabelLengthRule)(nil)

func (h *HandoffMetricLabelLengthRule) Check(item *HandoffMetric) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffMetricExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ HandoffMetricRule = (*HandoffMetricExpiresAtRangeRule)(nil)

func (h *HandoffMetricExpiresAtRangeRule) Check(item *HandoffMetric) []string {
	value := item.ExpiresAt
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffMetricRequiredSKURule struct {
	Message string
}

var _ HandoffMetricRule = (*HandoffMetricRequiredSKURule)(nil)

func (h *HandoffMetricRequiredSKURule) Check(item *HandoffMetric) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffMetricValidator runs every rule of a handoff metric.
type HandoffMetricValidator struct {
	Rules []HandoffMetricRule
}

func (h *HandoffMetricValidator) Validate(item *HandoffMetric) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffMetricValidator) RequireValid(item *HandoffMetric) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffMetricValidator) ValidateAll(items []*HandoffMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffMetricValidator() *HandoffMetricValidator {
	return &HandoffMetricValidator{
		Rules: []HandoffMetricRule{
			&HandoffMetricCodePrefixRule{Prefix: "Q"},
			&HandoffMetricSourceLengthRule{MaxLength: 255},
			&HandoffMetricLabelLengthRule{MaxLength: 255},
			&HandoffMetricExpiresAtRangeRule{Min: 80, Max: 255},
			&HandoffMetricRequiredSKURule{Message: "handoff metric needs this field"},
		},
	}
}

// HandoffMetricReport totals of handoff metrics by source.
type HandoffMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffMetricReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoffMetricReport(title string, items []*HandoffMetric, clockValue clock.Clock) *HandoffMetricReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &HandoffMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func HandoffMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// HandoffMetricBudgetFit counts how many amounts fit in a budget of 86396.0, in order.
func HandoffMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 86396.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func HandoffMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
