package proposal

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

// SellerTierExceptionStatus where a seller tier exception is in its life cycle.
type SellerTierExceptionStatus string

const (
	SellerTierExceptionStatusOpen     SellerTierExceptionStatus = "open"
	SellerTierExceptionStatusInReview SellerTierExceptionStatus = "in_review"
	SellerTierExceptionStatusResolved SellerTierExceptionStatus = "resolved"
	SellerTierExceptionStatusReopened SellerTierExceptionStatus = "reopened"
	SellerTierExceptionStatusArchived SellerTierExceptionStatus = "archived"
)

// SellerTierException is the record of a seller tier exception and its current status.
type SellerTierException struct {
	Code     string
	Name     string
	Locale   string
	Label    string
	Notes    string
	Weight   float64
	Capacity int
	Status   SellerTierExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierException) IsTerminal() bool {
	switch s.Status {
	case SellerTierExceptionStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierException) CanMoveTo(next SellerTierExceptionStatus) bool {
	switch s.Status {
	case SellerTierExceptionStatusOpen:
		switch next {
		case SellerTierExceptionStatusReopened, SellerTierExceptionStatusArchived:
			return true
		}
		return false
	case SellerTierExceptionStatusInReview:
		switch next {
		case SellerTierExceptionStatusResolved, SellerTierExceptionStatusArchived:
			return true
		}
		return false
	case SellerTierExceptionStatusResolved:
		switch next {
		case SellerTierExceptionStatusArchived:
			return true
		}
		return false
	case SellerTierExceptionStatusReopened:
		return next == SellerTierExceptionStatusArchived
	}
	return false
}

func (s *SellerTierException) MoveTo(next SellerTierExceptionStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier exception %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierException) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SellerTierException) WeightedTotal() float64 {
	return math.Round((float64(s.Capacity)-s.Weight)*100) / 100
}

func (s *SellerTierException) Copy() *SellerTierException {
	return &SellerTierException{
		Code:     s.Code,
		Name:     s.Name,
		Locale:   s.Locale,
		Label:    s.Label,
		Notes:    s.Notes,
		Weight:   s.Weight,
		Capacity: s.Capacity,
		Status:   s.Status,
	}
}

func (s *SellerTierException) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSellerTierException starts a seller tier exception in status open.
func NewSellerTierException(code string, name string) *SellerTierException {
	return &SellerTierException{
		Code:     code,
		Name:     name,
		Locale:   "",
		Label:    "",
		Notes:    "",
		Weight:   0.0,
		Capacity: 0,
		Status:   SellerTierExceptionStatusOpen,
	}
}

// SellerTierExceptionStore keeps seller tier exceptions by code.
type SellerTierExceptionStore interface {
	Find(code string) (*SellerTierException, bool)
	Save(item *SellerTierException)
	Remove(code string) bool
	List() []*SellerTierException
}

// MemorySellerTierExceptionStore keeps records in memory, in the order they were first saved.
type MemorySellerTierExceptionStore struct {
	Items map[string]*SellerTierException
	Order []string
}

var _ SellerTierExceptionStore = (*MemorySellerTierExceptionStore)(nil)

func (m *MemorySellerTierExceptionStore) Find(code string) (*SellerTierException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierExceptionStore) Save(item *SellerTierException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierExceptionStore) Remove(code string) bool {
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

func (m *MemorySellerTierExceptionStore) List() []*SellerTierException {
	out := []*SellerTierException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierExceptionStore() SellerTierExceptionStore {
	return &MemorySellerTierExceptionStore{Items: map[string]*SellerTierException{}, Order: []string{}}
}

// CachedSellerTierExceptionStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierExceptionStore struct {
	Inner  SellerTierExceptionStore
	Cache  *cache.TTLCache[*SellerTierException]
	Hits   int
	Misses int
}

var _ SellerTierExceptionStore = (*CachedSellerTierExceptionStore)(nil)

func (c *CachedSellerTierExceptionStore) Find(code string) (*SellerTierException, bool) {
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

func (c *CachedSellerTierExceptionStore) Save(item *SellerTierException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierExceptionStore) List() []*SellerTierException {
	return c.Inner.List()
}

func NewCachedSellerTierExceptionStore(inner SellerTierExceptionStore, ttl int, clockValue clock.Clock) SellerTierExceptionStore {
	return &CachedSellerTierExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierExceptionQuery selects seller tier exceptions. Empty fields match all.
type SellerTierExceptionQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *SellerTierExceptionQuery) Matches(item *SellerTierException) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierExceptionQuery) Apply(items []*SellerTierException) []*SellerTierException {
	matched := collections.Filter(items, func(candidate *SellerTierException) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierExceptions(store SellerTierExceptionStore, query *SellerTierExceptionQuery) []*SellerTierException {
	return query.Apply(store.List())
}

// SellerTierExceptionFactor is one step of the seller tier exception calculation.
type SellerTierExceptionFactor interface {
	Describe() string
	Adjust(item *SellerTierException, value float64) float64
}

type CapSellerTierExceptionAdjuster struct {
	Cap float64
}

var _ SellerTierExceptionFactor = (*CapSellerTierExceptionAdjuster)(nil)

func (c *CapSellerTierExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierExceptionAdjuster) Adjust(item *SellerTierException, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingSellerTierExceptionAdjuster struct {
	Step float64
}

var _ SellerTierExceptionFactor = (*RoundingSellerTierExceptionAdjuster)(nil)

func (r *RoundingSellerTierExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierExceptionAdjuster) Adjust(item *SellerTierException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumSellerTierExceptionAdjuster struct {
	Minimum float64
}

var _ SellerTierExceptionFactor = (*MinimumSellerTierExceptionAdjuster)(nil)

func (m *MinimumSellerTierExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierExceptionAdjuster) Adjust(item *SellerTierException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSellerTierExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierExceptionFactor = (*TieredSellerTierExceptionAdjuster)(nil)

func (tstea *TieredSellerTierExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstea.Bounds))
}

func (tstea *TieredSellerTierExceptionAdjuster) Adjust(item *SellerTierException, value float64) float64 {
	for index := range len(tstea.Bounds) {
		if value <= tstea.Bounds[index] && index < len(tstea.Rates) {
			return value * tstea.Rates[index]
		}
	}
	return value
}

// SellerTierExceptionEngine runs the seller tier exception steps in order and keeps a trace of each.
type SellerTierExceptionEngine struct {
	Steps   []SellerTierExceptionFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierExceptionEngine) Price(item *SellerTierException) float64 {
	current := item.WeightedTotal()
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

func (s *SellerTierExceptionEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierExceptionEngine) EvaluateAll(items []*SellerTierException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSellerTierExceptionEngine() *SellerTierExceptionEngine {
	return &SellerTierExceptionEngine{
		Steps: []SellerTierExceptionFactor{
			&CapSellerTierExceptionAdjuster{Cap: 18417.0},
			&RoundingSellerTierExceptionAdjuster{Step: 0.05},
			&MinimumSellerTierExceptionAdjuster{Minimum: 28.5},
			&TieredSellerTierExceptionAdjuster{
				Bounds: []float64{189.0, 1263.0, 2878.0, 4560.0},
				Rates:  []float64{0.8, 0.83, 0.83, 0.92},
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 76782.5,
	}
}

// SellerTierExceptionView how screens and exports show a seller tier exception.
type SellerTierExceptionView struct {
	Code         string
	NameText     string
	Locale       string
	LabelText    string
	Notes        string
	WeightText   string
	CapacityText string
	StatusLabel  string
}

func ToSellerTierExceptionView(item *SellerTierException) *SellerTierExceptionView {
	return &SellerTierExceptionView{
		Code:         item.Code,
		NameText:     item.Name,
		Locale:       text.Truncate(item.Locale, 40),
		LabelText:    item.Label,
		Notes:        item.Notes,
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierExceptionViews(items []*SellerTierException) []*SellerTierExceptionView {
	views := []*SellerTierExceptionView{}
	for _, item := range items {
		views = append(views, ToSellerTierExceptionView(item))
	}
	return views
}

func SumSellerTierExceptionView(view *SellerTierExceptionView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedWeight + float64(parsedCapacity), nil
}

// SellerTierExceptionReport totals of seller tier exceptions by locale.
type SellerTierExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierExceptionReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildSellerTierExceptionReport(title string, items []*SellerTierException, clockValue clock.Clock) *SellerTierExceptionReport {
	groups := collections.GroupBy(items, func(entry *SellerTierException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SellerTierException) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &SellerTierExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SellerTierExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SellerTierExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifySellerTierException names the band a seller tier exception score falls in.
func ClassifySellerTierException(score float64) string {
	if score < 36.8 {
		return "critical"
	}
	if score < 76.0 {
		return "low"
	}
	if score < 93.7 {
		return "elevated"
	}
	return "watch"
}
