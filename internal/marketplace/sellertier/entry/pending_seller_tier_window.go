package entry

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

// PendingSellerTierWindowStatus where a pending seller tier window is in its life cycle.
type PendingSellerTierWindowStatus string

const (
	PendingSellerTierWindowStatusRequested PendingSellerTierWindowStatus = "requested"
	PendingSellerTierWindowStatusGranted   PendingSellerTierWindowStatus = "granted"
	PendingSellerTierWindowStatusRevoked   PendingSellerTierWindowStatus = "revoked"
	PendingSellerTierWindowStatusExpired   PendingSellerTierWindowStatus = "expired"
)

// PendingSellerTierWindow is a pending seller tier window as the seller tier team keeps it.
type PendingSellerTierWindow struct {
	Code         string
	Label        string
	ContactEmail string
	Checksum     string
	Archived     bool
	Quantity     int
	Status       PendingSellerTierWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingSellerTierWindow) IsTerminal() bool {
	switch p.Status {
	case PendingSellerTierWindowStatusExpired:
		return true
	}
	return false
}

func (p *PendingSellerTierWindow) CanMoveTo(next PendingSellerTierWindowStatus) bool {
	switch p.Status {
	case PendingSellerTierWindowStatusRequested:
		return next == PendingSellerTierWindowStatusGranted || next == PendingSellerTierWindowStatusRevoked
	case PendingSellerTierWindowStatusGranted:
		switch next {
		case PendingSellerTierWindowStatusRevoked, PendingSellerTierWindowStatusExpired:
			return true
		}
		return false
	case PendingSellerTierWindowStatusRevoked:
		return next == PendingSellerTierWindowStatusExpired
	}
	return false
}

func (p *PendingSellerTierWindow) MoveTo(next PendingSellerTierWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending seller tier window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingSellerTierWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PendingSellerTierWindow) MeasuredValue() float64 {
	return float64(p.Quantity)
}

func (p *PendingSellerTierWindow) Copy() *PendingSellerTierWindow {
	return &PendingSellerTierWindow{
		Code:         p.Code,
		Label:        p.Label,
		ContactEmail: p.ContactEmail,
		Checksum:     p.Checksum,
		Archived:     p.Archived,
		Quantity:     p.Quantity,
		Status:       p.Status,
	}
}

func (p *PendingSellerTierWindow) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingSellerTierWindow starts a pending seller tier window in status requested.
func NewPendingSellerTierWindow(code string, label string) *PendingSellerTierWindow {
	return &PendingSellerTierWindow{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Checksum:     "",
		Archived:     false,
		Quantity:     0,
		Status:       PendingSellerTierWindowStatusRequested,
	}
}

// PendingSellerTierWindowFactor is one step of the pending seller tier window calculation.
type PendingSellerTierWindowFactor interface {
	Describe() string
	Adjust(item *PendingSellerTierWindow, value float64) float64
}

type PendingSellerTierWindowQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PendingSellerTierWindowFactor = (*PendingSellerTierWindowQuantityOffsetAdjuster)(nil)

func (p *PendingSellerTierWindowQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PendingSellerTierWindowQuantityOffsetAdjuster) Adjust(item *PendingSellerTierWindow, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

type RoundingPendingSellerTierWindowAdjuster struct {
	Step float64
}

var _ PendingSellerTierWindowFactor = (*RoundingPendingSellerTierWindowAdjuster)(nil)

func (r *RoundingPendingSellerTierWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingSellerTierWindowAdjuster) Adjust(item *PendingSellerTierWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPendingSellerTierWindowAdjuster struct {
	Minimum float64
}

var _ PendingSellerTierWindowFactor = (*MinimumPendingSellerTierWindowAdjuster)(nil)

func (m *MinimumPendingSellerTierWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingSellerTierWindowAdjuster) Adjust(item *PendingSellerTierWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingSellerTierWindowEngine runs the pending seller tier window steps in order and keeps a trace of each.
type PendingSellerTierWindowEngine struct {
	Steps   []PendingSellerTierWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingSellerTierWindowEngine) Run(item *PendingSellerTierWindow) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingSellerTierWindowEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingSellerTierWindowEngine) EvaluateAll(items []*PendingSellerTierWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPendingSellerTierWindowEngine() *PendingSellerTierWindowEngine {
	return &PendingSellerTierWindowEngine{
		Steps: []PendingSellerTierWindowFactor{
			&PendingSellerTierWindowQuantityOffsetAdjuster{Weight: 0.23},
			&RoundingPendingSellerTierWindowAdjuster{Step: 0.1},
			&MinimumPendingSellerTierWindowAdjuster{Minimum: 19.9},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 86809.9,
	}
}

// PendingSellerTierWindowReport totals of pending seller tier windows by label.
type PendingSellerTierWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingSellerTierWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingSellerTierWindowReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPendingSellerTierWindowReport(title string, items []*PendingSellerTierWindow, clockValue clock.Clock) *PendingSellerTierWindowReport {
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
	return &PendingSellerTierWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PendingSellerTierWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// PendingSellerTierWindowBudgetFit counts how many amounts fit in a budget of 21964.0, in order.
func PendingSellerTierWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21964.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePendingSellerTierWindowCode puts a pending seller tier window code in its canonical PSTW- form.
func NormalizePendingSellerTierWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSTW-") {
		return clean
	}
	return fmt.Sprintf("PSTW-%v", strings.ReplaceAll(clean, " ", "-"))
}
