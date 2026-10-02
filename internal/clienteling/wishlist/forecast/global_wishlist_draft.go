package forecast

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalWishlistDraftStatus where a global wishlist draft is in its life cycle.
type GlobalWishlistDraftStatus string

const (
	GlobalWishlistDraftStatusRequested GlobalWishlistDraftStatus = "requested"
	GlobalWishlistDraftStatusGranted   GlobalWishlistDraftStatus = "granted"
	GlobalWishlistDraftStatusRevoked   GlobalWishlistDraftStatus = "revoked"
	GlobalWishlistDraftStatusExpired   GlobalWishlistDraftStatus = "expired"
)

// GlobalWishlistDraft is a global wishlist draft as the wishlist team keeps it.
type GlobalWishlistDraft struct {
	Code       string
	Label      string
	Weight     float64
	Attributes map[string]string
	StartsAt   int
	Archived   bool
	Reviewer   string
	PackSize   int
	Notes      string
	Status     GlobalWishlistDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalWishlistDraft) IsTerminal() bool {
	switch g.Status {
	case GlobalWishlistDraftStatusExpired:
		return true
	}
	return false
}

func (g *GlobalWishlistDraft) CanMoveTo(next GlobalWishlistDraftStatus) bool {
	switch g.Status {
	case GlobalWishlistDraftStatusRequested:
		switch next {
		case GlobalWishlistDraftStatusRevoked:
			return true
		}
		return false
	case GlobalWishlistDraftStatusGranted:
		return next == GlobalWishlistDraftStatusRevoked
	case GlobalWishlistDraftStatusRevoked:
		switch next {
		case GlobalWishlistDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalWishlistDraft) MoveTo(next GlobalWishlistDraftStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global wishlist draft %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.StartsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalWishlistDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global wishlist draft", g.Code)
}

func (g *GlobalWishlistDraft) Attribute(key string, fallback string) string {
	found, ok := g.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (g *GlobalWishlistDraft) EffectiveVolume() float64 {
	return math.Round((float64(g.StartsAt)-g.Weight)*100) / 100
}

func (g *GlobalWishlistDraft) Copy() *GlobalWishlistDraft {
	return &GlobalWishlistDraft{
		Code:       g.Code,
		Label:      g.Label,
		Weight:     g.Weight,
		Attributes: g.Attributes,
		StartsAt:   g.StartsAt,
		Archived:   g.Archived,
		Reviewer:   g.Reviewer,
		PackSize:   g.PackSize,
		Notes:      g.Notes,
		Status:     g.Status,
	}
}

func (g *GlobalWishlistDraft) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalWishlistDraft starts a global wishlist draft in status requested.
func NewGlobalWishlistDraft(code string, label string) *GlobalWishlistDraft {
	return &GlobalWishlistDraft{
		Code:       code,
		Label:      label,
		Weight:     0.0,
		Attributes: map[string]string{},
		StartsAt:   0,
		Archived:   false,
		Reviewer:   "",
		PackSize:   0,
		Notes:      "",
		Status:     GlobalWishlistDraftStatusRequested,
	}
}

// GlobalWishlistDraftAdjuster is one step of the global wishlist draft calculation.
type GlobalWishlistDraftAdjuster interface {
	Describe() string
	Adjust(item *GlobalWishlistDraft, value float64) float64
}

type MinimumGlobalWishlistDraftAdjuster struct {
	Minimum float64
}

var _ GlobalWishlistDraftAdjuster = (*MinimumGlobalWishlistDraftAdjuster)(nil)

func (m *MinimumGlobalWishlistDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalWishlistDraftAdjuster) Adjust(item *GlobalWishlistDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredGlobalWishlistDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalWishlistDraftAdjuster = (*TieredGlobalWishlistDraftAdjuster)(nil)

func (tgwda *TieredGlobalWishlistDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgwda.Bounds))
}

func (tgwda *TieredGlobalWishlistDraftAdjuster) Adjust(item *GlobalWishlistDraft, value float64) float64 {
	for index := range len(tgwda.Bounds) {
		if value <= tgwda.Bounds[index] && index < len(tgwda.Rates) {
			return value * tgwda.Rates[index]
		}
	}
	return value
}

type PercentGlobalWishlistDraftAdjuster struct {
	Percent float64
}

var _ GlobalWishlistDraftAdjuster = (*PercentGlobalWishlistDraftAdjuster)(nil)

func (p *PercentGlobalWishlistDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalWishlistDraftAdjuster) Adjust(item *GlobalWishlistDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapGlobalWishlistDraftAdjuster struct {
	Cap float64
}

var _ GlobalWishlistDraftAdjuster = (*CapGlobalWishlistDraftAdjuster)(nil)

func (c *CapGlobalWishlistDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalWishlistDraftAdjuster) Adjust(item *GlobalWishlistDraft, value float64) float64 {
	return min(value, c.Cap)
}

type GlobalWishlistDraftStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ GlobalWishlistDraftAdjuster = (*GlobalWishlistDraftStartsAtOffsetAdjuster)(nil)

func (g *GlobalWishlistDraftStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", g.Weight)
}

func (g *GlobalWishlistDraftStartsAtOffsetAdjuster) Adjust(item *GlobalWishlistDraft, value float64) float64 {
	return value + float64(item.StartsAt)*g.Weight
}

type LabelGlobalWishlistDraftAdjuster struct {
	Factors map[string]float64
}

var _ GlobalWishlistDraftAdjuster = (*LabelGlobalWishlistDraftAdjuster)(nil)

func (l *LabelGlobalWishlistDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelGlobalWishlistDraftAdjuster) Adjust(item *GlobalWishlistDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// GlobalWishlistDraftEngine runs the global wishlist draft steps in order and keeps a trace of each.
type GlobalWishlistDraftEngine struct {
	Steps   []GlobalWishlistDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalWishlistDraftEngine) Compute(item *GlobalWishlistDraft) float64 {
	current := item.EffectiveVolume()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalWishlistDraftEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalWishlistDraftEngine) EvaluateAll(items []*GlobalWishlistDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalWishlistDraftEngine() *GlobalWishlistDraftEngine {
	return &GlobalWishlistDraftEngine{
		Steps: []GlobalWishlistDraftAdjuster{
			&MinimumGlobalWishlistDraftAdjuster{Minimum: 7.4},
			&TieredGlobalWishlistDraftAdjuster{Bounds: []float64{3492.0, 8039.0}, Rates: []float64{0.98, 1.04}},
			&PercentGlobalWishlistDraftAdjuster{Percent: -10.2},
			&CapGlobalWishlistDraftAdjuster{Cap: 42796.0},
			&GlobalWishlistDraftStartsAtOffsetAdjuster{Weight: 1.77},
			&LabelGlobalWishlistDraftAdjuster{
				Factors: map[string]float64{"central": 1.38, "west": 1.39, "east": 0.93},
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 73197.7,
	}
}

// GlobalWishlistDraftBudgetFit counts how many amounts fit in a budget of 18176.0, in order.
func GlobalWishlistDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18176.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func GlobalWishlistDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
