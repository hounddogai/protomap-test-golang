package planprofile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptivePromoPlanWindowStatus where a adaptive promo plan window is in its life cycle.
type AdaptivePromoPlanWindowStatus string

const (
	AdaptivePromoPlanWindowStatusDraft     AdaptivePromoPlanWindowStatus = "draft"
	AdaptivePromoPlanWindowStatusPending   AdaptivePromoPlanWindowStatus = "pending"
	AdaptivePromoPlanWindowStatusActive    AdaptivePromoPlanWindowStatus = "active"
	AdaptivePromoPlanWindowStatusSuspended AdaptivePromoPlanWindowStatus = "suspended"
	AdaptivePromoPlanWindowStatusClosed    AdaptivePromoPlanWindowStatus = "closed"
)

// AdaptivePromoPlanWindow is one adaptive promo plan window, with what the planners need to act on it.
type AdaptivePromoPlanWindow struct {
	Code      string
	Label     string
	StoreID   string
	CreatedAt int
	Amount    float64
	Currency  string
	UnitPrice float64
	Active    bool
	Region    string
	Summary   string
	Status    AdaptivePromoPlanWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePromoPlanWindow) IsTerminal() bool {
	switch a.Status {
	case AdaptivePromoPlanWindowStatusClosed:
		return true
	}
	return false
}

func (a *AdaptivePromoPlanWindow) CanMoveTo(next AdaptivePromoPlanWindowStatus) bool {
	switch a.Status {
	case AdaptivePromoPlanWindowStatusDraft:
		return next == AdaptivePromoPlanWindowStatusPending || next == AdaptivePromoPlanWindowStatusClosed
	case AdaptivePromoPlanWindowStatusPending:
		switch next {
		case AdaptivePromoPlanWindowStatusActive:
			return true
		}
		return false
	case AdaptivePromoPlanWindowStatusActive:
		switch next {
		case AdaptivePromoPlanWindowStatusSuspended:
			return true
		}
		return false
	case AdaptivePromoPlanWindowStatusSuspended:
		return next == AdaptivePromoPlanWindowStatusClosed
	}
	return false
}

func (a *AdaptivePromoPlanWindow) MoveTo(next AdaptivePromoPlanWindowStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive promo plan window %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptivePromoPlanWindow) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AdaptivePromoPlanWindow) NetTotal() float64 {
	return math.Round((float64(a.CreatedAt)+a.UnitPrice)*100) / 100
}

func (a *AdaptivePromoPlanWindow) Copy() *AdaptivePromoPlanWindow {
	return &AdaptivePromoPlanWindow{
		Code:      a.Code,
		Label:     a.Label,
		StoreID:   a.StoreID,
		CreatedAt: a.CreatedAt,
		Amount:    a.Amount,
		Currency:  a.Currency,
		UnitPrice: a.UnitPrice,
		Active:    a.Active,
		Region:    a.Region,
		Summary:   a.Summary,
		Status:    a.Status,
	}
}

func (a *AdaptivePromoPlanWindow) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAdaptivePromoPlanWindow starts a adaptive promo plan window in status draft.
func NewAdaptivePromoPlanWindow(code string, label string) *AdaptivePromoPlanWindow {
	return &AdaptivePromoPlanWindow{
		Code:      code,
		Label:     label,
		StoreID:   "",
		CreatedAt: 0,
		Amount:    0.0,
		Currency:  "",
		UnitPrice: 0.0,
		Active:    false,
		Region:    "",
		Summary:   "",
		Status:    AdaptivePromoPlanWindowStatusDraft,
	}
}

// AdaptivePromoPlanWindowFactor is one step of the adaptive promo plan window calculation.
type AdaptivePromoPlanWindowFactor interface {
	Describe() string
	Adjust(item *AdaptivePromoPlanWindow, value float64) float64
}

type RegionAdaptivePromoPlanWindowAdjuster struct {
	Factors map[string]float64
}

var _ AdaptivePromoPlanWindowFactor = (*RegionAdaptivePromoPlanWindowAdjuster)(nil)

func (r *RegionAdaptivePromoPlanWindowAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAdaptivePromoPlanWindowAdjuster) Adjust(item *AdaptivePromoPlanWindow, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AdaptivePromoPlanWindowUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ AdaptivePromoPlanWindowFactor = (*AdaptivePromoPlanWindowUnitPriceOffsetAdjuster)(nil)

func (a *AdaptivePromoPlanWindowUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", a.Weight)
}

func (a *AdaptivePromoPlanWindowUnitPriceOffsetAdjuster) Adjust(item *AdaptivePromoPlanWindow, value float64) float64 {
	return value + item.UnitPrice*a.Weight
}

type FlaggedAdaptivePromoPlanWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AdaptivePromoPlanWindowFactor = (*FlaggedAdaptivePromoPlanWindowAdjuster)(nil)

func (f *FlaggedAdaptivePromoPlanWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAdaptivePromoPlanWindowAdjuster) Adjust(item *AdaptivePromoPlanWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AdaptivePromoPlanWindowEngine runs the adaptive promo plan window steps in order and keeps a trace of each.
type AdaptivePromoPlanWindowEngine struct {
	Steps   []AdaptivePromoPlanWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptivePromoPlanWindowEngine) Evaluate(item *AdaptivePromoPlanWindow) float64 {
	current := item.NetTotal()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptivePromoPlanWindowEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptivePromoPlanWindowEngine) EvaluateAll(items []*AdaptivePromoPlanWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAdaptivePromoPlanWindowEngine(flagsValue *flags.Registry) *AdaptivePromoPlanWindowEngine {
	return &AdaptivePromoPlanWindowEngine{
		Steps: []AdaptivePromoPlanWindowFactor{
			&RegionAdaptivePromoPlanWindowAdjuster{
				Factors: map[string]float64{"central": 1.28, "online": 1.21, "west": 0.77},
			},
			&AdaptivePromoPlanWindowUnitPriceOffsetAdjuster{Weight: 0.22},
			&FlaggedAdaptivePromoPlanWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "adaptive-promo-plan-window-capped",
				Percent: -7.8,
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 49336.9,
	}
}

// AdaptivePromoPlanWindowView how screens and exports show a adaptive promo plan window.
type AdaptivePromoPlanWindowView struct {
	Code          string
	Label         string
	StoreID       string
	CreatedAtText string
	Amount        string
	CurrencyText  string
	UnitPrice     string
	Active        string
	Region        string
	SummaryText   string
	StatusLabel   string
}

func ToAdaptivePromoPlanWindowView(item *AdaptivePromoPlanWindow) *AdaptivePromoPlanWindowView {
	return &AdaptivePromoPlanWindowView{
		Code:          item.Code,
		Label:         item.Label,
		StoreID:       text.Truncate(item.StoreID, 40),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CurrencyText:  item.Currency,
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Active:        fmt.Sprintf("%v", item.Active),
		Region:        item.Region,
		SummaryText:   item.Summary,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePromoPlanWindowViews(items []*AdaptivePromoPlanWindow) []*AdaptivePromoPlanWindowView {
	views := []*AdaptivePromoPlanWindowView{}
	for _, item := range items {
		views = append(views, ToAdaptivePromoPlanWindowView(item))
	}
	return views
}

func SumAdaptivePromoPlanWindowView(view *AdaptivePromoPlanWindowView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedCreatedAt) + parsedAmount + parsedUnitPrice, nil
}

// NormalizeAdaptivePromoPlanWindowCode puts a adaptive promo plan window code in its canonical APPW- form.
func NormalizeAdaptivePromoPlanWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "APPW-") {
		return clean
	}
	return fmt.Sprintf("APPW-%v", strings.ReplaceAll(clean, " ", "-"))
}

// AdaptivePromoPlanWindowBudgetFit counts how many amounts fit in a budget of 19576.0, in order.
func AdaptivePromoPlanWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19576.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeAdaptivePromoPlanWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AdaptivePromoPlanWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
