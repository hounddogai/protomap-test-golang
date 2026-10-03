// Package target holds the demand target records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package target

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

// DemandTargetStatus where a demand target is in its life cycle.
type DemandTargetStatus string

const (
	DemandTargetStatusNew     DemandTargetStatus = "new"
	DemandTargetStatusQueued  DemandTargetStatus = "queued"
	DemandTargetStatusRunning DemandTargetStatus = "running"
	DemandTargetStatusDone    DemandTargetStatus = "done"
	DemandTargetStatusFailed  DemandTargetStatus = "failed"
)

// DemandTarget is one demand target, with what the planners need to act on it.
type DemandTarget struct {
	Code       string
	Title      string
	BasketSize int
	UpdatedAt  int
	PromoCode  string
	Aisle      string
	ListPrice  float64
	OwnerID    string
	Sequence   int
	Status     DemandTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandTarget) IsTerminal() bool {
	switch d.Status {
	case DemandTargetStatusFailed:
		return true
	}
	return false
}

func (d *DemandTarget) CanMoveTo(next DemandTargetStatus) bool {
	switch d.Status {
	case DemandTargetStatusNew:
		switch next {
		case DemandTargetStatusDone:
			return true
		}
		return false
	case DemandTargetStatusQueued:
		return next == DemandTargetStatusDone
	case DemandTargetStatusRunning:
		return next == DemandTargetStatusDone
	case DemandTargetStatusDone:
		return next == DemandTargetStatusFailed
	}
	return false
}

func (d *DemandTarget) MoveTo(next DemandTargetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand target %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandTarget) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DemandTarget) AdjustedVolume() float64 {
	return math.Round((float64(d.Sequence)-float64(d.BasketSize))*100) / 100
}

func (d *DemandTarget) Copy() *DemandTarget {
	return &DemandTarget{
		Code:       d.Code,
		Title:      d.Title,
		BasketSize: d.BasketSize,
		UpdatedAt:  d.UpdatedAt,
		PromoCode:  d.PromoCode,
		Aisle:      d.Aisle,
		ListPrice:  d.ListPrice,
		OwnerID:    d.OwnerID,
		Sequence:   d.Sequence,
		Status:     d.Status,
	}
}

func (d *DemandTarget) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDemandTarget starts a demand target in status new.
func NewDemandTarget(code string, title string) *DemandTarget {
	return &DemandTarget{
		Code:       code,
		Title:      title,
		BasketSize: 0,
		UpdatedAt:  0,
		PromoCode:  "",
		Aisle:      "",
		ListPrice:  0.0,
		OwnerID:    "",
		Sequence:   0,
		Status:     DemandTargetStatusNew,
	}
}

// DemandTargetRule is a rule a demand target must pass. Check returns its problems, or none.
type DemandTargetRule interface {
	Check(item *DemandTarget) []string
}

type DemandTargetRequiredPromoCodeRule struct {
	Message string
}

var _ DemandTargetRule = (*DemandTargetRequiredPromoCodeRule)(nil)

func (d *DemandTargetRequiredPromoCodeRule) Check(item *DemandTarget) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandTargetCodePrefixRule struct {
	Prefix string
}

var _ DemandTargetRule = (*DemandTargetCodePrefixRule)(nil)

func (d *DemandTargetCodePrefixRule) Check(item *DemandTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DemandTargetBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ DemandTargetRule = (*DemandTargetBasketSizeRangeRule)(nil)

func (d *DemandTargetBasketSizeRangeRule) Check(item *DemandTarget) []string {
	value := item.BasketSize
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandTargetRequiredCodeRule struct {
	Message string
}

var _ DemandTargetRule = (*DemandTargetRequiredCodeRule)(nil)

func (d *DemandTargetRequiredCodeRule) Check(item *DemandTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandTargetRequiredTitleRule struct {
	Message string
}

var _ DemandTargetRule = (*DemandTargetRequiredTitleRule)(nil)

func (d *DemandTargetRequiredTitleRule) Check(item *DemandTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DemandTargetValidator runs every rule of a demand target.
type DemandTargetValidator struct {
	Rules []DemandTargetRule
}

func (d *DemandTargetValidator) Validate(item *DemandTarget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandTargetValidator) RequireValid(item *DemandTarget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandTargetValidator) ValidateAll(items []*DemandTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandTargetValidator() *DemandTargetValidator {
	return &DemandTargetValidator{
		Rules: []DemandTargetRule{
			&DemandTargetRequiredPromoCodeRule{Message: "demand target needs this field"},
			&DemandTargetCodePrefixRule{Prefix: "OPS"},
			&DemandTargetBasketSizeRangeRule{Min: 1000, Max: 3600},
			&DemandTargetRequiredCodeRule{Message: "demand target needs this field"},
			&DemandTargetRequiredTitleRule{Message: "demand target needs a value"},
		},
	}
}

// DemandTargetView how screens and exports show a demand target.
type DemandTargetView struct {
	Code          string
	TitleText     string
	BasketSize    string
	UpdatedAt     string
	PromoCodeText string
	AisleText     string
	ListPrice     string
	OwnerID       string
	Sequence      string
	StatusLabel   string
}

func ToDemandTargetView(item *DemandTarget) *DemandTargetView {
	return &DemandTargetView{
		Code:          item.Code,
		TitleText:     item.Title,
		BasketSize:    strconv.Itoa(item.BasketSize),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		PromoCodeText: text.Truncate(item.PromoCode, 64),
		AisleText:     item.Aisle,
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		OwnerID:       text.Truncate(item.OwnerID, 80),
		Sequence:      strconv.Itoa(item.Sequence),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDemandTargetViews(items []*DemandTarget) []*DemandTargetView {
	views := []*DemandTargetView{}
	for _, item := range items {
		views = append(views, ToDemandTargetView(item))
	}
	return views
}

func SumDemandTargetView(view *DemandTargetView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedUpdatedAt) + parsedListPrice, nil
}

// DemandTargetReport totals of demand targets by title.
type DemandTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandTargetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDemandTargetReport(title string, items []*DemandTarget, clockValue clock.Clock) *DemandTargetReport {
	groups := collections.GroupBy(items, func(entry *DemandTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DemandTarget) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &DemandTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeDemandTargetCode puts a demand target code in its canonical DT- form.
func NormalizeDemandTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DT-") {
		return clean
	}
	return fmt.Sprintf("DT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DemandTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
