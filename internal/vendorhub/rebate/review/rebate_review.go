// Package review holds the rebate review records of vendorhub's rebate work, and the rules, stores, and
// calculations around them.
package review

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

// RebateReviewStatus where a rebate review is in its life cycle.
type RebateReviewStatus string

const (
	RebateReviewStatusCreated   RebateReviewStatus = "created"
	RebateReviewStatusValidated RebateReviewStatus = "validated"
	RebateReviewStatusPublished RebateReviewStatus = "published"
	RebateReviewStatusRetired   RebateReviewStatus = "retired"
)

// RebateReview is a rebate review as the rebate team keeps it.
type RebateReview struct {
	Code         string
	Name         string
	Country      string
	Score        float64
	Amount       float64
	WindowDays   int
	Summary      string
	ContactEmail string
	ListPrice    float64
	Priority     int
	PackSize     int
	Status       RebateReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateReview) IsTerminal() bool {
	switch r.Status {
	case RebateReviewStatusRetired:
		return true
	}
	return false
}

func (r *RebateReview) CanMoveTo(next RebateReviewStatus) bool {
	switch r.Status {
	case RebateReviewStatusCreated:
		switch next {
		case RebateReviewStatusPublished, RebateReviewStatusRetired:
			return true
		}
		return false
	case RebateReviewStatusValidated:
		return next == RebateReviewStatusPublished || next == RebateReviewStatusRetired
	case RebateReviewStatusPublished:
		switch next {
		case RebateReviewStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateReview) MoveTo(next RebateReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateReview) Label() string {
	return fmt.Sprintf("%v %v", "rebate review", r.Code)
}

func (r *RebateReview) AdjustedVolume() float64 {
	return math.Round((r.Score+float64(r.Priority))*100) / 100
}

func (r *RebateReview) Copy() *RebateReview {
	return &RebateReview{
		Code:         r.Code,
		Name:         r.Name,
		Country:      r.Country,
		Score:        r.Score,
		Amount:       r.Amount,
		WindowDays:   r.WindowDays,
		Summary:      r.Summary,
		ContactEmail: r.ContactEmail,
		ListPrice:    r.ListPrice,
		Priority:     r.Priority,
		PackSize:     r.PackSize,
		Status:       r.Status,
	}
}

func (r *RebateReview) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRebateReview starts a rebate review in status created.
func NewRebateReview(code string, name string) *RebateReview {
	return &RebateReview{
		Code:         code,
		Name:         name,
		Country:      "",
		Score:        0.0,
		Amount:       0.0,
		WindowDays:   0,
		Summary:      "",
		ContactEmail: "",
		ListPrice:    0.0,
		Priority:     0,
		PackSize:     0,
		Status:       RebateReviewStatusCreated,
	}
}

// RebateReviewRule is a rule a rebate review must pass. Check returns its problems, or none.
type RebateReviewRule interface {
	Check(item *RebateReview) []string
}

type RebateReviewSummaryLengthRule struct {
	MaxLength int
}

var _ RebateReviewRule = (*RebateReviewSummaryLengthRule)(nil)

func (r *RebateReviewSummaryLengthRule) Check(item *RebateReview) []string {
	size := len(item.Summary)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateReviewRequiredCodeRule struct {
	Message string
}

var _ RebateReviewRule = (*RebateReviewRequiredCodeRule)(nil)

func (r *RebateReviewRequiredCodeRule) Check(item *RebateReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateReviewCountryLengthRule struct {
	MaxLength int
}

var _ RebateReviewRule = (*RebateReviewCountryLengthRule)(nil)

func (r *RebateReviewCountryLengthRule) Check(item *RebateReview) []string {
	size := len(item.Country)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateReviewAmountRangeRule struct {
	Min float64
	Max float64
}

var _ RebateReviewRule = (*RebateReviewAmountRangeRule)(nil)

func (r *RebateReviewAmountRangeRule) Check(item *RebateReview) []string {
	value := item.Amount
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, r.Max))
	}
	return problems
}

// RebateReviewValidator runs every rule of a rebate review.
type RebateReviewValidator struct {
	Rules []RebateReviewRule
}

func (r *RebateReviewValidator) Validate(item *RebateReview) []string {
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

func (r *RebateReviewValidator) RequireValid(item *RebateReview) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateReviewValidator) ValidateAll(items []*RebateReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateReviewValidator() *RebateReviewValidator {
	return &RebateReviewValidator{
		Rules: []RebateReviewRule{
			&RebateReviewSummaryLengthRule{MaxLength: 64},
			&RebateReviewRequiredCodeRule{Message: "rebate review needs a value"},
			&RebateReviewCountryLengthRule{MaxLength: 120},
			&RebateReviewAmountRangeRule{Min: 1.6, Max: 2736.4},
		},
	}
}

// RebateReviewStore keeps rebate reviews by code.
type RebateReviewStore interface {
	Find(code string) (*RebateReview, bool)
	Save(item *RebateReview)
	Remove(code string) bool
	List() []*RebateReview
}

// MemoryRebateReviewStore keeps records in memory, in the order they were first saved.
type MemoryRebateReviewStore struct {
	Items map[string]*RebateReview
	Order []string
}

var _ RebateReviewStore = (*MemoryRebateReviewStore)(nil)

func (m *MemoryRebateReviewStore) Find(code string) (*RebateReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateReviewStore) Save(item *RebateReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateReviewStore) Remove(code string) bool {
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

func (m *MemoryRebateReviewStore) List() []*RebateReview {
	out := []*RebateReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateReviewStore() RebateReviewStore {
	return &MemoryRebateReviewStore{Items: map[string]*RebateReview{}, Order: []string{}}
}

// CachedRebateReviewStore serves reads from a short-lived cache in front of another store.
type CachedRebateReviewStore struct {
	Inner  RebateReviewStore
	Cache  *cache.TTLCache[*RebateReview]
	Hits   int
	Misses int
}

var _ RebateReviewStore = (*CachedRebateReviewStore)(nil)

func (c *CachedRebateReviewStore) Find(code string) (*RebateReview, bool) {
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

func (c *CachedRebateReviewStore) Save(item *RebateReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateReviewStore) List() []*RebateReview {
	return c.Inner.List()
}

func NewCachedRebateReviewStore(inner RebateReviewStore, ttl int, clockValue clock.Clock) RebateReviewStore {
	return &CachedRebateReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateReviewQuery selects rebate reviews. Empty fields match all.
type RebateReviewQuery struct {
	Country     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RebateReviewQuery) Matches(item *RebateReview) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateReviewQuery) Apply(items []*RebateReview) []*RebateReview {
	matched := collections.Filter(items, func(candidate *RebateReview) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateReviews(store RebateReviewStore, query *RebateReviewQuery) []*RebateReview {
	return query.Apply(store.List())
}

// RebateReviewFactor is one step of the rebate review calculation.
type RebateReviewFactor interface {
	Describe() string
	Adjust(item *RebateReview, value float64) float64
}

type MinimumRebateReviewAdjuster struct {
	Minimum float64
}

var _ RebateReviewFactor = (*MinimumRebateReviewAdjuster)(nil)

func (m *MinimumRebateReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateReviewAdjuster) Adjust(item *RebateReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRebateReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateReviewFactor = (*TieredRebateReviewAdjuster)(nil)

func (trra *TieredRebateReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trra.Bounds))
}

func (trra *TieredRebateReviewAdjuster) Adjust(item *RebateReview, value float64) float64 {
	for index := range len(trra.Bounds) {
		if value <= trra.Bounds[index] && index < len(trra.Rates) {
			return value * trra.Rates[index]
		}
	}
	return value
}

type PercentRebateReviewAdjuster struct {
	Percent float64
}

var _ RebateReviewFactor = (*PercentRebateReviewAdjuster)(nil)

func (p *PercentRebateReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateReviewAdjuster) Adjust(item *RebateReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RebateReviewWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ RebateReviewFactor = (*RebateReviewWindowDaysOffsetAdjuster)(nil)

func (r *RebateReviewWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", r.Weight)
}

func (r *RebateReviewWindowDaysOffsetAdjuster) Adjust(item *RebateReview, value float64) float64 {
	return value + float64(item.WindowDays)*r.Weight
}

type CapRebateReviewAdjuster struct {
	Cap float64
}

var _ RebateReviewFactor = (*CapRebateReviewAdjuster)(nil)

func (c *CapRebateReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateReviewAdjuster) Adjust(item *RebateReview, value float64) float64 {
	return min(value, c.Cap)
}

// RebateReviewEngine runs the rebate review steps in order and keeps a trace of each.
type RebateReviewEngine struct {
	Steps   []RebateReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateReviewEngine) Evaluate(item *RebateReview) float64 {
	current := item.AdjustedVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateReviewEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateReviewEngine) EvaluateAll(items []*RebateReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateReviewEngine() *RebateReviewEngine {
	return &RebateReviewEngine{
		Steps: []RebateReviewFactor{
			&MinimumRebateReviewAdjuster{Minimum: 14.1},
			&TieredRebateReviewAdjuster{
				Bounds: []float64{204.0, 1213.0, 5340.0, 6676.0},
				Rates:  []float64{1.19, 1.11, 0.95, 1.05},
			},
			&PercentRebateReviewAdjuster{Percent: -21.8},
			&RebateReviewWindowDaysOffsetAdjuster{Weight: 0.91},
			&CapRebateReviewAdjuster{Cap: 26847.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 84876.8,
	}
}

// RebateReviewReport totals of rebate reviews by country.
type RebateReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateReviewReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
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

func BuildRebateReviewReport(title string, items []*RebateReview, clockValue clock.Clock) *RebateReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &RebateReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateReviewManager moves rebate reviews through their life cycle and keeps a journal of what it did.
type RebateReviewManager struct {
	Store     RebateReviewStore
	Validator *RebateReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateReviewEngine
}

func (r *RebateReviewManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateReviewManager) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate review %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateReviewStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RebateReviewManager) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate review %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateReviewStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RebateReviewManager) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate review %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateReviewManager) Scan(cutoff int) int {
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

func NewRebateReviewManager(store RebateReviewStore, clockValue clock.Clock) *RebateReviewManager {
	return &RebateReviewManager{
		Store:     store,
		Validator: DefaultRebateReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateReviewEngine(),
	}
}

// NormalizeRebateReviewCode puts a rebate review code in its canonical RR- form.
func NormalizeRebateReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RR-") {
		return clean
	}
	return fmt.Sprintf("RR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRebateReview runs the default retry policy against a probe that succeeds late.
func ProbeRebateReview() int {
	policy := retry.DefaultPolicy("rebate-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RebateReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
