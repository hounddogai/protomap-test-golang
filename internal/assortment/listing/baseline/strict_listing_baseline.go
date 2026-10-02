// Package baseline holds the strict listing baseline records of assortment's listing work, and the rules,
// stores, and calculations around them.
package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictListingBaselineStatus where a strict listing baseline is in its life cycle.
type StrictListingBaselineStatus string

const (
	StrictListingBaselineStatusRequested StrictListingBaselineStatus = "requested"
	StrictListingBaselineStatusGranted   StrictListingBaselineStatus = "granted"
	StrictListingBaselineStatusRevoked   StrictListingBaselineStatus = "revoked"
	StrictListingBaselineStatusExpired   StrictListingBaselineStatus = "expired"
)

// StrictListingBaseline is a strict listing baseline. Its code is unique within a tenant.
type StrictListingBaseline struct {
	Code       string
	Label      string
	Minimum    float64
	StartsAt   int
	BatchSize  int
	Name       string
	Attributes map[string]string
	TaxCode    string
	Revision   int
	Region     string
	Status     StrictListingBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictListingBaseline) IsTerminal() bool {
	switch s.Status {
	case StrictListingBaselineStatusExpired:
		return true
	}
	return false
}

func (s *StrictListingBaseline) CanMoveTo(next StrictListingBaselineStatus) bool {
	switch s.Status {
	case StrictListingBaselineStatusRequested:
		switch next {
		case StrictListingBaselineStatusGranted:
			return true
		}
		return false
	case StrictListingBaselineStatusGranted:
		return next == StrictListingBaselineStatusRevoked
	case StrictListingBaselineStatusRevoked:
		return next == StrictListingBaselineStatusExpired
	}
	return false
}

func (s *StrictListingBaseline) MoveTo(next StrictListingBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict listing baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *StrictListingBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict listing baseline", s.Code)
}

func (s *StrictListingBaseline) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StrictListingBaseline) AdjustedExposure() float64 {
	return math.Round(float64(s.Revision)*s.Minimum*100) / 100
}

func (s *StrictListingBaseline) Copy() *StrictListingBaseline {
	return &StrictListingBaseline{
		Code:       s.Code,
		Label:      s.Label,
		Minimum:    s.Minimum,
		StartsAt:   s.StartsAt,
		BatchSize:  s.BatchSize,
		Name:       s.Name,
		Attributes: s.Attributes,
		TaxCode:    s.TaxCode,
		Revision:   s.Revision,
		Region:     s.Region,
		Status:     s.Status,
	}
}

func (s *StrictListingBaseline) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewStrictListingBaseline starts a strict listing baseline in status requested.
func NewStrictListingBaseline(code string, label string) *StrictListingBaseline {
	return &StrictListingBaseline{
		Code:       code,
		Label:      label,
		Minimum:    0.0,
		StartsAt:   0,
		BatchSize:  0,
		Name:       "",
		Attributes: map[string]string{},
		TaxCode:    "",
		Revision:   0,
		Region:     "",
		Status:     StrictListingBaselineStatusRequested,
	}
}

// StrictListingBaselineStore keeps strict listing baselines by code.
type StrictListingBaselineStore interface {
	Find(code string) (*StrictListingBaseline, bool)
	Save(item *StrictListingBaseline)
	Remove(code string) bool
	List() []*StrictListingBaseline
}

// MemoryStrictListingBaselineStore keeps records in memory, in the order they were first saved.
type MemoryStrictListingBaselineStore struct {
	Items map[string]*StrictListingBaseline
	Order []string
}

var _ StrictListingBaselineStore = (*MemoryStrictListingBaselineStore)(nil)

func (m *MemoryStrictListingBaselineStore) Find(code string) (*StrictListingBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictListingBaselineStore) Save(item *StrictListingBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictListingBaselineStore) Remove(code string) bool {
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

func (m *MemoryStrictListingBaselineStore) List() []*StrictListingBaseline {
	out := []*StrictListingBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictListingBaselineStore() StrictListingBaselineStore {
	return &MemoryStrictListingBaselineStore{Items: map[string]*StrictListingBaseline{}, Order: []string{}}
}

// CachedStrictListingBaselineStore serves reads from a short-lived cache in front of another store.
type CachedStrictListingBaselineStore struct {
	Inner  StrictListingBaselineStore
	Cache  *cache.TTLCache[*StrictListingBaseline]
	Hits   int
	Misses int
}

var _ StrictListingBaselineStore = (*CachedStrictListingBaselineStore)(nil)

func (c *CachedStrictListingBaselineStore) Find(code string) (*StrictListingBaseline, bool) {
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

func (c *CachedStrictListingBaselineStore) Save(item *StrictListingBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictListingBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictListingBaselineStore) List() []*StrictListingBaseline {
	return c.Inner.List()
}

func NewCachedStrictListingBaselineStore(inner StrictListingBaselineStore, ttl int, clockValue clock.Clock) StrictListingBaselineStore {
	return &CachedStrictListingBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictListingBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictListingBaselineQuery selects strict listing baselines. Empty fields match all.
type StrictListingBaselineQuery struct {
	Region       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *StrictListingBaselineQuery) Matches(item *StrictListingBaseline) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictListingBaselineQuery) Apply(items []*StrictListingBaseline) []*StrictListingBaseline {
	matched := collections.Filter(items, func(candidate *StrictListingBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictListingBaselines(store StrictListingBaselineStore, query *StrictListingBaselineQuery) []*StrictListingBaseline {
	return query.Apply(store.List())
}

// StrictListingBaselineFactor is one step of the strict listing baseline calculation.
type StrictListingBaselineFactor interface {
	Describe() string
	Adjust(item *StrictListingBaseline, value float64) float64
}

type MinimumStrictListingBaselineAdjuster struct {
	Minimum float64
}

var _ StrictListingBaselineFactor = (*MinimumStrictListingBaselineAdjuster)(nil)

func (m *MinimumStrictListingBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictListingBaselineAdjuster) Adjust(item *StrictListingBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionStrictListingBaselineAdjuster struct {
	Factors map[string]float64
}

var _ StrictListingBaselineFactor = (*RegionStrictListingBaselineAdjuster)(nil)

func (r *RegionStrictListingBaselineAdjuster) Describe() string {
	return "by region"
}

func (r *RegionStrictListingBaselineAdjuster) Adjust(item *StrictListingBaseline, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStrictListingBaselineAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictListingBaselineFactor = (*FlaggedStrictListingBaselineAdjuster)(nil)

func (f *FlaggedStrictListingBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictListingBaselineAdjuster) Adjust(item *StrictListingBaseline, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StrictListingBaselineEngine runs the strict listing baseline steps in order and keeps a trace of each.
type StrictListingBaselineEngine struct {
	Steps   []StrictListingBaselineFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictListingBaselineEngine) Run(item *StrictListingBaseline) float64 {
	current := item.AdjustedExposure()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StrictListingBaselineEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictListingBaselineEngine) EvaluateAll(items []*StrictListingBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultStrictListingBaselineEngine(flagsValue *flags.Registry) *StrictListingBaselineEngine {
	return &StrictListingBaselineEngine{
		Steps: []StrictListingBaselineFactor{
			&MinimumStrictListingBaselineAdjuster{Minimum: 19.4},
			&RegionStrictListingBaselineAdjuster{Factors: map[string]float64{"south": 1.24, "west": 1.34}},
			&FlaggedStrictListingBaselineAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-listing-baseline-lenient",
				Percent: 5.0,
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 21708.5,
	}
}

// StrictListingBaselineView how screens and exports show a strict listing baseline.
type StrictListingBaselineView struct {
	Code         string
	LabelText    string
	Minimum      string
	StartsAtText string
	BatchSize    string
	NameText     string
	TaxCode      string
	RevisionText string
	Region       string
	StatusLabel  string
}

func ToStrictListingBaselineView(item *StrictListingBaseline) *StrictListingBaselineView {
	return &StrictListingBaselineView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 80),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StartsAtText: strconv.Itoa(item.StartsAt),
		BatchSize:    strconv.Itoa(item.BatchSize),
		NameText:     item.Name,
		TaxCode:      text.Truncate(item.TaxCode, 40),
		RevisionText: strconv.Itoa(item.Revision),
		Region:       item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictListingBaselineViews(items []*StrictListingBaseline) []*StrictListingBaselineView {
	views := []*StrictListingBaselineView{}
	for _, item := range items {
		views = append(views, ToStrictListingBaselineView(item))
	}
	return views
}

func SumStrictListingBaselineView(view *StrictListingBaselineView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedMinimum + float64(parsedStartsAt) + float64(parsedBatchSize), nil
}

// StrictListingBaselineReport totals of strict listing baselines by region.
type StrictListingBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictListingBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictListingBaselineReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictListingBaselineReport(title string, items []*StrictListingBaseline, clockValue clock.Clock) *StrictListingBaselineReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &StrictListingBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictListingBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ProbeStrictListingBaseline runs the default retry policy against a probe that succeeds late.
func ProbeStrictListingBaseline() int {
	policy := retry.DefaultPolicy("strict-listing-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeStrictListingBaselineCode puts a strict listing baseline code in its canonical SLB- form.
func NormalizeStrictListingBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SLB-") {
		return clean
	}
	return fmt.Sprintf("SLB-%v", strings.ReplaceAll(clean, " ", "-"))
}
