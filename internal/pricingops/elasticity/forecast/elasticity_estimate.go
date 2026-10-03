package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityEstimateStatus where a elasticity estimate is in its life cycle.
type ElasticityEstimateStatus string

const (
	ElasticityEstimateStatusRequested ElasticityEstimateStatus = "requested"
	ElasticityEstimateStatusGranted   ElasticityEstimateStatus = "granted"
	ElasticityEstimateStatusRevoked   ElasticityEstimateStatus = "revoked"
	ElasticityEstimateStatusExpired   ElasticityEstimateStatus = "expired"
)

// ElasticityEstimate is a elasticity estimate as the elasticity team keeps it.
type ElasticityEstimate struct {
	Code       string
	Label      string
	Ceiling    float64
	Attributes map[string]string
	Summary    string
	Status     ElasticityEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityEstimate) IsTerminal() bool {
	switch e.Status {
	case ElasticityEstimateStatusExpired:
		return true
	}
	return false
}

func (e *ElasticityEstimate) CanMoveTo(next ElasticityEstimateStatus) bool {
	switch e.Status {
	case ElasticityEstimateStatusRequested:
		switch next {
		case ElasticityEstimateStatusGranted, ElasticityEstimateStatusRevoked:
			return true
		}
		return false
	case ElasticityEstimateStatusGranted:
		return next == ElasticityEstimateStatusExpired
	case ElasticityEstimateStatusRevoked:
		switch next {
		case ElasticityEstimateStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityEstimate) MoveTo(next ElasticityEstimateStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity estimate %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Label)
}

func (e *ElasticityEstimate) Attribute(key string, fallback string) string {
	found, ok := e.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (e *ElasticityEstimate) MeasuredValue() float64 {
	return e.Ceiling
}

func (e *ElasticityEstimate) Copy() *ElasticityEstimate {
	return &ElasticityEstimate{
		Code:       e.Code,
		Label:      e.Label,
		Ceiling:    e.Ceiling,
		Attributes: e.Attributes,
		Summary:    e.Summary,
		Status:     e.Status,
	}
}

func (e *ElasticityEstimate) GroupKey() string {
	return text.Normalize(e.Label)
}

// NewElasticityEstimate starts a elasticity estimate in status requested.
func NewElasticityEstimate(code string, label string) *ElasticityEstimate {
	return &ElasticityEstimate{
		Code:       code,
		Label:      label,
		Ceiling:    0.0,
		Attributes: map[string]string{},
		Summary:    "",
		Status:     ElasticityEstimateStatusRequested,
	}
}

// ElasticityEstimateStore keeps elasticity estimates by code.
type ElasticityEstimateStore interface {
	Find(code string) (*ElasticityEstimate, bool)
	Save(item *ElasticityEstimate)
	Remove(code string) bool
	List() []*ElasticityEstimate
}

// MemoryElasticityEstimateStore keeps records in memory, in the order they were first saved.
type MemoryElasticityEstimateStore struct {
	Items map[string]*ElasticityEstimate
	Order []string
}

var _ ElasticityEstimateStore = (*MemoryElasticityEstimateStore)(nil)

func (m *MemoryElasticityEstimateStore) Find(code string) (*ElasticityEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityEstimateStore) Save(item *ElasticityEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityEstimateStore) Remove(code string) bool {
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

func (m *MemoryElasticityEstimateStore) List() []*ElasticityEstimate {
	out := []*ElasticityEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityEstimateStore() ElasticityEstimateStore {
	return &MemoryElasticityEstimateStore{Items: map[string]*ElasticityEstimate{}, Order: []string{}}
}

// CachedElasticityEstimateStore serves reads from a short-lived cache in front of another store.
type CachedElasticityEstimateStore struct {
	Inner  ElasticityEstimateStore
	Cache  *cache.TTLCache[*ElasticityEstimate]
	Hits   int
	Misses int
}

var _ ElasticityEstimateStore = (*CachedElasticityEstimateStore)(nil)

func (c *CachedElasticityEstimateStore) Find(code string) (*ElasticityEstimate, bool) {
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

func (c *CachedElasticityEstimateStore) Save(item *ElasticityEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityEstimateStore) List() []*ElasticityEstimate {
	return c.Inner.List()
}

func NewCachedElasticityEstimateStore(inner ElasticityEstimateStore, ttl int, clockValue clock.Clock) ElasticityEstimateStore {
	return &CachedElasticityEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityEstimateQuery selects elasticity estimates. Empty fields match all.
type ElasticityEstimateQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (e *ElasticityEstimateQuery) Matches(item *ElasticityEstimate) bool {
	if e.Label != "" && text.Normalize(item.Label) != text.Normalize(e.Label) {
		return false
	}
	if item.Ceiling < e.MinCeiling {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityEstimateQuery) Apply(items []*ElasticityEstimate) []*ElasticityEstimate {
	matched := collections.Filter(items, func(candidate *ElasticityEstimate) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityEstimates(store ElasticityEstimateStore, query *ElasticityEstimateQuery) []*ElasticityEstimate {
	return query.Apply(store.List())
}

// ElasticityEstimateModifier is one step of the elasticity estimate calculation.
type ElasticityEstimateModifier interface {
	Describe() string
	Adjust(item *ElasticityEstimate, value float64) float64
}

type PercentElasticityEstimateAdjuster struct {
	Percent float64
}

var _ ElasticityEstimateModifier = (*PercentElasticityEstimateAdjuster)(nil)

func (p *PercentElasticityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentElasticityEstimateAdjuster) Adjust(item *ElasticityEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedElasticityEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ElasticityEstimateModifier = (*FlaggedElasticityEstimateAdjuster)(nil)

func (f *FlaggedElasticityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedElasticityEstimateAdjuster) Adjust(item *ElasticityEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapElasticityEstimateAdjuster struct {
	Cap float64
}

var _ ElasticityEstimateModifier = (*CapElasticityEstimateAdjuster)(nil)

func (c *CapElasticityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapElasticityEstimateAdjuster) Adjust(item *ElasticityEstimate, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingElasticityEstimateAdjuster struct {
	Step float64
}

var _ ElasticityEstimateModifier = (*RoundingElasticityEstimateAdjuster)(nil)

func (r *RoundingElasticityEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingElasticityEstimateAdjuster) Adjust(item *ElasticityEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ElasticityEstimateEngine runs the elasticity estimate steps in order and keeps a trace of each.
type ElasticityEstimateEngine struct {
	Steps   []ElasticityEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *ElasticityEstimateEngine) Compute(item *ElasticityEstimate) float64 {
	current := item.MeasuredValue()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *ElasticityEstimateEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *ElasticityEstimateEngine) EvaluateAll(items []*ElasticityEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultElasticityEstimateEngine(flagsValue *flags.Registry) *ElasticityEstimateEngine {
	return &ElasticityEstimateEngine{
		Steps: []ElasticityEstimateModifier{
			&PercentElasticityEstimateAdjuster{Percent: -19.9},
			&FlaggedElasticityEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "elasticity-estimate-legacy",
				Percent: 5.2,
			},
			&CapElasticityEstimateAdjuster{Cap: 5435.0},
			&RoundingElasticityEstimateAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 54913.4,
	}
}

// ElasticityEstimateView how screens and exports show a elasticity estimate.
type ElasticityEstimateView struct {
	CodeText    string
	Label       string
	CeilingText string
	Summary     string
	StatusLabel string
}

func ToElasticityEstimateView(item *ElasticityEstimate) *ElasticityEstimateView {
	return &ElasticityEstimateView{
		CodeText:    text.Truncate(item.Code, 64),
		Label:       item.Label,
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Summary:     item.Summary,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityEstimateViews(items []*ElasticityEstimate) []*ElasticityEstimateView {
	views := []*ElasticityEstimateView{}
	for _, item := range items {
		views = append(views, ToElasticityEstimateView(item))
	}
	return views
}

func SumElasticityEstimateView(view *ElasticityEstimateView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCeiling, nil
}

// ElasticityEstimateReport totals of elasticity estimates by label.
type ElasticityEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityEstimateReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityEstimateReport(title string, items []*ElasticityEstimate, clockValue clock.Clock) *ElasticityEstimateReport {
	groups := collections.GroupBy(items, func(entry *ElasticityEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ElasticityEstimate) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ElasticityEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeElasticityEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyElasticityEstimate names the band a elasticity estimate score falls in.
func ClassifyElasticityEstimate(score float64) string {
	if score < 85.7 {
		return "watch"
	}
	if score < 93.0 {
		return "ok"
	}
	return "high"
}
