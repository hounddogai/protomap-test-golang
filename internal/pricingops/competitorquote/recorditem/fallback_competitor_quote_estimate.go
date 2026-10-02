package recorditem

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

// FallbackCompetitorQuoteEstimateStatus where a fallback competitor quote estimate is in its life cycle.
type FallbackCompetitorQuoteEstimateStatus string

const (
	FallbackCompetitorQuoteEstimateStatusCreated   FallbackCompetitorQuoteEstimateStatus = "created"
	FallbackCompetitorQuoteEstimateStatusValidated FallbackCompetitorQuoteEstimateStatus = "validated"
	FallbackCompetitorQuoteEstimateStatusPublished FallbackCompetitorQuoteEstimateStatus = "published"
	FallbackCompetitorQuoteEstimateStatusRetired   FallbackCompetitorQuoteEstimateStatus = "retired"
)

// FallbackCompetitorQuoteEstimate is one fallback competitor quote estimate, with what the planners need to
// act on it.
type FallbackCompetitorQuoteEstimate struct {
	Code       string
	Title      string
	VendorID   string
	Discount   float64
	Phone      string
	Attributes map[string]string
	Segment    string
	Version    int
	Status     FallbackCompetitorQuoteEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackCompetitorQuoteEstimate) IsTerminal() bool {
	switch f.Status {
	case FallbackCompetitorQuoteEstimateStatusRetired:
		return true
	}
	return false
}

func (f *FallbackCompetitorQuoteEstimate) CanMoveTo(next FallbackCompetitorQuoteEstimateStatus) bool {
	switch f.Status {
	case FallbackCompetitorQuoteEstimateStatusCreated:
		switch next {
		case FallbackCompetitorQuoteEstimateStatusRetired:
			return true
		}
		return false
	case FallbackCompetitorQuoteEstimateStatusValidated:
		switch next {
		case FallbackCompetitorQuoteEstimateStatusPublished, FallbackCompetitorQuoteEstimateStatusRetired:
			return true
		}
		return false
	case FallbackCompetitorQuoteEstimateStatusPublished:
		return next == FallbackCompetitorQuoteEstimateStatusRetired
	}
	return false
}

func (f *FallbackCompetitorQuoteEstimate) MoveTo(next FallbackCompetitorQuoteEstimateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback competitor quote estimate %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FallbackCompetitorQuoteEstimate) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FallbackCompetitorQuoteEstimate) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackCompetitorQuoteEstimate) WeightedTotal() float64 {
	return math.Round((f.Discount-float64(f.Version))*100) / 100
}

func (f *FallbackCompetitorQuoteEstimate) Copy() *FallbackCompetitorQuoteEstimate {
	return &FallbackCompetitorQuoteEstimate{
		Code:       f.Code,
		Title:      f.Title,
		VendorID:   f.VendorID,
		Discount:   f.Discount,
		Phone:      f.Phone,
		Attributes: f.Attributes,
		Segment:    f.Segment,
		Version:    f.Version,
		Status:     f.Status,
	}
}

func (f *FallbackCompetitorQuoteEstimate) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFallbackCompetitorQuoteEstimate starts a fallback competitor quote estimate in status created.
func NewFallbackCompetitorQuoteEstimate(code string, title string) *FallbackCompetitorQuoteEstimate {
	return &FallbackCompetitorQuoteEstimate{
		Code:       code,
		Title:      title,
		VendorID:   "",
		Discount:   0.0,
		Phone:      "",
		Attributes: map[string]string{},
		Segment:    "",
		Version:    0,
		Status:     FallbackCompetitorQuoteEstimateStatusCreated,
	}
}

// FallbackCompetitorQuoteEstimateRule is a rule a fallback competitor quote estimate must pass. Check returns
// its problems, or none.
type FallbackCompetitorQuoteEstimateRule interface {
	Check(item *FallbackCompetitorQuoteEstimate) []string
}

type FallbackCompetitorQuoteEstimateAllowedPhoneRule struct {
	Allowed []string
}

var _ FallbackCompetitorQuoteEstimateRule = (*FallbackCompetitorQuoteEstimateAllowedPhoneRule)(nil)

func (f *FallbackCompetitorQuoteEstimateAllowedPhoneRule) Check(item *FallbackCompetitorQuoteEstimate) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Phone)) {
		return []string{fmt.Sprintf("phone %v is too long", item.Phone)}
	}
	return []string{}
}

type FallbackCompetitorQuoteEstimatePhoneLengthRule struct {
	MaxLength int
}

var _ FallbackCompetitorQuoteEstimateRule = (*FallbackCompetitorQuoteEstimatePhoneLengthRule)(nil)

func (f *FallbackCompetitorQuoteEstimatePhoneLengthRule) Check(item *FallbackCompetitorQuoteEstimate) []string {
	size := len(item.Phone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackCompetitorQuoteEstimateTitleLengthRule struct {
	MaxLength int
}

var _ FallbackCompetitorQuoteEstimateRule = (*FallbackCompetitorQuoteEstimateTitleLengthRule)(nil)

func (f *FallbackCompetitorQuoteEstimateTitleLengthRule) Check(item *FallbackCompetitorQuoteEstimate) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackCompetitorQuoteEstimateValidator runs every rule of a fallback competitor quote estimate.
type FallbackCompetitorQuoteEstimateValidator struct {
	Rules []FallbackCompetitorQuoteEstimateRule
}

func (f *FallbackCompetitorQuoteEstimateValidator) Validate(item *FallbackCompetitorQuoteEstimate) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackCompetitorQuoteEstimateValidator) RequireValid(item *FallbackCompetitorQuoteEstimate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackCompetitorQuoteEstimateValidator) ValidateAll(items []*FallbackCompetitorQuoteEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackCompetitorQuoteEstimateValidator() *FallbackCompetitorQuoteEstimateValidator {
	return &FallbackCompetitorQuoteEstimateValidator{
		Rules: []FallbackCompetitorQuoteEstimateRule{
			&FallbackCompetitorQuoteEstimateAllowedPhoneRule{Allowed: []string{"primary", "capped"}},
			&FallbackCompetitorQuoteEstimatePhoneLengthRule{MaxLength: 80},
			&FallbackCompetitorQuoteEstimateTitleLengthRule{MaxLength: 16},
		},
	}
}

// FallbackCompetitorQuoteEstimateStore keeps fallback competitor quote estimates by code.
type FallbackCompetitorQuoteEstimateStore interface {
	Find(code string) (*FallbackCompetitorQuoteEstimate, bool)
	Save(item *FallbackCompetitorQuoteEstimate)
	Remove(code string) bool
	List() []*FallbackCompetitorQuoteEstimate
}

// MemoryFallbackCompetitorQuoteEstimateStore keeps records in memory, in the order they were first saved.
type MemoryFallbackCompetitorQuoteEstimateStore struct {
	Items map[string]*FallbackCompetitorQuoteEstimate
	Order []string
}

var _ FallbackCompetitorQuoteEstimateStore = (*MemoryFallbackCompetitorQuoteEstimateStore)(nil)

func (m *MemoryFallbackCompetitorQuoteEstimateStore) Find(code string) (*FallbackCompetitorQuoteEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackCompetitorQuoteEstimateStore) Save(item *FallbackCompetitorQuoteEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackCompetitorQuoteEstimateStore) Remove(code string) bool {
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

func (m *MemoryFallbackCompetitorQuoteEstimateStore) List() []*FallbackCompetitorQuoteEstimate {
	out := []*FallbackCompetitorQuoteEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackCompetitorQuoteEstimateStore() FallbackCompetitorQuoteEstimateStore {
	return &MemoryFallbackCompetitorQuoteEstimateStore{
		Items: map[string]*FallbackCompetitorQuoteEstimate{},
		Order: []string{},
	}
}

// CachedFallbackCompetitorQuoteEstimateStore serves reads from a short-lived cache in front of another store.
type CachedFallbackCompetitorQuoteEstimateStore struct {
	Inner  FallbackCompetitorQuoteEstimateStore
	Cache  *cache.TTLCache[*FallbackCompetitorQuoteEstimate]
	Hits   int
	Misses int
}

var _ FallbackCompetitorQuoteEstimateStore = (*CachedFallbackCompetitorQuoteEstimateStore)(nil)

func (c *CachedFallbackCompetitorQuoteEstimateStore) Find(code string) (*FallbackCompetitorQuoteEstimate, bool) {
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

func (c *CachedFallbackCompetitorQuoteEstimateStore) Save(item *FallbackCompetitorQuoteEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackCompetitorQuoteEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackCompetitorQuoteEstimateStore) List() []*FallbackCompetitorQuoteEstimate {
	return c.Inner.List()
}

func NewCachedFallbackCompetitorQuoteEstimateStore(inner FallbackCompetitorQuoteEstimateStore, ttl int, clockValue clock.Clock) FallbackCompetitorQuoteEstimateStore {
	return &CachedFallbackCompetitorQuoteEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackCompetitorQuoteEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackCompetitorQuoteEstimateQuery selects fallback competitor quote estimates. Empty fields match all.
type FallbackCompetitorQuoteEstimateQuery struct {
	Segment     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (f *FallbackCompetitorQuoteEstimateQuery) Matches(item *FallbackCompetitorQuoteEstimate) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Discount < f.MinDiscount {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackCompetitorQuoteEstimateQuery) Apply(items []*FallbackCompetitorQuoteEstimate) []*FallbackCompetitorQuoteEstimate {
	matched := collections.Filter(items, func(candidate *FallbackCompetitorQuoteEstimate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackCompetitorQuoteEstimates(store FallbackCompetitorQuoteEstimateStore, query *FallbackCompetitorQuoteEstimateQuery) []*FallbackCompetitorQuoteEstimate {
	return query.Apply(store.List())
}

// FallbackCompetitorQuoteEstimateStep is one step of the fallback competitor quote estimate calculation.
type FallbackCompetitorQuoteEstimateStep interface {
	Describe() string
	Adjust(item *FallbackCompetitorQuoteEstimate, value float64) float64
}

type CapFallbackCompetitorQuoteEstimateAdjuster struct {
	Cap float64
}

var _ FallbackCompetitorQuoteEstimateStep = (*CapFallbackCompetitorQuoteEstimateAdjuster)(nil)

func (c *CapFallbackCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackCompetitorQuoteEstimateAdjuster) Adjust(item *FallbackCompetitorQuoteEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumFallbackCompetitorQuoteEstimateAdjuster struct {
	Minimum float64
}

var _ FallbackCompetitorQuoteEstimateStep = (*MinimumFallbackCompetitorQuoteEstimateAdjuster)(nil)

func (m *MinimumFallbackCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackCompetitorQuoteEstimateAdjuster) Adjust(item *FallbackCompetitorQuoteEstimate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentFallbackCompetitorQuoteEstimateAdjuster struct {
	Percent float64
}

var _ FallbackCompetitorQuoteEstimateStep = (*PercentFallbackCompetitorQuoteEstimateAdjuster)(nil)

func (p *PercentFallbackCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackCompetitorQuoteEstimateAdjuster) Adjust(item *FallbackCompetitorQuoteEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredFallbackCompetitorQuoteEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackCompetitorQuoteEstimateStep = (*TieredFallbackCompetitorQuoteEstimateAdjuster)(nil)

func (tfcqea *TieredFallbackCompetitorQuoteEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfcqea.Bounds))
}

func (tfcqea *TieredFallbackCompetitorQuoteEstimateAdjuster) Adjust(item *FallbackCompetitorQuoteEstimate, value float64) float64 {
	for index := range len(tfcqea.Bounds) {
		if value <= tfcqea.Bounds[index] && index < len(tfcqea.Rates) {
			return value * tfcqea.Rates[index]
		}
	}
	return value
}

// FallbackCompetitorQuoteEstimateEngine runs the fallback competitor quote estimate steps in order and keeps
// a trace of each.
type FallbackCompetitorQuoteEstimateEngine struct {
	Steps   []FallbackCompetitorQuoteEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackCompetitorQuoteEstimateEngine) Price(item *FallbackCompetitorQuoteEstimate) float64 {
	current := item.WeightedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackCompetitorQuoteEstimateEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackCompetitorQuoteEstimateEngine) EvaluateAll(items []*FallbackCompetitorQuoteEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackCompetitorQuoteEstimateEngine() *FallbackCompetitorQuoteEstimateEngine {
	return &FallbackCompetitorQuoteEstimateEngine{
		Steps: []FallbackCompetitorQuoteEstimateStep{
			&CapFallbackCompetitorQuoteEstimateAdjuster{Cap: 33967.0},
			&MinimumFallbackCompetitorQuoteEstimateAdjuster{Minimum: 41.7},
			&PercentFallbackCompetitorQuoteEstimateAdjuster{Percent: -10.9},
			&TieredFallbackCompetitorQuoteEstimateAdjuster{
				Bounds: []float64{847.0, 5506.0},
				Rates:  []float64{1.13, 1.0},
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 59709.9,
	}
}

// FallbackCompetitorQuoteEstimateReport totals of fallback competitor quote estimates by segment.
type FallbackCompetitorQuoteEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackCompetitorQuoteEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackCompetitorQuoteEstimateReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"segment", "count", "total", "share"})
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

func BuildFallbackCompetitorQuoteEstimateReport(title string, items []*FallbackCompetitorQuoteEstimate, clockValue clock.Clock) *FallbackCompetitorQuoteEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &FallbackCompetitorQuoteEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func FallbackCompetitorQuoteEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeFallbackCompetitorQuoteEstimate runs the default retry policy against a probe that succeeds late.
func ProbeFallbackCompetitorQuoteEstimate() int {
	policy := retry.DefaultPolicy("fallback-competitor-quote-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyFallbackCompetitorQuoteEstimate names the band a fallback competitor quote estimate score falls in.
func ClassifyFallbackCompetitorQuoteEstimate(score float64) string {
	if score < 23.4 {
		return "ok"
	}
	if score < 32.7 {
		return "high"
	}
	if score < 69.8 {
		return "low"
	}
	if score < 73.0 {
		return "elevated"
	}
	return "critical"
}
