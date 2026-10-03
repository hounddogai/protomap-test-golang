package rollup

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

// HandoverRequestStatus where a handover request is in its life cycle.
type HandoverRequestStatus string

const (
	HandoverRequestStatusIdle     HandoverRequestStatus = "idle"
	HandoverRequestStatusWarming  HandoverRequestStatus = "warming"
	HandoverRequestStatusReady    HandoverRequestStatus = "ready"
	HandoverRequestStatusDraining HandoverRequestStatus = "draining"
	HandoverRequestStatusStopped  HandoverRequestStatus = "stopped"
)

// HandoverRequest is a handover request. Its code is unique within a tenant.
type HandoverRequest struct {
	Code        string
	Name        string
	ListPrice   float64
	Currency    string
	Segment     string
	ExternalRef string
	Archived    bool
	Ratio       float64
	SKU         string
	Threshold   float64
	Priority    int
	Status      HandoverRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverRequest) IsTerminal() bool {
	switch h.Status {
	case HandoverRequestStatusStopped:
		return true
	}
	return false
}

func (h *HandoverRequest) CanMoveTo(next HandoverRequestStatus) bool {
	switch h.Status {
	case HandoverRequestStatusIdle:
		return next == HandoverRequestStatusReady || next == HandoverRequestStatusDraining
	case HandoverRequestStatusWarming:
		return next == HandoverRequestStatusReady || next == HandoverRequestStatusStopped
	case HandoverRequestStatusReady:
		switch next {
		case HandoverRequestStatusDraining, HandoverRequestStatusStopped:
			return true
		}
		return false
	case HandoverRequestStatusDraining:
		switch next {
		case HandoverRequestStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverRequest) MoveTo(next HandoverRequestStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover request %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverRequest) Label() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Name)
}

func (h *HandoverRequest) AdjustedTotal() float64 {
	return math.Round((h.Threshold-h.Ratio)*100) / 100
}

func (h *HandoverRequest) Copy() *HandoverRequest {
	return &HandoverRequest{
		Code:        h.Code,
		Name:        h.Name,
		ListPrice:   h.ListPrice,
		Currency:    h.Currency,
		Segment:     h.Segment,
		ExternalRef: h.ExternalRef,
		Archived:    h.Archived,
		Ratio:       h.Ratio,
		SKU:         h.SKU,
		Threshold:   h.Threshold,
		Priority:    h.Priority,
		Status:      h.Status,
	}
}

func (h *HandoverRequest) GroupKey() string {
	return text.Normalize(h.Segment)
}

// NewHandoverRequest starts a handover request in status idle.
func NewHandoverRequest(code string, name string) *HandoverRequest {
	return &HandoverRequest{
		Code:        code,
		Name:        name,
		ListPrice:   0.0,
		Currency:    "",
		Segment:     "",
		ExternalRef: "",
		Archived:    false,
		Ratio:       0.0,
		SKU:         "",
		Threshold:   0.0,
		Priority:    0,
		Status:      HandoverRequestStatusIdle,
	}
}

// HandoverRequestStep is one step of the handover request calculation.
type HandoverRequestStep interface {
	Describe() string
	Adjust(item *HandoverRequest, value float64) float64
}

type CapHandoverRequestAdjuster struct {
	Cap float64
}

var _ HandoverRequestStep = (*CapHandoverRequestAdjuster)(nil)

func (c *CapHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverRequestAdjuster) Adjust(item *HandoverRequest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredHandoverRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverRequestStep = (*TieredHandoverRequestAdjuster)(nil)

func (thra *TieredHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thra.Bounds))
}

func (thra *TieredHandoverRequestAdjuster) Adjust(item *HandoverRequest, value float64) float64 {
	for index := range len(thra.Bounds) {
		if value <= thra.Bounds[index] && index < len(thra.Rates) {
			return value * thra.Rates[index]
		}
	}
	return value
}

type SegmentHandoverRequestAdjuster struct {
	Factors map[string]float64
}

var _ HandoverRequestStep = (*SegmentHandoverRequestAdjuster)(nil)

func (s *SegmentHandoverRequestAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentHandoverRequestAdjuster) Adjust(item *HandoverRequest, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentHandoverRequestAdjuster struct {
	Percent float64
}

var _ HandoverRequestStep = (*PercentHandoverRequestAdjuster)(nil)

func (p *PercentHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverRequestAdjuster) Adjust(item *HandoverRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingHandoverRequestAdjuster struct {
	Step float64
}

var _ HandoverRequestStep = (*RoundingHandoverRequestAdjuster)(nil)

func (r *RoundingHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverRequestAdjuster) Adjust(item *HandoverRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumHandoverRequestAdjuster struct {
	Minimum float64
}

var _ HandoverRequestStep = (*MinimumHandoverRequestAdjuster)(nil)

func (m *MinimumHandoverRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverRequestAdjuster) Adjust(item *HandoverRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoverRequestEngine runs the handover request steps in order and keeps a trace of each.
type HandoverRequestEngine struct {
	Steps   []HandoverRequestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverRequestEngine) Compute(item *HandoverRequest) float64 {
	current := item.AdjustedTotal()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverRequestEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverRequestEngine) EvaluateAll(items []*HandoverRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoverRequestEngine() *HandoverRequestEngine {
	return &HandoverRequestEngine{
		Steps: []HandoverRequestStep{
			&CapHandoverRequestAdjuster{Cap: 46703.0},
			&TieredHandoverRequestAdjuster{Bounds: []float64{4074.0, 4944.0}, Rates: []float64{0.94, 0.83}},
			&SegmentHandoverRequestAdjuster{Factors: map[string]float64{"west": 1.35, "east": 0.94}},
			&PercentHandoverRequestAdjuster{Percent: 24.0},
			&RoundingHandoverRequestAdjuster{Step: 0.1},
			&MinimumHandoverRequestAdjuster{Minimum: 17.9},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 63387.8,
	}
}

// HandoverRequestView how screens and exports show a handover request.
type HandoverRequestView struct {
	Code          string
	Name          string
	ListPriceText string
	CurrencyText  string
	Segment       string
	ExternalRef   string
	Archived      string
	Ratio         string
	SKU           string
	Threshold     string
	Priority      string
	StatusLabel   string
}

func ToHandoverRequestView(item *HandoverRequest) *HandoverRequestView {
	return &HandoverRequestView{
		Code:          item.Code,
		Name:          item.Name,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		CurrencyText:  item.Currency,
		Segment:       item.Segment,
		ExternalRef:   text.Truncate(item.ExternalRef, 80),
		Archived:      fmt.Sprintf("%v", item.Archived),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SKU:           item.SKU,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Priority:      strconv.Itoa(item.Priority),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverRequestViews(items []*HandoverRequest) []*HandoverRequestView {
	views := []*HandoverRequestView{}
	for _, item := range items {
		views = append(views, ToHandoverRequestView(item))
	}
	return views
}

func SumHandoverRequestView(view *HandoverRequestView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedListPrice + parsedRatio + parsedThreshold, nil
}

// HandoverRequestReport totals of handover requests by segment.
type HandoverRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverRequestReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"segment", "count", "total", "share"})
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

func BuildHandoverRequestReport(title string, items []*HandoverRequest, clockValue clock.Clock) *HandoverRequestReport {
	groups := collections.GroupBy(items, func(entry *HandoverRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoverRequest) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoverRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyHandoverRequest names the band a handover request score falls in.
func ClassifyHandoverRequest(score float64) string {
	if score < 39.9 {
		return "ok"
	}
	if score < 71.6 {
		return "critical"
	}
	if score < 88.3 {
		return "elevated"
	}
	return "high"
}

// HandoverRequestBudgetFit counts how many amounts fit in a budget of 9741.0, in order.
func HandoverRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9741.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func HandoverRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
