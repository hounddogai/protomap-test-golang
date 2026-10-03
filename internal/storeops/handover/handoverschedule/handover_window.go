package handoverschedule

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

// HandoverWindowStatus where a handover window is in its life cycle.
type HandoverWindowStatus string

const (
	HandoverWindowStatusDraft     HandoverWindowStatus = "draft"
	HandoverWindowStatusPending   HandoverWindowStatus = "pending"
	HandoverWindowStatusActive    HandoverWindowStatus = "active"
	HandoverWindowStatusSuspended HandoverWindowStatus = "suspended"
	HandoverWindowStatusClosed    HandoverWindowStatus = "closed"
)

// HandoverWindow is one handover window, with what the planners need to act on it.
type HandoverWindow struct {
	Code         string
	Label        string
	Ceiling      float64
	Notes        string
	Visible      bool
	Summary      string
	LeadTimeDays int
	Cost         float64
	BatchSize    int
	Channel      string
	Status       HandoverWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverWindow) IsTerminal() bool {
	switch h.Status {
	case HandoverWindowStatusClosed:
		return true
	}
	return false
}

func (h *HandoverWindow) CanMoveTo(next HandoverWindowStatus) bool {
	switch h.Status {
	case HandoverWindowStatusDraft:
		return next == HandoverWindowStatusPending || next == HandoverWindowStatusActive
	case HandoverWindowStatusPending:
		return next == HandoverWindowStatusSuspended || next == HandoverWindowStatusClosed
	case HandoverWindowStatusActive:
		return next == HandoverWindowStatusSuspended
	case HandoverWindowStatusSuspended:
		switch next {
		case HandoverWindowStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverWindow) MoveTo(next HandoverWindowStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover window %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverWindow) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Label)
}

func (h *HandoverWindow) EffectiveVolume() float64 {
	return math.Round((h.Ceiling+float64(h.BatchSize))*100) / 100
}

func (h *HandoverWindow) Copy() *HandoverWindow {
	return &HandoverWindow{
		Code:         h.Code,
		Label:        h.Label,
		Ceiling:      h.Ceiling,
		Notes:        h.Notes,
		Visible:      h.Visible,
		Summary:      h.Summary,
		LeadTimeDays: h.LeadTimeDays,
		Cost:         h.Cost,
		BatchSize:    h.BatchSize,
		Channel:      h.Channel,
		Status:       h.Status,
	}
}

func (h *HandoverWindow) GroupKey() string {
	return text.Normalize(h.Channel)
}

// NewHandoverWindow starts a handover window in status draft.
func NewHandoverWindow(code string, label string) *HandoverWindow {
	return &HandoverWindow{
		Code:         code,
		Label:        label,
		Ceiling:      0.0,
		Notes:        "",
		Visible:      false,
		Summary:      "",
		LeadTimeDays: 0,
		Cost:         0.0,
		BatchSize:    0,
		Channel:      "",
		Status:       HandoverWindowStatusDraft,
	}
}

// HandoverWindowRule is a rule a handover window must pass. Check returns its problems, or none.
type HandoverWindowRule interface {
	Check(item *HandoverWindow) []string
}

type HandoverWindowVisibleGuardRule struct {
	Limit float64
}

var _ HandoverWindowRule = (*HandoverWindowVisibleGuardRule)(nil)

func (h *HandoverWindowVisibleGuardRule) Check(item *HandoverWindow) []string {
	if item.Visible && item.Ceiling > h.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while visible", item.Ceiling, h.Limit)}
	}
	return []string{}
}

type HandoverWindowLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ HandoverWindowRule = (*HandoverWindowLeadTimeDaysRangeRule)(nil)

func (h *HandoverWindowLeadTimeDaysRangeRule) Check(item *HandoverWindow) []string {
	value := item.LeadTimeDays
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverWindowAllowedCodeRule struct {
	Allowed []string
}

var _ HandoverWindowRule = (*HandoverWindowAllowedCodeRule)(nil)

func (h *HandoverWindowAllowedCodeRule) Check(item *HandoverWindow) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type HandoverWindowCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverWindowRule = (*HandoverWindowCeilingRangeRule)(nil)

func (h *HandoverWindowCeilingRangeRule) Check(item *HandoverWindow) []string {
	value := item.Ceiling
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, h.Max))
	}
	return problems
}

// HandoverWindowValidator runs every rule of a handover window.
type HandoverWindowValidator struct {
	Rules []HandoverWindowRule
}

func (h *HandoverWindowValidator) Validate(item *HandoverWindow) []string {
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

func (h *HandoverWindowValidator) RequireValid(item *HandoverWindow) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverWindowValidator) ValidateAll(items []*HandoverWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverWindowValidator() *HandoverWindowValidator {
	return &HandoverWindowValidator{
		Rules: []HandoverWindowRule{
			&HandoverWindowVisibleGuardRule{Limit: 0.1},
			&HandoverWindowLeadTimeDaysRangeRule{Min: 80, Max: 1000},
			&HandoverWindowAllowedCodeRule{Allowed: []string{"pending", "adaptive"}},
			&HandoverWindowCeilingRangeRule{Min: 0.4, Max: 1380.4},
		},
	}
}

// HandoverWindowView how screens and exports show a handover window.
type HandoverWindowView struct {
	CodeText     string
	Label        string
	CeilingText  string
	Notes        string
	Visible      string
	Summary      string
	LeadTimeDays string
	CostText     string
	BatchSize    string
	Channel      string
	StatusLabel  string
}

func ToHandoverWindowView(item *HandoverWindow) *HandoverWindowView {
	return &HandoverWindowView{
		CodeText:     item.Code,
		Label:        item.Label,
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Notes:        item.Notes,
		Visible:      fmt.Sprintf("%v", item.Visible),
		Summary:      item.Summary,
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Channel:      item.Channel,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverWindowViews(items []*HandoverWindow) []*HandoverWindowView {
	views := []*HandoverWindowView{}
	for _, item := range items {
		views = append(views, ToHandoverWindowView(item))
	}
	return views
}

func SumHandoverWindowView(view *HandoverWindowView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCeiling + float64(parsedLeadTimeDays) + parsedCost, nil
}

// HandoverWindowReport totals of handover windows by channel.
type HandoverWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverWindowReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"channel", "count", "total", "share"})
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

func BuildHandoverWindowReport(title string, items []*HandoverWindow, clockValue clock.Clock) *HandoverWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &HandoverWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverWindowBudgetFit counts how many amounts fit in a budget of 31660.0, in order.
func HandoverWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31660.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeHandoverWindowCode puts a handover window code in its canonical HW- form.
func NormalizeHandoverWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HW-") {
		return clean
	}
	return fmt.Sprintf("HW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoverWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func HandoverWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.28
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
