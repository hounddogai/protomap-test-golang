package summary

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

// OutreachVarianceStatus where a outreach variance is in its life cycle.
type OutreachVarianceStatus string

const (
	OutreachVarianceStatusNew     OutreachVarianceStatus = "new"
	OutreachVarianceStatusQueued  OutreachVarianceStatus = "queued"
	OutreachVarianceStatusRunning OutreachVarianceStatus = "running"
	OutreachVarianceStatusDone    OutreachVarianceStatus = "done"
	OutreachVarianceStatusFailed  OutreachVarianceStatus = "failed"
)

// OutreachVariance is a outreach variance. Its code is unique within a tenant.
type OutreachVariance struct {
	Code       string
	Name       string
	GraceDays  int
	Channel    string
	MarginRate float64
	ShelfCode  string
	Quantity   int
	Status     OutreachVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachVariance) IsTerminal() bool {
	switch o.Status {
	case OutreachVarianceStatusFailed:
		return true
	}
	return false
}

func (o *OutreachVariance) CanMoveTo(next OutreachVarianceStatus) bool {
	switch o.Status {
	case OutreachVarianceStatusNew:
		return next == OutreachVarianceStatusDone
	case OutreachVarianceStatusQueued:
		return next == OutreachVarianceStatusFailed
	case OutreachVarianceStatusRunning:
		switch next {
		case OutreachVarianceStatusDone:
			return true
		}
		return false
	case OutreachVarianceStatusDone:
		switch next {
		case OutreachVarianceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachVariance) MoveTo(next OutreachVarianceStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach variance %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachVariance) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OutreachVariance) NetVolume() float64 {
	return math.Round(o.MarginRate*float64(o.GraceDays)*100) / 100
}

func (o *OutreachVariance) Copy() *OutreachVariance {
	return &OutreachVariance{
		Code:       o.Code,
		Name:       o.Name,
		GraceDays:  o.GraceDays,
		Channel:    o.Channel,
		MarginRate: o.MarginRate,
		ShelfCode:  o.ShelfCode,
		Quantity:   o.Quantity,
		Status:     o.Status,
	}
}

func (o *OutreachVariance) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOutreachVariance starts a outreach variance in status new.
func NewOutreachVariance(code string, name string) *OutreachVariance {
	return &OutreachVariance{
		Code:       code,
		Name:       name,
		GraceDays:  0,
		Channel:    "",
		MarginRate: 0.0,
		ShelfCode:  "",
		Quantity:   0,
		Status:     OutreachVarianceStatusNew,
	}
}

// OutreachVarianceRule is a rule a outreach variance must pass. Check returns its problems, or none.
type OutreachVarianceRule interface {
	Check(item *OutreachVariance) []string
}

type OutreachVarianceChannelLengthRule struct {
	MaxLength int
}

var _ OutreachVarianceRule = (*OutreachVarianceChannelLengthRule)(nil)

func (o *OutreachVarianceChannelLengthRule) Check(item *OutreachVariance) []string {
	size := len(item.Channel)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachVarianceGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ OutreachVarianceRule = (*OutreachVarianceGraceDaysRangeRule)(nil)

func (o *OutreachVarianceGraceDaysRangeRule) Check(item *OutreachVariance) []string {
	value := item.GraceDays
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachVarianceMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachVarianceRule = (*OutreachVarianceMarginRateRangeRule)(nil)

func (o *OutreachVarianceMarginRateRangeRule) Check(item *OutreachVariance) []string {
	value := item.MarginRate
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OutreachVarianceValidator runs every rule of a outreach variance.
type OutreachVarianceValidator struct {
	Rules []OutreachVarianceRule
}

func (o *OutreachVarianceValidator) Validate(item *OutreachVariance) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachVarianceValidator) RequireValid(item *OutreachVariance) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachVarianceValidator) ValidateAll(items []*OutreachVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachVarianceValidator() *OutreachVarianceValidator {
	return &OutreachVarianceValidator{
		Rules: []OutreachVarianceRule{
			&OutreachVarianceChannelLengthRule{MaxLength: 80},
			&OutreachVarianceGraceDaysRangeRule{Min: 32, Max: 3600},
			&OutreachVarianceMarginRateRangeRule{Min: 6.9, Max: 80.6},
		},
	}
}

// OutreachVarianceView how screens and exports show a outreach variance.
type OutreachVarianceView struct {
	Code         string
	Name         string
	GraceDays    string
	ChannelText  string
	MarginRate   string
	ShelfCode    string
	QuantityText string
	StatusLabel  string
}

func ToOutreachVarianceView(item *OutreachVariance) *OutreachVarianceView {
	return &OutreachVarianceView{
		Code:         text.Truncate(item.Code, 120),
		Name:         item.Name,
		GraceDays:    strconv.Itoa(item.GraceDays),
		ChannelText:  item.Channel,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ShelfCode:    text.Truncate(item.ShelfCode, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachVarianceViews(items []*OutreachVariance) []*OutreachVarianceView {
	views := []*OutreachVarianceView{}
	for _, item := range items {
		views = append(views, ToOutreachVarianceView(item))
	}
	return views
}

func SumOutreachVarianceView(view *OutreachVarianceView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedGraceDays) + parsedMarginRate + float64(parsedQuantity), nil
}

// OutreachVarianceReport totals of outreach variances by channel.
type OutreachVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachVarianceReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachVarianceReport(title string, items []*OutreachVariance, clockValue clock.Clock) *OutreachVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &OutreachVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func OutreachVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OutreachVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
