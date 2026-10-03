// Package agreement holds the funnel agreement records of insights's funnel work, and the rules, stores, and
// calculations around them.
package agreement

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

// FunnelAgreementStatus where a funnel agreement is in its life cycle.
type FunnelAgreementStatus string

const (
	FunnelAgreementStatusRequested FunnelAgreementStatus = "requested"
	FunnelAgreementStatusGranted   FunnelAgreementStatus = "granted"
	FunnelAgreementStatusRevoked   FunnelAgreementStatus = "revoked"
	FunnelAgreementStatusExpired   FunnelAgreementStatus = "expired"
)

// FunnelAgreement is the record of a funnel agreement and its current status.
type FunnelAgreement struct {
	Code       string
	Name       string
	Budget     float64
	Channel    string
	StartsAt   int
	StoreID    string
	Attributes map[string]string
	ExpiresAt  int
	Locale     string
	Active     bool
	Status     FunnelAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelAgreement) IsTerminal() bool {
	switch f.Status {
	case FunnelAgreementStatusExpired:
		return true
	}
	return false
}

func (f *FunnelAgreement) CanMoveTo(next FunnelAgreementStatus) bool {
	switch f.Status {
	case FunnelAgreementStatusRequested:
		return next == FunnelAgreementStatusRevoked
	case FunnelAgreementStatusGranted:
		return next == FunnelAgreementStatusRevoked
	case FunnelAgreementStatusRevoked:
		return next == FunnelAgreementStatusExpired
	}
	return false
}

func (f *FunnelAgreement) MoveTo(next FunnelAgreementStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel agreement %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelAgreement) Label() string {
	return fmt.Sprintf("%v %v", "funnel agreement", f.Code)
}

func (f *FunnelAgreement) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FunnelAgreement) ProjectedExposure() float64 {
	return math.Round(float64(f.ExpiresAt)*f.Budget*100) / 100
}

func (f *FunnelAgreement) Copy() *FunnelAgreement {
	return &FunnelAgreement{
		Code:       f.Code,
		Name:       f.Name,
		Budget:     f.Budget,
		Channel:    f.Channel,
		StartsAt:   f.StartsAt,
		StoreID:    f.StoreID,
		Attributes: f.Attributes,
		ExpiresAt:  f.ExpiresAt,
		Locale:     f.Locale,
		Active:     f.Active,
		Status:     f.Status,
	}
}

func (f *FunnelAgreement) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFunnelAgreement starts a funnel agreement in status requested.
func NewFunnelAgreement(code string, name string) *FunnelAgreement {
	return &FunnelAgreement{
		Code:       code,
		Name:       name,
		Budget:     0.0,
		Channel:    "",
		StartsAt:   0,
		StoreID:    "",
		Attributes: map[string]string{},
		ExpiresAt:  0,
		Locale:     "",
		Active:     false,
		Status:     FunnelAgreementStatusRequested,
	}
}

// FunnelAgreementRule is a rule a funnel agreement must pass. Check returns its problems, or none.
type FunnelAgreementRule interface {
	Check(item *FunnelAgreement) []string
}

type FunnelAgreementChannelLengthRule struct {
	MaxLength int
}

var _ FunnelAgreementRule = (*FunnelAgreementChannelLengthRule)(nil)

func (f *FunnelAgreementChannelLengthRule) Check(item *FunnelAgreement) []string {
	size := len(item.Channel)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelAgreementRequiredChannelRule struct {
	Message string
}

var _ FunnelAgreementRule = (*FunnelAgreementRequiredChannelRule)(nil)

func (f *FunnelAgreementRequiredChannelRule) Check(item *FunnelAgreement) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelAgreementNameLengthRule struct {
	MaxLength int
}

var _ FunnelAgreementRule = (*FunnelAgreementNameLengthRule)(nil)

func (f *FunnelAgreementNameLengthRule) Check(item *FunnelAgreement) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelAgreementValidator runs every rule of a funnel agreement.
type FunnelAgreementValidator struct {
	Rules []FunnelAgreementRule
}

func (f *FunnelAgreementValidator) Validate(item *FunnelAgreement) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelAgreementValidator) RequireValid(item *FunnelAgreement) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelAgreementValidator) ValidateAll(items []*FunnelAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelAgreementValidator() *FunnelAgreementValidator {
	return &FunnelAgreementValidator{
		Rules: []FunnelAgreementRule{
			&FunnelAgreementChannelLengthRule{MaxLength: 16},
			&FunnelAgreementRequiredChannelRule{Message: "funnel agreement needs this field"},
			&FunnelAgreementNameLengthRule{MaxLength: 86400},
		},
	}
}

// FunnelAgreementModifier is one step of the funnel agreement calculation.
type FunnelAgreementModifier interface {
	Describe() string
	Adjust(item *FunnelAgreement, value float64) float64
}

type FunnelAgreementBudgetOffsetAdjuster struct {
	Weight float64
}

var _ FunnelAgreementModifier = (*FunnelAgreementBudgetOffsetAdjuster)(nil)

func (f *FunnelAgreementBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", f.Weight)
}

func (f *FunnelAgreementBudgetOffsetAdjuster) Adjust(item *FunnelAgreement, value float64) float64 {
	return value + item.Budget*f.Weight
}

type TieredFunnelAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelAgreementModifier = (*TieredFunnelAgreementAdjuster)(nil)

func (tfaa *TieredFunnelAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfaa.Bounds))
}

func (tfaa *TieredFunnelAgreementAdjuster) Adjust(item *FunnelAgreement, value float64) float64 {
	for index := range len(tfaa.Bounds) {
		if value <= tfaa.Bounds[index] && index < len(tfaa.Rates) {
			return value * tfaa.Rates[index]
		}
	}
	return value
}

type CapFunnelAgreementAdjuster struct {
	Cap float64
}

var _ FunnelAgreementModifier = (*CapFunnelAgreementAdjuster)(nil)

func (c *CapFunnelAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFunnelAgreementAdjuster) Adjust(item *FunnelAgreement, value float64) float64 {
	return min(value, c.Cap)
}

// FunnelAgreementEngine runs the funnel agreement steps in order and keeps a trace of each.
type FunnelAgreementEngine struct {
	Steps   []FunnelAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelAgreementEngine) Compute(item *FunnelAgreement) float64 {
	current := item.ProjectedExposure()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FunnelAgreementEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelAgreementEngine) EvaluateAll(items []*FunnelAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFunnelAgreementEngine() *FunnelAgreementEngine {
	return &FunnelAgreementEngine{
		Steps: []FunnelAgreementModifier{
			&FunnelAgreementBudgetOffsetAdjuster{Weight: 0.82},
			&TieredFunnelAgreementAdjuster{Bounds: []float64{6458.0, 8802.0}, Rates: []float64{1.16, 1.0}},
			&CapFunnelAgreementAdjuster{Cap: 42826.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 57427.6,
	}
}

// FunnelAgreementView how screens and exports show a funnel agreement.
type FunnelAgreementView struct {
	Code        string
	NameText    string
	BudgetText  string
	Channel     string
	StartsAt    string
	StoreID     string
	ExpiresAt   string
	Locale      string
	Active      string
	StatusLabel string
}

func ToFunnelAgreementView(item *FunnelAgreement) *FunnelAgreementView {
	return &FunnelAgreementView{
		Code:        item.Code,
		NameText:    item.Name,
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Channel:     text.Truncate(item.Channel, 80),
		StartsAt:    strconv.Itoa(item.StartsAt),
		StoreID:     text.Truncate(item.StoreID, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Locale:      item.Locale,
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelAgreementViews(items []*FunnelAgreement) []*FunnelAgreementView {
	views := []*FunnelAgreementView{}
	for _, item := range items {
		views = append(views, ToFunnelAgreementView(item))
	}
	return views
}

func SumFunnelAgreementView(view *FunnelAgreementView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedBudget + float64(parsedStartsAt) + float64(parsedExpiresAt), nil
}

// FunnelAgreementReport totals of funnel agreements by channel.
type FunnelAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelAgreementReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelAgreementReport(title string, items []*FunnelAgreement, clockValue clock.Clock) *FunnelAgreementReport {
	groups := collections.GroupBy(items, func(entry *FunnelAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FunnelAgreement) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &FunnelAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeFunnelAgreementCode puts a funnel agreement code in its canonical FA- form.
func NormalizeFunnelAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FA-") {
		return clean
	}
	return fmt.Sprintf("FA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// FunnelAgreementBudgetFit counts how many amounts fit in a budget of 14631.0, in order.
func FunnelAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14631.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FunnelAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
