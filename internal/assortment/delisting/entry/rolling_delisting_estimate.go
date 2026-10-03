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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingDelistingEstimateStatus where a rolling delisting estimate is in its life cycle.
type RollingDelistingEstimateStatus string

const (
	RollingDelistingEstimateStatusNew     RollingDelistingEstimateStatus = "new"
	RollingDelistingEstimateStatusQueued  RollingDelistingEstimateStatus = "queued"
	RollingDelistingEstimateStatusRunning RollingDelistingEstimateStatus = "running"
	RollingDelistingEstimateStatusDone    RollingDelistingEstimateStatus = "done"
	RollingDelistingEstimateStatusFailed  RollingDelistingEstimateStatus = "failed"
)

// RollingDelistingEstimate is the record of a rolling delisting estimate and its current status.
type RollingDelistingEstimate struct {
	Code         string
	Name         string
	Unit         string
	Currency     string
	WindowDays   int
	ReorderPoint int
	Category     string
	Limit        int
	Notes        string
	Ratio        float64
	Status       RollingDelistingEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingDelistingEstimate) IsTerminal() bool {
	switch r.Status {
	case RollingDelistingEstimateStatusFailed:
		return true
	}
	return false
}

func (r *RollingDelistingEstimate) CanMoveTo(next RollingDelistingEstimateStatus) bool {
	switch r.Status {
	case RollingDelistingEstimateStatusNew:
		return next == RollingDelistingEstimateStatusQueued || next == RollingDelistingEstimateStatusRunning
	case RollingDelistingEstimateStatusQueued:
		switch next {
		case RollingDelistingEstimateStatusDone, RollingDelistingEstimateStatusFailed:
			return true
		}
		return false
	case RollingDelistingEstimateStatusRunning:
		switch next {
		case RollingDelistingEstimateStatusDone:
			return true
		}
		return false
	case RollingDelistingEstimateStatusDone:
		return next == RollingDelistingEstimateStatusFailed
	}
	return false
}

func (r *RollingDelistingEstimate) MoveTo(next RollingDelistingEstimateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling delisting estimate %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingDelistingEstimate) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RollingDelistingEstimate) AdjustedVolume() float64 {
	return math.Round((float64(r.ReorderPoint)+float64(r.WindowDays))*100) / 100
}

func (r *RollingDelistingEstimate) Copy() *RollingDelistingEstimate {
	return &RollingDelistingEstimate{
		Code:         r.Code,
		Name:         r.Name,
		Unit:         r.Unit,
		Currency:     r.Currency,
		WindowDays:   r.WindowDays,
		ReorderPoint: r.ReorderPoint,
		Category:     r.Category,
		Limit:        r.Limit,
		Notes:        r.Notes,
		Ratio:        r.Ratio,
		Status:       r.Status,
	}
}

func (r *RollingDelistingEstimate) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRollingDelistingEstimate starts a rolling delisting estimate in status new.
func NewRollingDelistingEstimate(code string, name string) *RollingDelistingEstimate {
	return &RollingDelistingEstimate{
		Code:         code,
		Name:         name,
		Unit:         "",
		Currency:     "",
		WindowDays:   0,
		ReorderPoint: 0,
		Category:     "",
		Limit:        0,
		Notes:        "",
		Ratio:        0.0,
		Status:       RollingDelistingEstimateStatusNew,
	}
}

// RollingDelistingEstimateRule is a rule a rolling delisting estimate must pass. Check returns its problems,
// or none.
type RollingDelistingEstimateRule interface {
	Check(item *RollingDelistingEstimate) []string
}

type RollingDelistingEstimateRequiredUnitRule struct {
	Message string
}

var _ RollingDelistingEstimateRule = (*RollingDelistingEstimateRequiredUnitRule)(nil)

func (r *RollingDelistingEstimateRequiredUnitRule) Check(item *RollingDelistingEstimate) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingDelistingEstimateCodeLengthRule struct {
	MaxLength int
}

var _ RollingDelistingEstimateRule = (*RollingDelistingEstimateCodeLengthRule)(nil)

func (r *RollingDelistingEstimateCodeLengthRule) Check(item *RollingDelistingEstimate) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingDelistingEstimateLimitRangeRule struct {
	Min int
	Max int
}

var _ RollingDelistingEstimateRule = (*RollingDelistingEstimateLimitRangeRule)(nil)

func (r *RollingDelistingEstimateLimitRangeRule) Check(item *RollingDelistingEstimate) []string {
	value := item.Limit
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, r.Max))
	}
	return problems
}

type RollingDelistingEstimateWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ RollingDelistingEstimateRule = (*RollingDelistingEstimateWindowDaysRangeRule)(nil)

func (r *RollingDelistingEstimateWindowDaysRangeRule) Check(item *RollingDelistingEstimate) []string {
	value := item.WindowDays
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, r.Max))
	}
	return problems
}

type RollingDelistingEstimateUnitLengthRule struct {
	MaxLength int
}

var _ RollingDelistingEstimateRule = (*RollingDelistingEstimateUnitLengthRule)(nil)

func (r *RollingDelistingEstimateUnitLengthRule) Check(item *RollingDelistingEstimate) []string {
	size := len(item.Unit)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingDelistingEstimateRequiredCurrencyRule struct {
	Message string
}

var _ RollingDelistingEstimateRule = (*RollingDelistingEstimateRequiredCurrencyRule)(nil)

func (r *RollingDelistingEstimateRequiredCurrencyRule) Check(item *RollingDelistingEstimate) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingDelistingEstimateValidator runs every rule of a rolling delisting estimate.
type RollingDelistingEstimateValidator struct {
	Rules []RollingDelistingEstimateRule
}

func (r *RollingDelistingEstimateValidator) Validate(item *RollingDelistingEstimate) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingDelistingEstimateValidator) RequireValid(item *RollingDelistingEstimate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingDelistingEstimateValidator) ValidateAll(items []*RollingDelistingEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingDelistingEstimateValidator() *RollingDelistingEstimateValidator {
	return &RollingDelistingEstimateValidator{
		Rules: []RollingDelistingEstimateRule{
			&RollingDelistingEstimateRequiredUnitRule{Message: "rolling delisting estimate needs a value"},
			&RollingDelistingEstimateCodeLengthRule{MaxLength: 86400},
			&RollingDelistingEstimateLimitRangeRule{Min: 120, Max: 3600},
			&RollingDelistingEstimateWindowDaysRangeRule{Min: 16, Max: 120},
			&RollingDelistingEstimateUnitLengthRule{MaxLength: 32},
			&RollingDelistingEstimateRequiredCurrencyRule{Message: "rolling delisting estimate needs an entry"},
		},
	}
}

// RollingDelistingEstimateStore keeps rolling delisting estimates by code.
type RollingDelistingEstimateStore interface {
	Find(code string) (*RollingDelistingEstimate, bool)
	Save(item *RollingDelistingEstimate)
	Remove(code string) bool
	List() []*RollingDelistingEstimate
}

// MemoryRollingDelistingEstimateStore keeps records in memory, in the order they were first saved.
type MemoryRollingDelistingEstimateStore struct {
	Items map[string]*RollingDelistingEstimate
	Order []string
}

var _ RollingDelistingEstimateStore = (*MemoryRollingDelistingEstimateStore)(nil)

func (m *MemoryRollingDelistingEstimateStore) Find(code string) (*RollingDelistingEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingDelistingEstimateStore) Save(item *RollingDelistingEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingDelistingEstimateStore) Remove(code string) bool {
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

func (m *MemoryRollingDelistingEstimateStore) List() []*RollingDelistingEstimate {
	out := []*RollingDelistingEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingDelistingEstimateStore() RollingDelistingEstimateStore {
	return &MemoryRollingDelistingEstimateStore{
		Items: map[string]*RollingDelistingEstimate{},
		Order: []string{},
	}
}

// CachedRollingDelistingEstimateStore serves reads from a short-lived cache in front of another store.
type CachedRollingDelistingEstimateStore struct {
	Inner  RollingDelistingEstimateStore
	Cache  *cache.TTLCache[*RollingDelistingEstimate]
	Hits   int
	Misses int
}

var _ RollingDelistingEstimateStore = (*CachedRollingDelistingEstimateStore)(nil)

func (c *CachedRollingDelistingEstimateStore) Find(code string) (*RollingDelistingEstimate, bool) {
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

func (c *CachedRollingDelistingEstimateStore) Save(item *RollingDelistingEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingDelistingEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingDelistingEstimateStore) List() []*RollingDelistingEstimate {
	return c.Inner.List()
}

func NewCachedRollingDelistingEstimateStore(inner RollingDelistingEstimateStore, ttl int, clockValue clock.Clock) RollingDelistingEstimateStore {
	return &CachedRollingDelistingEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingDelistingEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingDelistingEstimateQuery selects rolling delisting estimates. Empty fields match all.
type RollingDelistingEstimateQuery struct {
	Unit     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RollingDelistingEstimateQuery) Matches(item *RollingDelistingEstimate) bool {
	if r.Unit != "" && text.Normalize(item.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if item.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingDelistingEstimateQuery) Apply(items []*RollingDelistingEstimate) []*RollingDelistingEstimate {
	matched := collections.Filter(items, func(candidate *RollingDelistingEstimate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingDelistingEstimates(store RollingDelistingEstimateStore, query *RollingDelistingEstimateQuery) []*RollingDelistingEstimate {
	return query.Apply(store.List())
}

// RollingDelistingEstimateAdjuster is one step of the rolling delisting estimate calculation.
type RollingDelistingEstimateAdjuster interface {
	Describe() string
	Adjust(item *RollingDelistingEstimate, value float64) float64
}

type UnitRollingDelistingEstimateAdjuster struct {
	Factors map[string]float64
}

var _ RollingDelistingEstimateAdjuster = (*UnitRollingDelistingEstimateAdjuster)(nil)

func (u *UnitRollingDelistingEstimateAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitRollingDelistingEstimateAdjuster) Adjust(item *RollingDelistingEstimate, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRollingDelistingEstimateAdjuster struct {
	Percent float64
}

var _ RollingDelistingEstimateAdjuster = (*PercentRollingDelistingEstimateAdjuster)(nil)

func (p *PercentRollingDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingDelistingEstimateAdjuster) Adjust(item *RollingDelistingEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRollingDelistingEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingDelistingEstimateAdjuster = (*TieredRollingDelistingEstimateAdjuster)(nil)

func (trdea *TieredRollingDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trdea.Bounds))
}

func (trdea *TieredRollingDelistingEstimateAdjuster) Adjust(item *RollingDelistingEstimate, value float64) float64 {
	for index := range len(trdea.Bounds) {
		if value <= trdea.Bounds[index] && index < len(trdea.Rates) {
			return value * trdea.Rates[index]
		}
	}
	return value
}

type RoundingRollingDelistingEstimateAdjuster struct {
	Step float64
}

var _ RollingDelistingEstimateAdjuster = (*RoundingRollingDelistingEstimateAdjuster)(nil)

func (r *RoundingRollingDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingDelistingEstimateAdjuster) Adjust(item *RollingDelistingEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RollingDelistingEstimateEngine runs the rolling delisting estimate steps in order and keeps a trace of
// each.
type RollingDelistingEstimateEngine struct {
	Steps   []RollingDelistingEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingDelistingEstimateEngine) Run(item *RollingDelistingEstimate) float64 {
	current := item.AdjustedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RollingDelistingEstimateEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingDelistingEstimateEngine) EvaluateAll(items []*RollingDelistingEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRollingDelistingEstimateEngine() *RollingDelistingEstimateEngine {
	return &RollingDelistingEstimateEngine{
		Steps: []RollingDelistingEstimateAdjuster{
			&UnitRollingDelistingEstimateAdjuster{Factors: map[string]float64{"retail": 1.4}},
			&PercentRollingDelistingEstimateAdjuster{Percent: -24.3},
			&TieredRollingDelistingEstimateAdjuster{
				Bounds: []float64{1980.0, 6239.0, 6810.0, 7040.0},
				Rates:  []float64{1.15, 1.08, 1.17, 1.07},
			},
			&RoundingRollingDelistingEstimateAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 61201.4,
	}
}

// RollingDelistingEstimateView how screens and exports show a rolling delisting estimate.
type RollingDelistingEstimateView struct {
	Code           string
	Name           string
	Unit           string
	Currency       string
	WindowDaysText string
	ReorderPoint   string
	CategoryText   string
	Limit          string
	Notes          string
	Ratio          string
	StatusLabel    string
}

func ToRollingDelistingEstimateView(item *RollingDelistingEstimate) *RollingDelistingEstimateView {
	return &RollingDelistingEstimateView{
		Code:           item.Code,
		Name:           item.Name,
		Unit:           text.Truncate(item.Unit, 80),
		Currency:       item.Currency,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		ReorderPoint:   strconv.Itoa(item.ReorderPoint),
		CategoryText:   item.Category,
		Limit:          strconv.Itoa(item.Limit),
		Notes:          item.Notes,
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRollingDelistingEstimateViews(items []*RollingDelistingEstimate) []*RollingDelistingEstimateView {
	views := []*RollingDelistingEstimateView{}
	for _, item := range items {
		views = append(views, ToRollingDelistingEstimateView(item))
	}
	return views
}

func SumRollingDelistingEstimateView(view *RollingDelistingEstimateView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedReorderPoint) + float64(parsedLimit), nil
}

// RollingDelistingEstimateReport totals of rolling delisting estimates by unit.
type RollingDelistingEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingDelistingEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingDelistingEstimateReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingDelistingEstimateReport(title string, items []*RollingDelistingEstimate, clockValue clock.Clock) *RollingDelistingEstimateReport {
	groups := collections.GroupBy(items, func(entryValue *RollingDelistingEstimate) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *RollingDelistingEstimate) float64 { return entryValue.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingDelistingEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingDelistingEstimateWorkflow moves rolling delisting estimates through their life cycle and keeps a
// journal of what it did.
type RollingDelistingEstimateWorkflow struct {
	Store     RollingDelistingEstimateStore
	Validator *RollingDelistingEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingDelistingEstimateEngine
}

func (r *RollingDelistingEstimateWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingDelistingEstimateWorkflow) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling delisting estimate %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingDelistingEstimateStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingDelistingEstimateWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling delisting estimate %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingDelistingEstimateStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingDelistingEstimateWorkflow) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling delisting estimate %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingDelistingEstimateWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingDelistingEstimateWorkflow(store RollingDelistingEstimateStore, clockValue clock.Clock) *RollingDelistingEstimateWorkflow {
	return &RollingDelistingEstimateWorkflow{
		Store:     store,
		Validator: DefaultRollingDelistingEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingDelistingEstimateEngine(),
	}
}

// ClassifyRollingDelistingEstimate names the band a rolling delisting estimate score falls in.
func ClassifyRollingDelistingEstimate(score float64) string {
	if score < 8.3 {
		return "elevated"
	}
	if score < 43.3 {
		return "minimal"
	}
	if score < 67.4 {
		return "critical"
	}
	return "low"
}

// ProbeRollingDelistingEstimate runs the default retry policy against a probe that succeeds late.
func ProbeRollingDelistingEstimate() int {
	policy := retry.DefaultPolicy("rolling-delisting-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// RollingDelistingEstimateBudgetFit counts how many amounts fit in a budget of 49519.0, in order.
func RollingDelistingEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49519.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeRollingDelistingEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
