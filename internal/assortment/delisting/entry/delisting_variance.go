package entry

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingVarianceStatus where a delisting variance is in its life cycle.
type DelistingVarianceStatus string

const (
	DelistingVarianceStatusOpen     DelistingVarianceStatus = "open"
	DelistingVarianceStatusInReview DelistingVarianceStatus = "in_review"
	DelistingVarianceStatusResolved DelistingVarianceStatus = "resolved"
	DelistingVarianceStatusReopened DelistingVarianceStatus = "reopened"
	DelistingVarianceStatusArchived DelistingVarianceStatus = "archived"
)

// DelistingVariance is one delisting variance, with what the planners need to act on it.
type DelistingVariance struct {
	Code        string
	Name        string
	GraceDays   int
	ExternalRef string
	Description string
	Attempts    int
	Reviewer    string
	BasketSize  int
	Status      DelistingVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingVariance) IsTerminal() bool {
	switch d.Status {
	case DelistingVarianceStatusArchived:
		return true
	}
	return false
}

func (d *DelistingVariance) CanMoveTo(next DelistingVarianceStatus) bool {
	switch d.Status {
	case DelistingVarianceStatusOpen:
		return next == DelistingVarianceStatusInReview
	case DelistingVarianceStatusInReview:
		switch next {
		case DelistingVarianceStatusResolved, DelistingVarianceStatusArchived:
			return true
		}
		return false
	case DelistingVarianceStatusResolved:
		switch next {
		case DelistingVarianceStatusReopened, DelistingVarianceStatusArchived:
			return true
		}
		return false
	case DelistingVarianceStatusReopened:
		switch next {
		case DelistingVarianceStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingVariance) MoveTo(next DelistingVarianceStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting variance %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingVariance) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DelistingVariance) ProjectedExposure() float64 {
	return math.Round((float64(d.BasketSize)+float64(d.GraceDays))*100) / 100
}

func (d *DelistingVariance) Copy() *DelistingVariance {
	return &DelistingVariance{
		Code:        d.Code,
		Name:        d.Name,
		GraceDays:   d.GraceDays,
		ExternalRef: d.ExternalRef,
		Description: d.Description,
		Attempts:    d.Attempts,
		Reviewer:    d.Reviewer,
		BasketSize:  d.BasketSize,
		Status:      d.Status,
	}
}

func (d *DelistingVariance) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDelistingVariance starts a delisting variance in status open.
func NewDelistingVariance(code string, name string) *DelistingVariance {
	return &DelistingVariance{
		Code:        code,
		Name:        name,
		GraceDays:   0,
		ExternalRef: "",
		Description: "",
		Attempts:    0,
		Reviewer:    "",
		BasketSize:  0,
		Status:      DelistingVarianceStatusOpen,
	}
}

// DelistingVarianceRule is a rule a delisting variance must pass. Check returns its problems, or none.
type DelistingVarianceRule interface {
	Check(item *DelistingVariance) []string
}

type DelistingVarianceNameLengthRule struct {
	MaxLength int
}

var _ DelistingVarianceRule = (*DelistingVarianceNameLengthRule)(nil)

func (d *DelistingVarianceNameLengthRule) Check(item *DelistingVariance) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingVarianceDescriptionLengthRule struct {
	MaxLength int
}

var _ DelistingVarianceRule = (*DelistingVarianceDescriptionLengthRule)(nil)

func (d *DelistingVarianceDescriptionLengthRule) Check(item *DelistingVariance) []string {
	size := len(item.Description)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingVarianceCodePrefixRule struct {
	Prefix string
}

var _ DelistingVarianceRule = (*DelistingVarianceCodePrefixRule)(nil)

func (d *DelistingVarianceCodePrefixRule) Check(item *DelistingVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DelistingVarianceAttemptsRangeRule struct {
	Min int
	Max int
}

var _ DelistingVarianceRule = (*DelistingVarianceAttemptsRangeRule)(nil)

func (d *DelistingVarianceAttemptsRangeRule) Check(item *DelistingVariance) []string {
	value := item.Attempts
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingVarianceRequiredDescriptionRule struct {
	Message string
}

var _ DelistingVarianceRule = (*DelistingVarianceRequiredDescriptionRule)(nil)

func (d *DelistingVarianceRequiredDescriptionRule) Check(item *DelistingVariance) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingVarianceExternalRefLengthRule struct {
	MaxLength int
}

var _ DelistingVarianceRule = (*DelistingVarianceExternalRefLengthRule)(nil)

func (d *DelistingVarianceExternalRefLengthRule) Check(item *DelistingVariance) []string {
	size := len(item.ExternalRef)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingVarianceValidator runs every rule of a delisting variance.
type DelistingVarianceValidator struct {
	Rules []DelistingVarianceRule
}

func (d *DelistingVarianceValidator) Validate(item *DelistingVariance) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingVarianceValidator) RequireValid(item *DelistingVariance) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingVarianceValidator) ValidateAll(items []*DelistingVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingVarianceValidator() *DelistingVarianceValidator {
	return &DelistingVarianceValidator{
		Rules: []DelistingVarianceRule{
			&DelistingVarianceNameLengthRule{MaxLength: 32},
			&DelistingVarianceDescriptionLengthRule{MaxLength: 80},
			&DelistingVarianceCodePrefixRule{Prefix: "REF"},
			&DelistingVarianceAttemptsRangeRule{Min: 64, Max: 255},
			&DelistingVarianceRequiredDescriptionRule{Message: "delisting variance needs a value"},
			&DelistingVarianceExternalRefLengthRule{MaxLength: 80},
		},
	}
}

// DelistingVarianceStore keeps delisting variances by code.
type DelistingVarianceStore interface {
	Find(code string) (*DelistingVariance, bool)
	Save(item *DelistingVariance)
	Remove(code string) bool
	List() []*DelistingVariance
}

// MemoryDelistingVarianceStore keeps records in memory, in the order they were first saved.
type MemoryDelistingVarianceStore struct {
	Items map[string]*DelistingVariance
	Order []string
}

var _ DelistingVarianceStore = (*MemoryDelistingVarianceStore)(nil)

func (m *MemoryDelistingVarianceStore) Find(code string) (*DelistingVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingVarianceStore) Save(item *DelistingVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingVarianceStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryDelistingVarianceStore) List() []*DelistingVariance {
	out := []*DelistingVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingVarianceStore() DelistingVarianceStore {
	return &MemoryDelistingVarianceStore{Items: map[string]*DelistingVariance{}, Order: []string{}}
}

// CachedDelistingVarianceStore serves reads from a short-lived cache in front of another store.
type CachedDelistingVarianceStore struct {
	Inner  DelistingVarianceStore
	Cache  *cache.TTLCache[*DelistingVariance]
	Hits   int
	Misses int
}

var _ DelistingVarianceStore = (*CachedDelistingVarianceStore)(nil)

func (c *CachedDelistingVarianceStore) Find(code string) (*DelistingVariance, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedDelistingVarianceStore) Save(item *DelistingVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingVarianceStore) List() []*DelistingVariance {
	return c.Inner.List()
}

func NewCachedDelistingVarianceStore(inner DelistingVarianceStore, ttl int, clockValue clock.Clock) DelistingVarianceStore {
	return &CachedDelistingVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingVarianceQuery selects delisting variances. Empty fields match all.
type DelistingVarianceQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (d *DelistingVarianceQuery) Matches(item *DelistingVariance) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.GraceDays < d.MinGraceDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingVarianceQuery) Apply(items []*DelistingVariance) []*DelistingVariance {
	matched := collections.Filter(items, func(candidate *DelistingVariance) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingVariances(store DelistingVarianceStore, query *DelistingVarianceQuery) []*DelistingVariance {
	return query.Apply(store.List())
}

// DelistingVarianceAdjuster is one step of the delisting variance calculation.
type DelistingVarianceAdjuster interface {
	Describe() string
	Adjust(item *DelistingVariance, value float64) float64
}

type TieredDelistingVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingVarianceAdjuster = (*TieredDelistingVarianceAdjuster)(nil)

func (tdva *TieredDelistingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdva.Bounds))
}

func (tdva *TieredDelistingVarianceAdjuster) Adjust(item *DelistingVariance, value float64) float64 {
	for index := range len(tdva.Bounds) {
		if value <= tdva.Bounds[index] && index < len(tdva.Rates) {
			return value * tdva.Rates[index]
		}
	}
	return value
}

type PercentDelistingVarianceAdjuster struct {
	Percent float64
}

var _ DelistingVarianceAdjuster = (*PercentDelistingVarianceAdjuster)(nil)

func (p *PercentDelistingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingVarianceAdjuster) Adjust(item *DelistingVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDelistingVarianceAdjuster struct {
	Minimum float64
}

var _ DelistingVarianceAdjuster = (*MinimumDelistingVarianceAdjuster)(nil)

func (m *MinimumDelistingVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingVarianceAdjuster) Adjust(item *DelistingVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameDelistingVarianceAdjuster struct {
	Factors map[string]float64
}

var _ DelistingVarianceAdjuster = (*NameDelistingVarianceAdjuster)(nil)

func (n *NameDelistingVarianceAdjuster) Describe() string {
	return "by name"
}

func (n *NameDelistingVarianceAdjuster) Adjust(item *DelistingVariance, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DelistingVarianceEngine runs the delisting variance steps in order and keeps a trace of each.
type DelistingVarianceEngine struct {
	Steps   []DelistingVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingVarianceEngine) Compute(item *DelistingVariance) float64 {
	current := item.ProjectedExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingVarianceEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingVarianceEngine) EvaluateAll(items []*DelistingVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingVarianceEngine() *DelistingVarianceEngine {
	return &DelistingVarianceEngine{
		Steps: []DelistingVarianceAdjuster{
			&TieredDelistingVarianceAdjuster{Bounds: []float64{5237.0, 5646.0}, Rates: []float64{0.96, 1.01}},
			&PercentDelistingVarianceAdjuster{Percent: -24.5},
			&MinimumDelistingVarianceAdjuster{Minimum: 10.4},
			&NameDelistingVarianceAdjuster{Factors: map[string]float64{"west": 1.22, "retail": 0.87}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 98767.8,
	}
}

// DelistingVarianceView how screens and exports show a delisting variance.
type DelistingVarianceView struct {
	Code         string
	Name         string
	GraceDays    string
	ExternalRef  string
	Description  string
	Attempts     string
	ReviewerText string
	BasketSize   string
	StatusLabel  string
}

func ToDelistingVarianceView(item *DelistingVariance) *DelistingVarianceView {
	return &DelistingVarianceView{
		Code:         item.Code,
		Name:         item.Name,
		GraceDays:    strconv.Itoa(item.GraceDays),
		ExternalRef:  item.ExternalRef,
		Description:  item.Description,
		Attempts:     strconv.Itoa(item.Attempts),
		ReviewerText: item.Reviewer,
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingVarianceViews(items []*DelistingVariance) []*DelistingVarianceView {
	views := []*DelistingVarianceView{}
	for _, item := range items {
		views = append(views, ToDelistingVarianceView(item))
	}
	return views
}

func SumDelistingVarianceView(view *DelistingVarianceView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedAttempts) + float64(parsedBasketSize), nil
}

// DelistingVarianceReport totals of delisting variances by name.
type DelistingVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingVarianceReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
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

func BuildDelistingVarianceReport(title string, items []*DelistingVariance, clockValue clock.Clock) *DelistingVarianceReport {
	groups := collections.GroupBy(items, func(entryValue *DelistingVariance) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *DelistingVariance) float64 { return entryValue.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DelistingVarianceBudgetFit counts how many amounts fit in a budget of 74542.0, in order.
func DelistingVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74542.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDelistingVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
