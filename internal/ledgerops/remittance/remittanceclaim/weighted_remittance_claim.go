// Package remittanceclaim holds the weighted remittance claim records of ledgerops's remittance work, and the
// rules, stores, and calculations around them.
package remittanceclaim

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedRemittanceClaimStatus where a weighted remittance claim is in its life cycle.
type WeightedRemittanceClaimStatus string

const (
	WeightedRemittanceClaimStatusCreated   WeightedRemittanceClaimStatus = "created"
	WeightedRemittanceClaimStatusValidated WeightedRemittanceClaimStatus = "validated"
	WeightedRemittanceClaimStatusPublished WeightedRemittanceClaimStatus = "published"
	WeightedRemittanceClaimStatusRetired   WeightedRemittanceClaimStatus = "retired"
)

// WeightedRemittanceClaim is one weighted remittance claim, with what the planners need to act on it.
type WeightedRemittanceClaim struct {
	Code       string
	Title      string
	Aisle      string
	Currency   string
	FloorValue float64
	Rate       float64
	Label      string
	ListPrice  float64
	Summary    string
	Status     WeightedRemittanceClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedRemittanceClaim) IsTerminal() bool {
	switch w.Status {
	case WeightedRemittanceClaimStatusRetired:
		return true
	}
	return false
}

func (w *WeightedRemittanceClaim) CanMoveTo(next WeightedRemittanceClaimStatus) bool {
	switch w.Status {
	case WeightedRemittanceClaimStatusCreated:
		switch next {
		case WeightedRemittanceClaimStatusPublished:
			return true
		}
		return false
	case WeightedRemittanceClaimStatusValidated:
		switch next {
		case WeightedRemittanceClaimStatusRetired:
			return true
		}
		return false
	case WeightedRemittanceClaimStatusPublished:
		return next == WeightedRemittanceClaimStatusRetired
	}
	return false
}

func (w *WeightedRemittanceClaim) MoveTo(next WeightedRemittanceClaimStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted remittance claim %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedRemittanceClaim) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", w.Code, w.Title)
}

func (w *WeightedRemittanceClaim) ProjectedLoad() float64 {
	return math.Round(w.FloorValue*w.ListPrice*100) / 100
}

func (w *WeightedRemittanceClaim) Copy() *WeightedRemittanceClaim {
	return &WeightedRemittanceClaim{
		Code:       w.Code,
		Title:      w.Title,
		Aisle:      w.Aisle,
		Currency:   w.Currency,
		FloorValue: w.FloorValue,
		Rate:       w.Rate,
		Label:      w.Label,
		ListPrice:  w.ListPrice,
		Summary:    w.Summary,
		Status:     w.Status,
	}
}

func (w *WeightedRemittanceClaim) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedRemittanceClaim starts a weighted remittance claim in status created.
func NewWeightedRemittanceClaim(code string, title string) *WeightedRemittanceClaim {
	return &WeightedRemittanceClaim{
		Code:       code,
		Title:      title,
		Aisle:      "",
		Currency:   "",
		FloorValue: 0.0,
		Rate:       0.0,
		Label:      "",
		ListPrice:  0.0,
		Summary:    "",
		Status:     WeightedRemittanceClaimStatusCreated,
	}
}

// WeightedRemittanceClaimRule is a rule a weighted remittance claim must pass. Check returns its problems, or
// none.
type WeightedRemittanceClaimRule interface {
	Check(item *WeightedRemittanceClaim) []string
}

type WeightedRemittanceClaimAllowedSummaryRule struct {
	Allowed []string
}

var _ WeightedRemittanceClaimRule = (*WeightedRemittanceClaimAllowedSummaryRule)(nil)

func (w *WeightedRemittanceClaimAllowedSummaryRule) Check(item *WeightedRemittanceClaim) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is unknown", item.Summary)}
	}
	return []string{}
}

type WeightedRemittanceClaimAisleLengthRule struct {
	MaxLength int
}

var _ WeightedRemittanceClaimRule = (*WeightedRemittanceClaimAisleLengthRule)(nil)

func (w *WeightedRemittanceClaimAisleLengthRule) Check(item *WeightedRemittanceClaim) []string {
	size := len(item.Aisle)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedRemittanceClaimRequiredTitleRule struct {
	Message string
}

var _ WeightedRemittanceClaimRule = (*WeightedRemittanceClaimRequiredTitleRule)(nil)

func (w *WeightedRemittanceClaimRequiredTitleRule) Check(item *WeightedRemittanceClaim) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedRemittanceClaimFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedRemittanceClaimRule = (*WeightedRemittanceClaimFloorValueRangeRule)(nil)

func (w *WeightedRemittanceClaimFloorValueRangeRule) Check(item *WeightedRemittanceClaim) []string {
	value := item.FloorValue
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedRemittanceClaimValidator runs every rule of a weighted remittance claim.
type WeightedRemittanceClaimValidator struct {
	Rules []WeightedRemittanceClaimRule
}

func (w *WeightedRemittanceClaimValidator) Validate(item *WeightedRemittanceClaim) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedRemittanceClaimValidator) RequireValid(item *WeightedRemittanceClaim) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedRemittanceClaimValidator) ValidateAll(items []*WeightedRemittanceClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedRemittanceClaimValidator() *WeightedRemittanceClaimValidator {
	return &WeightedRemittanceClaimValidator{
		Rules: []WeightedRemittanceClaimRule{
			&WeightedRemittanceClaimAllowedSummaryRule{Allowed: []string{"pending", "regional", "fallback"}},
			&WeightedRemittanceClaimAisleLengthRule{MaxLength: 64},
			&WeightedRemittanceClaimRequiredTitleRule{Message: "weighted remittance claim needs a value"},
			&WeightedRemittanceClaimFloorValueRangeRule{Min: 5.3, Max: 3597.0},
		},
	}
}

// WeightedRemittanceClaimStore keeps weighted remittance claims by code.
type WeightedRemittanceClaimStore interface {
	Find(code string) (*WeightedRemittanceClaim, bool)
	Save(item *WeightedRemittanceClaim)
	Remove(code string) bool
	List() []*WeightedRemittanceClaim
}

// MemoryWeightedRemittanceClaimStore keeps records in memory, in the order they were first saved.
type MemoryWeightedRemittanceClaimStore struct {
	Items map[string]*WeightedRemittanceClaim
	Order []string
}

var _ WeightedRemittanceClaimStore = (*MemoryWeightedRemittanceClaimStore)(nil)

func (m *MemoryWeightedRemittanceClaimStore) Find(code string) (*WeightedRemittanceClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedRemittanceClaimStore) Save(item *WeightedRemittanceClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedRemittanceClaimStore) Remove(code string) bool {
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

func (m *MemoryWeightedRemittanceClaimStore) List() []*WeightedRemittanceClaim {
	out := []*WeightedRemittanceClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedRemittanceClaimStore() WeightedRemittanceClaimStore {
	return &MemoryWeightedRemittanceClaimStore{Items: map[string]*WeightedRemittanceClaim{}, Order: []string{}}
}

// CachedWeightedRemittanceClaimStore serves reads from a short-lived cache in front of another store.
type CachedWeightedRemittanceClaimStore struct {
	Inner  WeightedRemittanceClaimStore
	Cache  *cache.TTLCache[*WeightedRemittanceClaim]
	Hits   int
	Misses int
}

var _ WeightedRemittanceClaimStore = (*CachedWeightedRemittanceClaimStore)(nil)

func (c *CachedWeightedRemittanceClaimStore) Find(code string) (*WeightedRemittanceClaim, bool) {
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

func (c *CachedWeightedRemittanceClaimStore) Save(item *WeightedRemittanceClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedRemittanceClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedRemittanceClaimStore) List() []*WeightedRemittanceClaim {
	return c.Inner.List()
}

func NewCachedWeightedRemittanceClaimStore(inner WeightedRemittanceClaimStore, ttl int, clockValue clock.Clock) WeightedRemittanceClaimStore {
	return &CachedWeightedRemittanceClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedRemittanceClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedRemittanceClaimQuery selects weighted remittance claims. Empty fields match all.
type WeightedRemittanceClaimQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (w *WeightedRemittanceClaimQuery) Matches(item *WeightedRemittanceClaim) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.FloorValue < w.MinFloorValue {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedRemittanceClaimQuery) Apply(items []*WeightedRemittanceClaim) []*WeightedRemittanceClaim {
	matched := collections.Filter(items, func(candidate *WeightedRemittanceClaim) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedRemittanceClaims(store WeightedRemittanceClaimStore, query *WeightedRemittanceClaimQuery) []*WeightedRemittanceClaim {
	return query.Apply(store.List())
}

// WeightedRemittanceClaimAdjuster is one step of the weighted remittance claim calculation.
type WeightedRemittanceClaimAdjuster interface {
	Describe() string
	Adjust(item *WeightedRemittanceClaim, value float64) float64
}

type PercentWeightedRemittanceClaimAdjuster struct {
	Percent float64
}

var _ WeightedRemittanceClaimAdjuster = (*PercentWeightedRemittanceClaimAdjuster)(nil)

func (p *PercentWeightedRemittanceClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedRemittanceClaimAdjuster) Adjust(item *WeightedRemittanceClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedWeightedRemittanceClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedRemittanceClaimAdjuster = (*FlaggedWeightedRemittanceClaimAdjuster)(nil)

func (f *FlaggedWeightedRemittanceClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedRemittanceClaimAdjuster) Adjust(item *WeightedRemittanceClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredWeightedRemittanceClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedRemittanceClaimAdjuster = (*TieredWeightedRemittanceClaimAdjuster)(nil)

func (twrca *TieredWeightedRemittanceClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twrca.Bounds))
}

func (twrca *TieredWeightedRemittanceClaimAdjuster) Adjust(item *WeightedRemittanceClaim, value float64) float64 {
	for index := range len(twrca.Bounds) {
		if value <= twrca.Bounds[index] && index < len(twrca.Rates) {
			return value * twrca.Rates[index]
		}
	}
	return value
}

type WeightedRemittanceClaimRateOffsetAdjuster struct {
	Weight float64
}

var _ WeightedRemittanceClaimAdjuster = (*WeightedRemittanceClaimRateOffsetAdjuster)(nil)

func (w *WeightedRemittanceClaimRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", w.Weight)
}

func (w *WeightedRemittanceClaimRateOffsetAdjuster) Adjust(item *WeightedRemittanceClaim, value float64) float64 {
	return value + item.Rate*w.Weight
}

// WeightedRemittanceClaimEngine runs the weighted remittance claim steps in order and keeps a trace of each.
type WeightedRemittanceClaimEngine struct {
	Steps   []WeightedRemittanceClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedRemittanceClaimEngine) Compute(item *WeightedRemittanceClaim) float64 {
	current := item.ProjectedLoad()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedRemittanceClaimEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedRemittanceClaimEngine) EvaluateAll(items []*WeightedRemittanceClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedRemittanceClaimEngine(flagsValue *flags.Registry) *WeightedRemittanceClaimEngine {
	return &WeightedRemittanceClaimEngine{
		Steps: []WeightedRemittanceClaimAdjuster{
			&PercentWeightedRemittanceClaimAdjuster{Percent: -16.8},
			&FlaggedWeightedRemittanceClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-remittance-claim-scheduled",
				Percent: -6.7,
			},
			&TieredWeightedRemittanceClaimAdjuster{
				Bounds: []float64{481.0, 1908.0, 6681.0},
				Rates:  []float64{0.86, 0.82, 1.01},
			},
			&WeightedRemittanceClaimRateOffsetAdjuster{Weight: 0.1},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 63919.5,
	}
}

// WeightedRemittanceClaimView how screens and exports show a weighted remittance claim.
type WeightedRemittanceClaimView struct {
	Code          string
	Title         string
	Aisle         string
	Currency      string
	FloorValue    string
	Rate          string
	LabelText     string
	ListPriceText string
	Summary       string
	StatusLabel   string
}

func ToWeightedRemittanceClaimView(item *WeightedRemittanceClaim) *WeightedRemittanceClaimView {
	return &WeightedRemittanceClaimView{
		Code:          item.Code,
		Title:         item.Title,
		Aisle:         item.Aisle,
		Currency:      item.Currency,
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		LabelText:     item.Label,
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Summary:       text.Truncate(item.Summary, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedRemittanceClaimViews(items []*WeightedRemittanceClaim) []*WeightedRemittanceClaimView {
	views := []*WeightedRemittanceClaimView{}
	for _, item := range items {
		views = append(views, ToWeightedRemittanceClaimView(item))
	}
	return views
}

func SumWeightedRemittanceClaimView(view *WeightedRemittanceClaimView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedFloorValue + parsedRate + parsedListPrice, nil
}

// WeightedRemittanceClaimReport totals of weighted remittance claims by title.
type WeightedRemittanceClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedRemittanceClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedRemittanceClaimReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedRemittanceClaimReport(title string, items []*WeightedRemittanceClaim, clockValue clock.Clock) *WeightedRemittanceClaimReport {
	groups := collections.GroupBy(items, func(entry *WeightedRemittanceClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedRemittanceClaim) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedRemittanceClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyWeightedRemittanceClaim names the band a weighted remittance claim score falls in.
func ClassifyWeightedRemittanceClaim(score float64) string {
	if score < 17.6 {
		return "medium"
	}
	if score < 25.8 {
		return "low"
	}
	if score < 61.9 {
		return "critical"
	}
	if score < 83.2 {
		return "watch"
	}
	return "ok"
}

// NormalizeWeightedRemittanceClaimCode puts a weighted remittance claim code in its canonical WRC- form.
func NormalizeWeightedRemittanceClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WRC-") {
		return clean
	}
	return fmt.Sprintf("WRC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWeightedRemittanceClaim runs the default retry policy against a probe that succeeds late.
func ProbeWeightedRemittanceClaim() int {
	policy := retry.DefaultPolicy("weighted-remittance-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
