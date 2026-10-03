package rollup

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

// StylistPlanStatus where a stylist plan is in its life cycle.
type StylistPlanStatus string

const (
	StylistPlanStatusNew     StylistPlanStatus = "new"
	StylistPlanStatusQueued  StylistPlanStatus = "queued"
	StylistPlanStatusRunning StylistPlanStatus = "running"
	StylistPlanStatusDone    StylistPlanStatus = "done"
	StylistPlanStatusFailed  StylistPlanStatus = "failed"
)

// StylistPlan is a stylist plan as the stylist team keeps it.
type StylistPlan struct {
	Code     string
	Name     string
	Sequence int
	EndsAt   int
	Pinned   bool
	Status   StylistPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistPlan) IsTerminal() bool {
	switch s.Status {
	case StylistPlanStatusFailed:
		return true
	}
	return false
}

func (s *StylistPlan) CanMoveTo(next StylistPlanStatus) bool {
	switch s.Status {
	case StylistPlanStatusNew:
		switch next {
		case StylistPlanStatusRunning, StylistPlanStatusDone:
			return true
		}
		return false
	case StylistPlanStatusQueued:
		return next == StylistPlanStatusRunning
	case StylistPlanStatusRunning:
		return next == StylistPlanStatusDone
	case StylistPlanStatusDone:
		switch next {
		case StylistPlanStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *StylistPlan) MoveTo(next StylistPlanStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist plan %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *StylistPlan) Label() string {
	return fmt.Sprintf("%v %v", "stylist plan", s.Code)
}

func (s *StylistPlan) EffectiveTotal() float64 {
	return math.Round((float64(s.Sequence)+float64(s.EndsAt))*100) / 100
}

func (s *StylistPlan) Copy() *StylistPlan {
	return &StylistPlan{
		Code:     s.Code,
		Name:     s.Name,
		Sequence: s.Sequence,
		EndsAt:   s.EndsAt,
		Pinned:   s.Pinned,
		Status:   s.Status,
	}
}

func (s *StylistPlan) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStylistPlan starts a stylist plan in status new.
func NewStylistPlan(code string, name string) *StylistPlan {
	return &StylistPlan{
		Code:     code,
		Name:     name,
		Sequence: 0,
		EndsAt:   0,
		Pinned:   false,
		Status:   StylistPlanStatusNew,
	}
}

// StylistPlanStore keeps stylist plans by code.
type StylistPlanStore interface {
	Find(code string) (*StylistPlan, bool)
	Save(item *StylistPlan)
	Remove(code string) bool
	List() []*StylistPlan
}

// MemoryStylistPlanStore keeps records in memory, in the order they were first saved.
type MemoryStylistPlanStore struct {
	Items map[string]*StylistPlan
	Order []string
}

var _ StylistPlanStore = (*MemoryStylistPlanStore)(nil)

func (m *MemoryStylistPlanStore) Find(code string) (*StylistPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistPlanStore) Save(item *StylistPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistPlanStore) Remove(code string) bool {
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

func (m *MemoryStylistPlanStore) List() []*StylistPlan {
	out := []*StylistPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistPlanStore() StylistPlanStore {
	return &MemoryStylistPlanStore{Items: map[string]*StylistPlan{}, Order: []string{}}
}

// CachedStylistPlanStore serves reads from a short-lived cache in front of another store.
type CachedStylistPlanStore struct {
	Inner  StylistPlanStore
	Cache  *cache.TTLCache[*StylistPlan]
	Hits   int
	Misses int
}

var _ StylistPlanStore = (*CachedStylistPlanStore)(nil)

func (c *CachedStylistPlanStore) Find(code string) (*StylistPlan, bool) {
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

func (c *CachedStylistPlanStore) Save(item *StylistPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistPlanStore) List() []*StylistPlan {
	return c.Inner.List()
}

func NewCachedStylistPlanStore(inner StylistPlanStore, ttl int, clockValue clock.Clock) StylistPlanStore {
	return &CachedStylistPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistPlanQuery selects stylist plans. Empty fields match all.
type StylistPlanQuery struct {
	Name        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (s *StylistPlanQuery) Matches(item *StylistPlan) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Sequence < s.MinSequence {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistPlanQuery) Apply(items []*StylistPlan) []*StylistPlan {
	matched := collections.Filter(items, func(candidate *StylistPlan) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistPlans(store StylistPlanStore, query *StylistPlanQuery) []*StylistPlan {
	return query.Apply(store.List())
}

// StylistPlanFactor is one step of the stylist plan calculation.
type StylistPlanFactor interface {
	Describe() string
	Adjust(item *StylistPlan, value float64) float64
}

type StylistPlanSequenceOffsetAdjuster struct {
	Weight float64
}

var _ StylistPlanFactor = (*StylistPlanSequenceOffsetAdjuster)(nil)

func (s *StylistPlanSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", s.Weight)
}

func (s *StylistPlanSequenceOffsetAdjuster) Adjust(item *StylistPlan, value float64) float64 {
	return value + float64(item.Sequence)*s.Weight
}

type RoundingStylistPlanAdjuster struct {
	Step float64
}

var _ StylistPlanFactor = (*RoundingStylistPlanAdjuster)(nil)

func (r *RoundingStylistPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStylistPlanAdjuster) Adjust(item *StylistPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredStylistPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StylistPlanFactor = (*TieredStylistPlanAdjuster)(nil)

func (tspa *TieredStylistPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tspa.Bounds))
}

func (tspa *TieredStylistPlanAdjuster) Adjust(item *StylistPlan, value float64) float64 {
	for index := range len(tspa.Bounds) {
		if value <= tspa.Bounds[index] && index < len(tspa.Rates) {
			return value * tspa.Rates[index]
		}
	}
	return value
}

type CapStylistPlanAdjuster struct {
	Cap float64
}

var _ StylistPlanFactor = (*CapStylistPlanAdjuster)(nil)

func (c *CapStylistPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistPlanAdjuster) Adjust(item *StylistPlan, value float64) float64 {
	return min(value, c.Cap)
}

// StylistPlanEngine runs the stylist plan steps in order and keeps a trace of each.
type StylistPlanEngine struct {
	Steps   []StylistPlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistPlanEngine) Price(item *StylistPlan) float64 {
	current := item.EffectiveTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StylistPlanEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistPlanEngine) EvaluateAll(items []*StylistPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStylistPlanEngine() *StylistPlanEngine {
	return &StylistPlanEngine{
		Steps: []StylistPlanFactor{
			&StylistPlanSequenceOffsetAdjuster{Weight: 1.57},
			&RoundingStylistPlanAdjuster{Step: 1.0},
			&TieredStylistPlanAdjuster{Bounds: []float64{7248.0, 8620.0}, Rates: []float64{0.92, 1.05}},
			&CapStylistPlanAdjuster{Cap: 46486.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 28820.0,
	}
}

// StylistPlanView how screens and exports show a stylist plan.
type StylistPlanView struct {
	CodeText    string
	Name        string
	Sequence    string
	EndsAt      string
	Pinned      string
	StatusLabel string
}

func ToStylistPlanView(item *StylistPlan) *StylistPlanView {
	return &StylistPlanView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 64),
		Sequence:    strconv.Itoa(item.Sequence),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToStylistPlanViews(items []*StylistPlan) []*StylistPlanView {
	views := []*StylistPlanView{}
	for _, item := range items {
		views = append(views, ToStylistPlanView(item))
	}
	return views
}

func SumStylistPlanView(view *StylistPlanView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedSequence) + float64(parsedEndsAt), nil
}

// StylistPlanReport totals of stylist plans by name.
type StylistPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistPlanReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildStylistPlanReport(title string, items []*StylistPlan, clockValue clock.Clock) *StylistPlanReport {
	groups := collections.GroupBy(items, func(entry *StylistPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistPlan) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// StylistPlanBudgetFit counts how many amounts fit in a budget of 60325.0, in order.
func StylistPlanBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60325.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func StylistPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// NormalizeStylistPlanCode puts a stylist plan code in its canonical SP- form.
func NormalizeStylistPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SP-") {
		return clean
	}
	return fmt.Sprintf("SP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeStylistPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
