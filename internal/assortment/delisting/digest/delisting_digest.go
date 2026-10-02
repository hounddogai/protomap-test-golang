// Package digest holds the delisting digest records of assortment's delisting work, and the rules, stores,
// and calculations around them.
package digest

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingDigestStatus where a delisting digest is in its life cycle.
type DelistingDigestStatus string

const (
	DelistingDigestStatusRequested DelistingDigestStatus = "requested"
	DelistingDigestStatusGranted   DelistingDigestStatus = "granted"
	DelistingDigestStatusRevoked   DelistingDigestStatus = "revoked"
	DelistingDigestStatusExpired   DelistingDigestStatus = "expired"
)

// DelistingDigest is one delisting digest, with what the planners need to act on it.
type DelistingDigest struct {
	Code        string
	Name        string
	Rate        float64
	Notes       string
	Amount      float64
	ExternalRef string
	Ratio       float64
	Checksum    string
	Channel     string
	Brand       string
	Status      DelistingDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingDigest) IsTerminal() bool {
	switch d.Status {
	case DelistingDigestStatusExpired:
		return true
	}
	return false
}

func (d *DelistingDigest) CanMoveTo(next DelistingDigestStatus) bool {
	switch d.Status {
	case DelistingDigestStatusRequested:
		switch next {
		case DelistingDigestStatusExpired:
			return true
		}
		return false
	case DelistingDigestStatusGranted:
		return next == DelistingDigestStatusRevoked
	case DelistingDigestStatusRevoked:
		switch next {
		case DelistingDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingDigest) MoveTo(next DelistingDigestStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting digest %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingDigest) Label() string {
	return fmt.Sprintf("%v %v", "delisting digest", d.Code)
}

func (d *DelistingDigest) AdjustedTotal() float64 {
	return math.Round((d.Ratio+d.Rate)*100) / 100
}

func (d *DelistingDigest) Copy() *DelistingDigest {
	return &DelistingDigest{
		Code:        d.Code,
		Name:        d.Name,
		Rate:        d.Rate,
		Notes:       d.Notes,
		Amount:      d.Amount,
		ExternalRef: d.ExternalRef,
		Ratio:       d.Ratio,
		Checksum:    d.Checksum,
		Channel:     d.Channel,
		Brand:       d.Brand,
		Status:      d.Status,
	}
}

func (d *DelistingDigest) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDelistingDigest starts a delisting digest in status requested.
func NewDelistingDigest(code string, name string) *DelistingDigest {
	return &DelistingDigest{
		Code:        code,
		Name:        name,
		Rate:        0.0,
		Notes:       "",
		Amount:      0.0,
		ExternalRef: "",
		Ratio:       0.0,
		Checksum:    "",
		Channel:     "",
		Brand:       "",
		Status:      DelistingDigestStatusRequested,
	}
}

// DelistingDigestRule is a rule a delisting digest must pass. Check returns its problems, or none.
type DelistingDigestRule interface {
	Check(item *DelistingDigest) []string
}

type DelistingDigestCodePrefixRule struct {
	Prefix string
}

var _ DelistingDigestRule = (*DelistingDigestCodePrefixRule)(nil)

func (d *DelistingDigestCodePrefixRule) Check(item *DelistingDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DelistingDigestAmountRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingDigestRule = (*DelistingDigestAmountRangeRule)(nil)

func (d *DelistingDigestAmountRangeRule) Check(item *DelistingDigest) []string {
	value := item.Amount
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingDigestRequiredNotesRule struct {
	Message string
}

var _ DelistingDigestRule = (*DelistingDigestRequiredNotesRule)(nil)

func (d *DelistingDigestRequiredNotesRule) Check(item *DelistingDigest) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingDigestRateRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingDigestRule = (*DelistingDigestRateRangeRule)(nil)

func (d *DelistingDigestRateRangeRule) Check(item *DelistingDigest) []string {
	value := item.Rate
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingDigestRequiredCodeRule struct {
	Message string
}

var _ DelistingDigestRule = (*DelistingDigestRequiredCodeRule)(nil)

func (d *DelistingDigestRequiredCodeRule) Check(item *DelistingDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingDigestRequiredExternalRefRule struct {
	Message string
}

var _ DelistingDigestRule = (*DelistingDigestRequiredExternalRefRule)(nil)

func (d *DelistingDigestRequiredExternalRefRule) Check(item *DelistingDigest) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingDigestValidator runs every rule of a delisting digest.
type DelistingDigestValidator struct {
	Rules []DelistingDigestRule
}

func (d *DelistingDigestValidator) Validate(item *DelistingDigest) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingDigestValidator) RequireValid(item *DelistingDigest) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingDigestValidator) ValidateAll(items []*DelistingDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingDigestValidator() *DelistingDigestValidator {
	return &DelistingDigestValidator{
		Rules: []DelistingDigestRule{
			&DelistingDigestCodePrefixRule{Prefix: "X"},
			&DelistingDigestAmountRangeRule{Min: 6.0, Max: 740.4},
			&DelistingDigestRequiredNotesRule{Message: "delisting digest needs this field"},
			&DelistingDigestRateRangeRule{Min: 5.4, Max: 3806.0},
			&DelistingDigestRequiredCodeRule{Message: "delisting digest needs an entry"},
			&DelistingDigestRequiredExternalRefRule{Message: "delisting digest needs a value"},
		},
	}
}

// DelistingDigestModifier is one step of the delisting digest calculation.
type DelistingDigestModifier interface {
	Describe() string
	Adjust(item *DelistingDigest, value float64) float64
}

type FlaggedDelistingDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingDigestModifier = (*FlaggedDelistingDigestAdjuster)(nil)

func (f *FlaggedDelistingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingDigestAdjuster) Adjust(item *DelistingDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDelistingDigestAdjuster struct {
	Percent float64
}

var _ DelistingDigestModifier = (*PercentDelistingDigestAdjuster)(nil)

func (p *PercentDelistingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingDigestAdjuster) Adjust(item *DelistingDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDelistingDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingDigestModifier = (*TieredDelistingDigestAdjuster)(nil)

func (tdda *TieredDelistingDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdda.Bounds))
}

func (tdda *TieredDelistingDigestAdjuster) Adjust(item *DelistingDigest, value float64) float64 {
	for index := range len(tdda.Bounds) {
		if value <= tdda.Bounds[index] && index < len(tdda.Rates) {
			return value * tdda.Rates[index]
		}
	}
	return value
}

type ChannelDelistingDigestAdjuster struct {
	Factors map[string]float64
}

var _ DelistingDigestModifier = (*ChannelDelistingDigestAdjuster)(nil)

func (c *ChannelDelistingDigestAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelDelistingDigestAdjuster) Adjust(item *DelistingDigest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DelistingDigestEngine runs the delisting digest steps in order and keeps a trace of each.
type DelistingDigestEngine struct {
	Steps   []DelistingDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingDigestEngine) Run(item *DelistingDigest) float64 {
	current := item.AdjustedTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingDigestEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingDigestEngine) EvaluateAll(items []*DelistingDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDelistingDigestEngine(flagsValue *flags.Registry) *DelistingDigestEngine {
	return &DelistingDigestEngine{
		Steps: []DelistingDigestModifier{
			&FlaggedDelistingDigestAdjuster{Flags: flagsValue, Flag: "delisting-digest-weighted", Percent: 0.8},
			&PercentDelistingDigestAdjuster{Percent: -24.7},
			&TieredDelistingDigestAdjuster{
				Bounds: []float64{3134.0, 3627.0, 3754.0, 9967.0},
				Rates:  []float64{0.82, 0.9, 1.19, 0.8},
			},
			&ChannelDelistingDigestAdjuster{
				Factors: map[string]float64{"north": 0.89, "south": 1.32, "online": 1.04},
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 68133.1,
	}
}

// DelistingDigestView how screens and exports show a delisting digest.
type DelistingDigestView struct {
	CodeText    string
	NameText    string
	Rate        string
	Notes       string
	AmountText  string
	ExternalRef string
	RatioText   string
	Checksum    string
	Channel     string
	Brand       string
	StatusLabel string
}

func ToDelistingDigestView(item *DelistingDigest) *DelistingDigestView {
	return &DelistingDigestView{
		CodeText:    text.Truncate(item.Code, 80),
		NameText:    item.Name,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Notes:       text.Truncate(item.Notes, 120),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ExternalRef: item.ExternalRef,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Checksum:    text.Truncate(item.Checksum, 40),
		Channel:     item.Channel,
		Brand:       item.Brand,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingDigestViews(items []*DelistingDigest) []*DelistingDigestView {
	views := []*DelistingDigestView{}
	for _, item := range items {
		views = append(views, ToDelistingDigestView(item))
	}
	return views
}

func SumDelistingDigestView(view *DelistingDigestView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedRate + parsedAmount + parsedRatio, nil
}

// DelistingDigestReport totals of delisting digests by channel.
type DelistingDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingDigestReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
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

func BuildDelistingDigestReport(title string, items []*DelistingDigest, clockValue clock.Clock) *DelistingDigestReport {
	groups := collections.GroupBy(items, func(entry *DelistingDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingDigest) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingDigestBudgetFit counts how many amounts fit in a budget of 66909.0, in order.
func DelistingDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66909.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DelistingDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func DelistingDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
