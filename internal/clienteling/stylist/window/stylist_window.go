// Package window holds the stylist window records of clienteling's stylist work, and the rules, stores, and
// calculations around them.
package window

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

// StylistWindowStatus where a stylist window is in its life cycle.
type StylistWindowStatus string

const (
	StylistWindowStatusPlanned    StylistWindowStatus = "planned"
	StylistWindowStatusScheduled  StylistWindowStatus = "scheduled"
	StylistWindowStatusInProgress StylistWindowStatus = "in_progress"
	StylistWindowStatusCompleted  StylistWindowStatus = "completed"
	StylistWindowStatusCancelled  StylistWindowStatus = "cancelled"
)

// StylistWindow is the record of a stylist window and its current status.
type StylistWindow struct {
	Code       string
	Name       string
	Visible    bool
	Title      string
	Limit      int
	Category   string
	Label      string
	Attributes map[string]string
	Revision   int
	Threshold  float64
	Status     StylistWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistWindow) IsTerminal() bool {
	switch s.Status {
	case StylistWindowStatusCancelled:
		return true
	}
	return false
}

func (s *StylistWindow) CanMoveTo(next StylistWindowStatus) bool {
	switch s.Status {
	case StylistWindowStatusPlanned:
		switch next {
		case StylistWindowStatusCompleted, StylistWindowStatusCancelled:
			return true
		}
		return false
	case StylistWindowStatusScheduled:
		return next == StylistWindowStatusInProgress
	case StylistWindowStatusInProgress:
		switch next {
		case StylistWindowStatusCompleted, StylistWindowStatusCancelled:
			return true
		}
		return false
	case StylistWindowStatusCompleted:
		return next == StylistWindowStatusCancelled
	}
	return false
}

func (s *StylistWindow) MoveTo(next StylistWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *StylistWindow) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "stylist window", s.Code)
}

func (s *StylistWindow) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistWindow) WeightedTotal() float64 {
	return math.Round((s.Threshold+float64(s.Revision))*100) / 100
}

func (s *StylistWindow) Copy() *StylistWindow {
	return &StylistWindow{
		Code:       s.Code,
		Name:       s.Name,
		Visible:    s.Visible,
		Title:      s.Title,
		Limit:      s.Limit,
		Category:   s.Category,
		Label:      s.Label,
		Attributes: s.Attributes,
		Revision:   s.Revision,
		Threshold:  s.Threshold,
		Status:     s.Status,
	}
}

func (s *StylistWindow) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStylistWindow starts a stylist window in status planned.
func NewStylistWindow(code string, name string) *StylistWindow {
	return &StylistWindow{
		Code:       code,
		Name:       name,
		Visible:    false,
		Title:      "",
		Limit:      0,
		Category:   "",
		Label:      "",
		Attributes: map[string]string{},
		Revision:   0,
		Threshold:  0.0,
		Status:     StylistWindowStatusPlanned,
	}
}

// StylistWindowStore keeps stylist windows by code.
type StylistWindowStore interface {
	Find(code string) (*StylistWindow, bool)
	Save(item *StylistWindow)
	Remove(code string) bool
	List() []*StylistWindow
}

// MemoryStylistWindowStore keeps records in memory, in the order they were first saved.
type MemoryStylistWindowStore struct {
	Items map[string]*StylistWindow
	Order []string
}

var _ StylistWindowStore = (*MemoryStylistWindowStore)(nil)

func (m *MemoryStylistWindowStore) Find(code string) (*StylistWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistWindowStore) Save(item *StylistWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistWindowStore) Remove(code string) bool {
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

func (m *MemoryStylistWindowStore) List() []*StylistWindow {
	out := []*StylistWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistWindowStore() StylistWindowStore {
	return &MemoryStylistWindowStore{Items: map[string]*StylistWindow{}, Order: []string{}}
}

// CachedStylistWindowStore serves reads from a short-lived cache in front of another store.
type CachedStylistWindowStore struct {
	Inner  StylistWindowStore
	Cache  *cache.TTLCache[*StylistWindow]
	Hits   int
	Misses int
}

var _ StylistWindowStore = (*CachedStylistWindowStore)(nil)

func (c *CachedStylistWindowStore) Find(code string) (*StylistWindow, bool) {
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

func (c *CachedStylistWindowStore) Save(item *StylistWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistWindowStore) List() []*StylistWindow {
	return c.Inner.List()
}

func NewCachedStylistWindowStore(inner StylistWindowStore, ttl int, clockValue clock.Clock) StylistWindowStore {
	return &CachedStylistWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistWindowQuery selects stylist windows. Empty fields match all.
type StylistWindowQuery struct {
	Category     string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *StylistWindowQuery) Matches(item *StylistWindow) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistWindowQuery) Apply(items []*StylistWindow) []*StylistWindow {
	matched := collections.Filter(items, func(candidate *StylistWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistWindows(store StylistWindowStore, query *StylistWindowQuery) []*StylistWindow {
	return query.Apply(store.List())
}

// StylistWindowAdjuster is one step of the stylist window calculation.
type StylistWindowAdjuster interface {
	Describe() string
	Adjust(item *StylistWindow, value float64) float64
}

type StylistWindowRevisionOffsetAdjuster struct {
	Weight float64
}

var _ StylistWindowAdjuster = (*StylistWindowRevisionOffsetAdjuster)(nil)

func (s *StylistWindowRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", s.Weight)
}

func (s *StylistWindowRevisionOffsetAdjuster) Adjust(item *StylistWindow, value float64) float64 {
	return value + float64(item.Revision)*s.Weight
}

type PercentStylistWindowAdjuster struct {
	Percent float64
}

var _ StylistWindowAdjuster = (*PercentStylistWindowAdjuster)(nil)

func (p *PercentStylistWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistWindowAdjuster) Adjust(item *StylistWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedStylistWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistWindowAdjuster = (*FlaggedStylistWindowAdjuster)(nil)

func (f *FlaggedStylistWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistWindowAdjuster) Adjust(item *StylistWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryStylistWindowAdjuster struct {
	Factors map[string]float64
}

var _ StylistWindowAdjuster = (*CategoryStylistWindowAdjuster)(nil)

func (c *CategoryStylistWindowAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryStylistWindowAdjuster) Adjust(item *StylistWindow, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// StylistWindowEngine runs the stylist window steps in order and keeps a trace of each.
type StylistWindowEngine struct {
	Steps   []StylistWindowAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistWindowEngine) Compute(item *StylistWindow) float64 {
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

func (s *StylistWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistWindowEngine) EvaluateAll(items []*StylistWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStylistWindowEngine(flagsValue *flags.Registry) *StylistWindowEngine {
	return &StylistWindowEngine{
		Steps: []StylistWindowAdjuster{
			&StylistWindowRevisionOffsetAdjuster{Weight: 0.79},
			&PercentStylistWindowAdjuster{Percent: -1.6},
			&FlaggedStylistWindowAdjuster{Flags: flagsValue, Flag: "stylist-window-adaptive", Percent: -0.6},
			&CategoryStylistWindowAdjuster{Factors: map[string]float64{"central": 1.26, "west": 0.97}},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 65547.4,
	}
}

// StylistWindowView how screens and exports show a stylist window.
type StylistWindowView struct {
	Code         string
	NameText     string
	Visible      string
	TitleText    string
	Limit        string
	CategoryText string
	LabelText    string
	RevisionText string
	Threshold    string
	StatusLabel  string
}

func ToStylistWindowView(item *StylistWindow) *StylistWindowView {
	return &StylistWindowView{
		Code:         item.Code,
		NameText:     item.Name,
		Visible:      fmt.Sprintf("%v", item.Visible),
		TitleText:    item.Title,
		Limit:        strconv.Itoa(item.Limit),
		CategoryText: item.Category,
		LabelText:    item.Label,
		RevisionText: strconv.Itoa(item.Revision),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistWindowViews(items []*StylistWindow) []*StylistWindowView {
	views := []*StylistWindowView{}
	for _, item := range items {
		views = append(views, ToStylistWindowView(item))
	}
	return views
}

func SumStylistWindowView(view *StylistWindowView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedLimit) + float64(parsedRevision) + parsedThreshold, nil
}

// StylistWindowReport totals of stylist windows by category.
type StylistWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistWindowReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildStylistWindowReport(title string, items []*StylistWindow, clockValue clock.Clock) *StylistWindowReport {
	groups := collections.GroupBy(items, func(entry *StylistWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StylistWindow) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &StylistWindowReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func StylistWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func StylistWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeStylistWindow runs the default retry policy against a probe that succeeds late.
func ProbeStylistWindow() int {
	policy := retry.DefaultPolicy("stylist-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyStylistWindow names the band a stylist window score falls in.
func ClassifyStylistWindow(score float64) string {
	if score < 58.7 {
		return "high"
	}
	if score < 80.7 {
		return "ok"
	}
	if score < 97.2 {
		return "medium"
	}
	return "minimal"
}
