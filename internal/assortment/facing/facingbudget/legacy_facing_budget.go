// Package facingbudget holds the legacy facing budget records of assortment's facing work, and the rules,
// stores, and calculations around them.
package facingbudget

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyFacingBudgetStatus where a legacy facing budget is in its life cycle.
type LegacyFacingBudgetStatus string

const (
	LegacyFacingBudgetStatusNew     LegacyFacingBudgetStatus = "new"
	LegacyFacingBudgetStatusQueued  LegacyFacingBudgetStatus = "queued"
	LegacyFacingBudgetStatusRunning LegacyFacingBudgetStatus = "running"
	LegacyFacingBudgetStatusDone    LegacyFacingBudgetStatus = "done"
	LegacyFacingBudgetStatusFailed  LegacyFacingBudgetStatus = "failed"
)

// LegacyFacingBudget is a legacy facing budget. Its code is unique within a tenant.
type LegacyFacingBudget struct {
	Code      string
	Label     string
	Summary   string
	Region    string
	CreatedAt int
	Quantity  int
	Tags      []string
	Budget    float64
	GraceDays int
	ExpiresAt int
	Name      string
	Status    LegacyFacingBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyFacingBudget) IsTerminal() bool {
	switch l.Status {
	case LegacyFacingBudgetStatusFailed:
		return true
	}
	return false
}

func (l *LegacyFacingBudget) CanMoveTo(next LegacyFacingBudgetStatus) bool {
	switch l.Status {
	case LegacyFacingBudgetStatusNew:
		switch next {
		case LegacyFacingBudgetStatusRunning:
			return true
		}
		return false
	case LegacyFacingBudgetStatusQueued:
		switch next {
		case LegacyFacingBudgetStatusDone, LegacyFacingBudgetStatusFailed:
			return true
		}
		return false
	case LegacyFacingBudgetStatusRunning:
		return next == LegacyFacingBudgetStatusDone || next == LegacyFacingBudgetStatusFailed
	case LegacyFacingBudgetStatusDone:
		return next == LegacyFacingBudgetStatusFailed
	}
	return false
}

func (l *LegacyFacingBudget) MoveTo(next LegacyFacingBudgetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy facing budget %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyFacingBudget) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LegacyFacingBudget) HasTag(tag string) bool {
	for _, candidate := range l.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (l *LegacyFacingBudget) WeightedExposure() float64 {
	return math.Round((l.Budget+float64(l.Quantity))*100) / 100
}

func (l *LegacyFacingBudget) Copy() *LegacyFacingBudget {
	return &LegacyFacingBudget{
		Code:      l.Code,
		Label:     l.Label,
		Summary:   l.Summary,
		Region:    l.Region,
		CreatedAt: l.CreatedAt,
		Quantity:  l.Quantity,
		Tags:      l.Tags,
		Budget:    l.Budget,
		GraceDays: l.GraceDays,
		ExpiresAt: l.ExpiresAt,
		Name:      l.Name,
		Status:    l.Status,
	}
}

func (l *LegacyFacingBudget) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLegacyFacingBudget starts a legacy facing budget in status new.
func NewLegacyFacingBudget(code string, label string) *LegacyFacingBudget {
	return &LegacyFacingBudget{
		Code:      code,
		Label:     label,
		Summary:   "",
		Region:    "",
		CreatedAt: 0,
		Quantity:  0,
		Tags:      []string{},
		Budget:    0.0,
		GraceDays: 0,
		ExpiresAt: 0,
		Name:      "",
		Status:    LegacyFacingBudgetStatusNew,
	}
}

// LegacyFacingBudgetRule is a rule a legacy facing budget must pass. Check returns its problems, or none.
type LegacyFacingBudgetRule interface {
	Check(item *LegacyFacingBudget) []string
}

type LegacyFacingBudgetSummaryLengthRule struct {
	MaxLength int
}

var _ LegacyFacingBudgetRule = (*LegacyFacingBudgetSummaryLengthRule)(nil)

func (l *LegacyFacingBudgetSummaryLengthRule) Check(item *LegacyFacingBudget) []string {
	size := len(item.Summary)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyFacingBudgetCodeLengthRule struct {
	MaxLength int
}

var _ LegacyFacingBudgetRule = (*LegacyFacingBudgetCodeLengthRule)(nil)

func (l *LegacyFacingBudgetCodeLengthRule) Check(item *LegacyFacingBudget) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyFacingBudgetRequiredRegionRule struct {
	Message string
}

var _ LegacyFacingBudgetRule = (*LegacyFacingBudgetRequiredRegionRule)(nil)

func (l *LegacyFacingBudgetRequiredRegionRule) Check(item *LegacyFacingBudget) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyFacingBudgetCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ LegacyFacingBudgetRule = (*LegacyFacingBudgetCreatedAtRangeRule)(nil)

func (l *LegacyFacingBudgetCreatedAtRangeRule) Check(item *LegacyFacingBudget) []string {
	value := item.CreatedAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LegacyFacingBudgetValidator runs every rule of a legacy facing budget.
type LegacyFacingBudgetValidator struct {
	Rules []LegacyFacingBudgetRule
}

func (l *LegacyFacingBudgetValidator) Validate(item *LegacyFacingBudget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LegacyFacingBudgetValidator) RequireValid(item *LegacyFacingBudget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyFacingBudgetValidator) ValidateAll(items []*LegacyFacingBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyFacingBudgetValidator() *LegacyFacingBudgetValidator {
	return &LegacyFacingBudgetValidator{
		Rules: []LegacyFacingBudgetRule{
			&LegacyFacingBudgetSummaryLengthRule{MaxLength: 255},
			&LegacyFacingBudgetCodeLengthRule{MaxLength: 3600},
			&LegacyFacingBudgetRequiredRegionRule{Message: "legacy facing budget needs an entry"},
			&LegacyFacingBudgetCreatedAtRangeRule{Min: 32, Max: 3600},
		},
	}
}

// LegacyFacingBudgetStore keeps legacy facing budgets by code.
type LegacyFacingBudgetStore interface {
	Find(code string) (*LegacyFacingBudget, bool)
	Save(item *LegacyFacingBudget)
	Remove(code string) bool
	List() []*LegacyFacingBudget
}

// MemoryLegacyFacingBudgetStore keeps records in memory, in the order they were first saved.
type MemoryLegacyFacingBudgetStore struct {
	Items map[string]*LegacyFacingBudget
	Order []string
}

var _ LegacyFacingBudgetStore = (*MemoryLegacyFacingBudgetStore)(nil)

func (m *MemoryLegacyFacingBudgetStore) Find(code string) (*LegacyFacingBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyFacingBudgetStore) Save(item *LegacyFacingBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyFacingBudgetStore) Remove(code string) bool {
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

func (m *MemoryLegacyFacingBudgetStore) List() []*LegacyFacingBudget {
	out := []*LegacyFacingBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyFacingBudgetStore() LegacyFacingBudgetStore {
	return &MemoryLegacyFacingBudgetStore{Items: map[string]*LegacyFacingBudget{}, Order: []string{}}
}

// CachedLegacyFacingBudgetStore serves reads from a short-lived cache in front of another store.
type CachedLegacyFacingBudgetStore struct {
	Inner  LegacyFacingBudgetStore
	Cache  *cache.TTLCache[*LegacyFacingBudget]
	Hits   int
	Misses int
}

var _ LegacyFacingBudgetStore = (*CachedLegacyFacingBudgetStore)(nil)

func (c *CachedLegacyFacingBudgetStore) Find(code string) (*LegacyFacingBudget, bool) {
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

func (c *CachedLegacyFacingBudgetStore) Save(item *LegacyFacingBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyFacingBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyFacingBudgetStore) List() []*LegacyFacingBudget {
	return c.Inner.List()
}

func NewCachedLegacyFacingBudgetStore(inner LegacyFacingBudgetStore, ttl int, clockValue clock.Clock) LegacyFacingBudgetStore {
	return &CachedLegacyFacingBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyFacingBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyFacingBudgetQuery selects legacy facing budgets. Empty fields match all.
type LegacyFacingBudgetQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (l *LegacyFacingBudgetQuery) Matches(item *LegacyFacingBudget) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.Quantity < l.MinQuantity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyFacingBudgetQuery) Apply(items []*LegacyFacingBudget) []*LegacyFacingBudget {
	matched := collections.Filter(items, func(candidate *LegacyFacingBudget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyFacingBudgets(store LegacyFacingBudgetStore, query *LegacyFacingBudgetQuery) []*LegacyFacingBudget {
	return query.Apply(store.List())
}

// LegacyFacingBudgetAdjuster is one step of the legacy facing budget calculation.
type LegacyFacingBudgetAdjuster interface {
	Describe() string
	Adjust(item *LegacyFacingBudget, value float64) float64
}

type LegacyFacingBudgetBudgetOffsetAdjuster struct {
	Weight float64
}

var _ LegacyFacingBudgetAdjuster = (*LegacyFacingBudgetBudgetOffsetAdjuster)(nil)

func (l *LegacyFacingBudgetBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", l.Weight)
}

func (l *LegacyFacingBudgetBudgetOffsetAdjuster) Adjust(item *LegacyFacingBudget, value float64) float64 {
	return value + item.Budget*l.Weight
}

type PercentLegacyFacingBudgetAdjuster struct {
	Percent float64
}

var _ LegacyFacingBudgetAdjuster = (*PercentLegacyFacingBudgetAdjuster)(nil)

func (p *PercentLegacyFacingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyFacingBudgetAdjuster) Adjust(item *LegacyFacingBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLegacyFacingBudgetAdjuster struct {
	Step float64
}

var _ LegacyFacingBudgetAdjuster = (*RoundingLegacyFacingBudgetAdjuster)(nil)

func (r *RoundingLegacyFacingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyFacingBudgetAdjuster) Adjust(item *LegacyFacingBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LegacyFacingBudgetEngine runs the legacy facing budget steps in order and keeps a trace of each.
type LegacyFacingBudgetEngine struct {
	Steps   []LegacyFacingBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyFacingBudgetEngine) Evaluate(item *LegacyFacingBudget) float64 {
	current := item.WeightedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyFacingBudgetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyFacingBudgetEngine) EvaluateAll(items []*LegacyFacingBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLegacyFacingBudgetEngine() *LegacyFacingBudgetEngine {
	return &LegacyFacingBudgetEngine{
		Steps: []LegacyFacingBudgetAdjuster{
			&LegacyFacingBudgetBudgetOffsetAdjuster{Weight: 1.73},
			&PercentLegacyFacingBudgetAdjuster{Percent: -7.5},
			&RoundingLegacyFacingBudgetAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 44462.2,
	}
}

// LegacyFacingBudgetView how screens and exports show a legacy facing budget.
type LegacyFacingBudgetView struct {
	CodeText      string
	Label         string
	Summary       string
	Region        string
	CreatedAtText string
	QuantityText  string
	Budget        string
	GraceDays     string
	ExpiresAtText string
	Name          string
	StatusLabel   string
}

func ToLegacyFacingBudgetView(item *LegacyFacingBudget) *LegacyFacingBudgetView {
	return &LegacyFacingBudgetView{
		CodeText:      text.Truncate(item.Code, 40),
		Label:         text.Truncate(item.Label, 120),
		Summary:       item.Summary,
		Region:        item.Region,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		QuantityText:  strconv.Itoa(item.Quantity),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		GraceDays:     strconv.Itoa(item.GraceDays),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Name:          text.Truncate(item.Name, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyFacingBudgetViews(items []*LegacyFacingBudget) []*LegacyFacingBudgetView {
	views := []*LegacyFacingBudgetView{}
	for _, item := range items {
		views = append(views, ToLegacyFacingBudgetView(item))
	}
	return views
}

func SumLegacyFacingBudgetView(view *LegacyFacingBudgetView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedQuantity) + parsedBudget, nil
}

// LegacyFacingBudgetReport totals of legacy facing budgets by region.
type LegacyFacingBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyFacingBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyFacingBudgetReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLegacyFacingBudgetReport(title string, items []*LegacyFacingBudget, clockValue clock.Clock) *LegacyFacingBudgetReport {
	groups := collections.GroupBy(items, func(entry *LegacyFacingBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyFacingBudget) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyFacingBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func LegacyFacingBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// NormalizeLegacyFacingBudgetCode puts a legacy facing budget code in its canonical LFB- form.
func NormalizeLegacyFacingBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LFB-") {
		return clean
	}
	return fmt.Sprintf("LFB-%v", strings.ReplaceAll(clean, " ", "-"))
}
