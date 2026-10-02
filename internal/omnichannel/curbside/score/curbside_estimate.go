package score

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

// CurbsideEstimateStatus where a curbside estimate is in its life cycle.
type CurbsideEstimateStatus string

const (
	CurbsideEstimateStatusOpen     CurbsideEstimateStatus = "open"
	CurbsideEstimateStatusInReview CurbsideEstimateStatus = "in_review"
	CurbsideEstimateStatusResolved CurbsideEstimateStatus = "resolved"
	CurbsideEstimateStatusReopened CurbsideEstimateStatus = "reopened"
	CurbsideEstimateStatusArchived CurbsideEstimateStatus = "archived"
)

// CurbsideEstimate is a curbside estimate. Its code is unique within a tenant.
type CurbsideEstimate struct {
	Code         string
	Label        string
	ListPrice    float64
	Approved     bool
	Currency     string
	Ceiling      float64
	Margin       float64
	ContactEmail string
	Channel      string
	BasketSize   int
	Status       CurbsideEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideEstimate) IsTerminal() bool {
	switch c.Status {
	case CurbsideEstimateStatusArchived:
		return true
	}
	return false
}

func (c *CurbsideEstimate) CanMoveTo(next CurbsideEstimateStatus) bool {
	switch c.Status {
	case CurbsideEstimateStatusOpen:
		return next == CurbsideEstimateStatusResolved || next == CurbsideEstimateStatusArchived
	case CurbsideEstimateStatusInReview:
		switch next {
		case CurbsideEstimateStatusReopened:
			return true
		}
		return false
	case CurbsideEstimateStatusResolved:
		return next == CurbsideEstimateStatusReopened || next == CurbsideEstimateStatusArchived
	case CurbsideEstimateStatusReopened:
		return next == CurbsideEstimateStatusArchived
	}
	return false
}

func (c *CurbsideEstimate) MoveTo(next CurbsideEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "curbside estimate", c.Code)
}

func (c *CurbsideEstimate) ProjectedExposure() float64 {
	return math.Round((c.Ceiling-float64(c.BasketSize))*100) / 100
}

func (c *CurbsideEstimate) Copy() *CurbsideEstimate {
	return &CurbsideEstimate{
		Code:         c.Code,
		Label:        c.Label,
		ListPrice:    c.ListPrice,
		Approved:     c.Approved,
		Currency:     c.Currency,
		Ceiling:      c.Ceiling,
		Margin:       c.Margin,
		ContactEmail: c.ContactEmail,
		Channel:      c.Channel,
		BasketSize:   c.BasketSize,
		Status:       c.Status,
	}
}

func (c *CurbsideEstimate) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCurbsideEstimate starts a curbside estimate in status open.
func NewCurbsideEstimate(code string, label string) *CurbsideEstimate {
	return &CurbsideEstimate{
		Code:         code,
		Label:        label,
		ListPrice:    0.0,
		Approved:     false,
		Currency:     "",
		Ceiling:      0.0,
		Margin:       0.0,
		ContactEmail: "",
		Channel:      "",
		BasketSize:   0,
		Status:       CurbsideEstimateStatusOpen,
	}
}

// CurbsideEstimateStore keeps curbside estimates by code.
type CurbsideEstimateStore interface {
	Find(code string) (*CurbsideEstimate, bool)
	Save(item *CurbsideEstimate)
	Remove(code string) bool
	List() []*CurbsideEstimate
}

// MemoryCurbsideEstimateStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideEstimateStore struct {
	Items map[string]*CurbsideEstimate
	Order []string
}

var _ CurbsideEstimateStore = (*MemoryCurbsideEstimateStore)(nil)

func (m *MemoryCurbsideEstimateStore) Find(code string) (*CurbsideEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideEstimateStore) Save(item *CurbsideEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideEstimateStore) Remove(code string) bool {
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

func (m *MemoryCurbsideEstimateStore) List() []*CurbsideEstimate {
	out := []*CurbsideEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideEstimateStore() CurbsideEstimateStore {
	return &MemoryCurbsideEstimateStore{Items: map[string]*CurbsideEstimate{}, Order: []string{}}
}

// CachedCurbsideEstimateStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideEstimateStore struct {
	Inner  CurbsideEstimateStore
	Cache  *cache.TTLCache[*CurbsideEstimate]
	Hits   int
	Misses int
}

var _ CurbsideEstimateStore = (*CachedCurbsideEstimateStore)(nil)

func (c *CachedCurbsideEstimateStore) Find(code string) (*CurbsideEstimate, bool) {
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

func (c *CachedCurbsideEstimateStore) Save(item *CurbsideEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideEstimateStore) List() []*CurbsideEstimate {
	return c.Inner.List()
}

func NewCachedCurbsideEstimateStore(inner CurbsideEstimateStore, ttl int, clockValue clock.Clock) CurbsideEstimateStore {
	return &CachedCurbsideEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideEstimateQuery selects curbside estimates. Empty fields match all.
type CurbsideEstimateQuery struct {
	Channel    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (c *CurbsideEstimateQuery) Matches(item *CurbsideEstimate) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.Ceiling < c.MinCeiling {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideEstimateQuery) Apply(items []*CurbsideEstimate) []*CurbsideEstimate {
	matched := collections.Filter(items, func(candidate *CurbsideEstimate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideEstimates(store CurbsideEstimateStore, query *CurbsideEstimateQuery) []*CurbsideEstimate {
	return query.Apply(store.List())
}

// CurbsideEstimateFactor is one step of the curbside estimate calculation.
type CurbsideEstimateFactor interface {
	Describe() string
	Adjust(item *CurbsideEstimate, value float64) float64
}

type CapCurbsideEstimateAdjuster struct {
	Cap float64
}

var _ CurbsideEstimateFactor = (*CapCurbsideEstimateAdjuster)(nil)

func (c *CapCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideEstimateAdjuster) Adjust(item *CurbsideEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCurbsideEstimateAdjuster struct {
	Step float64
}

var _ CurbsideEstimateFactor = (*RoundingCurbsideEstimateAdjuster)(nil)

func (r *RoundingCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCurbsideEstimateAdjuster) Adjust(item *CurbsideEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredCurbsideEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideEstimateFactor = (*TieredCurbsideEstimateAdjuster)(nil)

func (tcea *TieredCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcea.Bounds))
}

func (tcea *TieredCurbsideEstimateAdjuster) Adjust(item *CurbsideEstimate, value float64) float64 {
	for index := range len(tcea.Bounds) {
		if value <= tcea.Bounds[index] && index < len(tcea.Rates) {
			return value * tcea.Rates[index]
		}
	}
	return value
}

type PercentCurbsideEstimateAdjuster struct {
	Percent float64
}

var _ CurbsideEstimateFactor = (*PercentCurbsideEstimateAdjuster)(nil)

func (p *PercentCurbsideEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideEstimateAdjuster) Adjust(item *CurbsideEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CurbsideEstimateEngine runs the curbside estimate steps in order and keeps a trace of each.
type CurbsideEstimateEngine struct {
	Steps   []CurbsideEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideEstimateEngine) Evaluate(item *CurbsideEstimate) float64 {
	current := item.ProjectedExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CurbsideEstimateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideEstimateEngine) EvaluateAll(items []*CurbsideEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCurbsideEstimateEngine() *CurbsideEstimateEngine {
	return &CurbsideEstimateEngine{
		Steps: []CurbsideEstimateFactor{
			&CapCurbsideEstimateAdjuster{Cap: 11022.0},
			&RoundingCurbsideEstimateAdjuster{Step: 5.0},
			&TieredCurbsideEstimateAdjuster{
				Bounds: []float64{366.0, 4063.0, 4404.0},
				Rates:  []float64{0.82, 1.16, 0.84},
			},
			&PercentCurbsideEstimateAdjuster{Percent: 20.3},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 48906.4,
	}
}

// CurbsideEstimateView how screens and exports show a curbside estimate.
type CurbsideEstimateView struct {
	Code          string
	Label         string
	ListPriceText string
	Approved      string
	Currency      string
	CeilingText   string
	MarginText    string
	ContactEmail  string
	Channel       string
	BasketSize    string
	StatusLabel   string
}

func ToCurbsideEstimateView(item *CurbsideEstimate) *CurbsideEstimateView {
	return &CurbsideEstimateView{
		Code:          text.Truncate(item.Code, 120),
		Label:         text.Truncate(item.Label, 120),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Currency:      item.Currency,
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		MarginText:    strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ContactEmail:  item.ContactEmail,
		Channel:       item.Channel,
		BasketSize:    strconv.Itoa(item.BasketSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideEstimateViews(items []*CurbsideEstimate) []*CurbsideEstimateView {
	views := []*CurbsideEstimateView{}
	for _, item := range items {
		views = append(views, ToCurbsideEstimateView(item))
	}
	return views
}

func SumCurbsideEstimateView(view *CurbsideEstimateView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedListPrice + parsedCeiling + parsedMargin, nil
}

// CurbsideEstimateReport totals of curbside estimates by channel.
type CurbsideEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideEstimateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCurbsideEstimateReport(title string, items []*CurbsideEstimate, clockValue clock.Clock) *CurbsideEstimateReport {
	groups := collections.GroupBy(items, func(entry *CurbsideEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CurbsideEstimate) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CurbsideEstimateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeCurbsideEstimate runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideEstimate() int {
	policy := retry.DefaultPolicy("curbside-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CurbsideEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergeCurbsideEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyCurbsideEstimate names the band a curbside estimate score falls in.
func ClassifyCurbsideEstimate(scoreValue float64) string {
	if scoreValue < 35.1 {
		return "elevated"
	}
	if scoreValue < 66.1 {
		return "ok"
	}
	return "medium"
}
