package basketdigest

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

// DefaultBasketTargetStatus where a default basket target is in its life cycle.
type DefaultBasketTargetStatus string

const (
	DefaultBasketTargetStatusRequested DefaultBasketTargetStatus = "requested"
	DefaultBasketTargetStatusGranted   DefaultBasketTargetStatus = "granted"
	DefaultBasketTargetStatusRevoked   DefaultBasketTargetStatus = "revoked"
	DefaultBasketTargetStatusExpired   DefaultBasketTargetStatus = "expired"
)

// DefaultBasketTarget is a default basket target as the basket team keeps it.
type DefaultBasketTarget struct {
	Code        string
	Name        string
	Rate        float64
	GraceDays   int
	Pinned      bool
	ExternalRef string
	Country     string
	Budget      float64
	OwnerID     string
	Category    string
	Region      string
	Status      DefaultBasketTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultBasketTarget) IsTerminal() bool {
	switch d.Status {
	case DefaultBasketTargetStatusExpired:
		return true
	}
	return false
}

func (d *DefaultBasketTarget) CanMoveTo(next DefaultBasketTargetStatus) bool {
	switch d.Status {
	case DefaultBasketTargetStatusRequested:
		switch next {
		case DefaultBasketTargetStatusRevoked, DefaultBasketTargetStatusExpired:
			return true
		}
		return false
	case DefaultBasketTargetStatusGranted:
		return next == DefaultBasketTargetStatusRevoked || next == DefaultBasketTargetStatusExpired
	case DefaultBasketTargetStatusRevoked:
		return next == DefaultBasketTargetStatusExpired
	}
	return false
}

func (d *DefaultBasketTarget) MoveTo(next DefaultBasketTargetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default basket target %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultBasketTarget) Label() string {
	return fmt.Sprintf("%v %v", "default basket target", d.Code)
}

func (d *DefaultBasketTarget) NetVolume() float64 {
	return math.Round((float64(d.GraceDays)-d.Budget)*100) / 100
}

func (d *DefaultBasketTarget) Copy() *DefaultBasketTarget {
	return &DefaultBasketTarget{
		Code:        d.Code,
		Name:        d.Name,
		Rate:        d.Rate,
		GraceDays:   d.GraceDays,
		Pinned:      d.Pinned,
		ExternalRef: d.ExternalRef,
		Country:     d.Country,
		Budget:      d.Budget,
		OwnerID:     d.OwnerID,
		Category:    d.Category,
		Region:      d.Region,
		Status:      d.Status,
	}
}

func (d *DefaultBasketTarget) GroupKey() string {
	return text.Normalize(d.Country)
}

// NewDefaultBasketTarget starts a default basket target in status requested.
func NewDefaultBasketTarget(code string, name string) *DefaultBasketTarget {
	return &DefaultBasketTarget{
		Code:        code,
		Name:        name,
		Rate:        0.0,
		GraceDays:   0,
		Pinned:      false,
		ExternalRef: "",
		Country:     "",
		Budget:      0.0,
		OwnerID:     "",
		Category:    "",
		Region:      "",
		Status:      DefaultBasketTargetStatusRequested,
	}
}

// DefaultBasketTargetRule is a rule a default basket target must pass. Check returns its problems, or none.
type DefaultBasketTargetRule interface {
	Check(item *DefaultBasketTarget) []string
}

type DefaultBasketTargetAllowedCategoryRule struct {
	Allowed []string
}

var _ DefaultBasketTargetRule = (*DefaultBasketTargetAllowedCategoryRule)(nil)

func (d *DefaultBasketTargetAllowedCategoryRule) Check(item *DefaultBasketTarget) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Category)) {
		return []string{fmt.Sprintf("category %v is missing", item.Category)}
	}
	return []string{}
}

type DefaultBasketTargetCountryLengthRule struct {
	MaxLength int
}

var _ DefaultBasketTargetRule = (*DefaultBasketTargetCountryLengthRule)(nil)

func (d *DefaultBasketTargetCountryLengthRule) Check(item *DefaultBasketTarget) []string {
	size := len(item.Country)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultBasketTargetRequiredCodeRule struct {
	Message string
}

var _ DefaultBasketTargetRule = (*DefaultBasketTargetRequiredCodeRule)(nil)

func (d *DefaultBasketTargetRequiredCodeRule) Check(item *DefaultBasketTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultBasketTargetValidator runs every rule of a default basket target.
type DefaultBasketTargetValidator struct {
	Rules []DefaultBasketTargetRule
}

func (d *DefaultBasketTargetValidator) Validate(item *DefaultBasketTarget) []string {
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

func (d *DefaultBasketTargetValidator) RequireValid(item *DefaultBasketTarget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultBasketTargetValidator) ValidateAll(items []*DefaultBasketTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultBasketTargetValidator() *DefaultBasketTargetValidator {
	return &DefaultBasketTargetValidator{
		Rules: []DefaultBasketTargetRule{
			&DefaultBasketTargetAllowedCategoryRule{Allowed: []string{"adaptive", "default", "regional"}},
			&DefaultBasketTargetCountryLengthRule{MaxLength: 80},
			&DefaultBasketTargetRequiredCodeRule{Message: "default basket target needs an entry"},
		},
	}
}

// DefaultBasketTargetAdjuster is one step of the default basket target calculation.
type DefaultBasketTargetAdjuster interface {
	Describe() string
	Adjust(item *DefaultBasketTarget, value float64) float64
}

type DefaultBasketTargetBudgetOffsetAdjuster struct {
	Weight float64
}

var _ DefaultBasketTargetAdjuster = (*DefaultBasketTargetBudgetOffsetAdjuster)(nil)

func (d *DefaultBasketTargetBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", d.Weight)
}

func (d *DefaultBasketTargetBudgetOffsetAdjuster) Adjust(item *DefaultBasketTarget, value float64) float64 {
	return value + item.Budget*d.Weight
}

type CapDefaultBasketTargetAdjuster struct {
	Cap float64
}

var _ DefaultBasketTargetAdjuster = (*CapDefaultBasketTargetAdjuster)(nil)

func (c *CapDefaultBasketTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultBasketTargetAdjuster) Adjust(item *DefaultBasketTarget, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDefaultBasketTargetAdjuster struct {
	Minimum float64
}

var _ DefaultBasketTargetAdjuster = (*MinimumDefaultBasketTargetAdjuster)(nil)

func (m *MinimumDefaultBasketTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultBasketTargetAdjuster) Adjust(item *DefaultBasketTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DefaultBasketTargetEngine runs the default basket target steps in order and keeps a trace of each.
type DefaultBasketTargetEngine struct {
	Steps   []DefaultBasketTargetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultBasketTargetEngine) Price(item *DefaultBasketTarget) float64 {
	current := item.NetVolume()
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

func (d *DefaultBasketTargetEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultBasketTargetEngine) EvaluateAll(items []*DefaultBasketTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultBasketTargetEngine() *DefaultBasketTargetEngine {
	return &DefaultBasketTargetEngine{
		Steps: []DefaultBasketTargetAdjuster{
			&DefaultBasketTargetBudgetOffsetAdjuster{Weight: 0.31},
			&CapDefaultBasketTargetAdjuster{Cap: 33148.0},
			&MinimumDefaultBasketTargetAdjuster{Minimum: 0.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 77976.9,
	}
}

// DefaultBasketTargetView how screens and exports show a default basket target.
type DefaultBasketTargetView struct {
	Code         string
	Name         string
	Rate         string
	GraceDays    string
	Pinned       string
	ExternalRef  string
	CountryText  string
	Budget       string
	OwnerID      string
	CategoryText string
	Region       string
	StatusLabel  string
}

func ToDefaultBasketTargetView(item *DefaultBasketTarget) *DefaultBasketTargetView {
	return &DefaultBasketTargetView{
		Code:         item.Code,
		Name:         item.Name,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		GraceDays:    strconv.Itoa(item.GraceDays),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		ExternalRef:  item.ExternalRef,
		CountryText:  item.Country,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		OwnerID:      item.OwnerID,
		CategoryText: item.Category,
		Region:       item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultBasketTargetViews(items []*DefaultBasketTarget) []*DefaultBasketTargetView {
	views := []*DefaultBasketTargetView{}
	for _, item := range items {
		views = append(views, ToDefaultBasketTargetView(item))
	}
	return views
}

func SumDefaultBasketTargetView(view *DefaultBasketTargetView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedRate + float64(parsedGraceDays) + parsedBudget, nil
}

// DefaultBasketTargetReport totals of default basket targets by country.
type DefaultBasketTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultBasketTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultBasketTargetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"country", "count", "total", "share"})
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

func BuildDefaultBasketTargetReport(title string, items []*DefaultBasketTarget, clockValue clock.Clock) *DefaultBasketTargetReport {
	groups := collections.GroupBy(items, func(entry *DefaultBasketTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultBasketTarget) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultBasketTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeDefaultBasketTargetCode puts a default basket target code in its canonical DBT- form.
func NormalizeDefaultBasketTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DBT-") {
		return clean
	}
	return fmt.Sprintf("DBT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDefaultBasketTarget names the band a default basket target score falls in.
func ClassifyDefaultBasketTarget(score float64) string {
	if score < 7.6 {
		return "ok"
	}
	if score < 19.2 {
		return "medium"
	}
	if score < 97.9 {
		return "minimal"
	}
	return "high"
}

func DefaultBasketTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
