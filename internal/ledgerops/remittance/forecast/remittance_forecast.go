// Package forecast holds the remittance forecast records of ledgerops's remittance work, and the rules,
// stores, and calculations around them.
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

// RemittanceForecastStatus where a remittance forecast is in its life cycle.
type RemittanceForecastStatus string

const (
	RemittanceForecastStatusPlanned    RemittanceForecastStatus = "planned"
	RemittanceForecastStatusScheduled  RemittanceForecastStatus = "scheduled"
	RemittanceForecastStatusInProgress RemittanceForecastStatus = "in_progress"
	RemittanceForecastStatusCompleted  RemittanceForecastStatus = "completed"
	RemittanceForecastStatusCancelled  RemittanceForecastStatus = "cancelled"
)

// RemittanceForecast is the record of a remittance forecast and its current status.
type RemittanceForecast struct {
	Code       string
	Title      string
	Weight     float64
	Checksum   string
	Label      string
	Source     string
	Aisle      string
	ListPrice  float64
	Segment    string
	FloorValue float64
	Status     RemittanceForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceForecast) IsTerminal() bool {
	switch r.Status {
	case RemittanceForecastStatusCancelled:
		return true
	}
	return false
}

func (r *RemittanceForecast) CanMoveTo(next RemittanceForecastStatus) bool {
	switch r.Status {
	case RemittanceForecastStatusPlanned:
		switch next {
		case RemittanceForecastStatusScheduled:
			return true
		}
		return false
	case RemittanceForecastStatusScheduled:
		switch next {
		case RemittanceForecastStatusInProgress, RemittanceForecastStatusCancelled:
			return true
		}
		return false
	case RemittanceForecastStatusInProgress:
		switch next {
		case RemittanceForecastStatusCompleted, RemittanceForecastStatusCancelled:
			return true
		}
		return false
	case RemittanceForecastStatusCompleted:
		switch next {
		case RemittanceForecastStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceForecast) MoveTo(next RemittanceForecastStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance forecast %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceForecast) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Title)
}

func (r *RemittanceForecast) EffectiveExposure() float64 {
	return math.Round((r.FloorValue-r.Weight)*100) / 100
}

func (r *RemittanceForecast) Copy() *RemittanceForecast {
	return &RemittanceForecast{
		Code:       r.Code,
		Title:      r.Title,
		Weight:     r.Weight,
		Checksum:   r.Checksum,
		Label:      r.Label,
		Source:     r.Source,
		Aisle:      r.Aisle,
		ListPrice:  r.ListPrice,
		Segment:    r.Segment,
		FloorValue: r.FloorValue,
		Status:     r.Status,
	}
}

func (r *RemittanceForecast) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRemittanceForecast starts a remittance forecast in status planned.
func NewRemittanceForecast(code string, title string) *RemittanceForecast {
	return &RemittanceForecast{
		Code:       code,
		Title:      title,
		Weight:     0.0,
		Checksum:   "",
		Label:      "",
		Source:     "",
		Aisle:      "",
		ListPrice:  0.0,
		Segment:    "",
		FloorValue: 0.0,
		Status:     RemittanceForecastStatusPlanned,
	}
}

// RemittanceForecastRule is a rule a remittance forecast must pass. Check returns its problems, or none.
type RemittanceForecastRule interface {
	Check(item *RemittanceForecast) []string
}

type RemittanceForecastRequiredChecksumRule struct {
	Message string
}

var _ RemittanceForecastRule = (*RemittanceForecastRequiredChecksumRule)(nil)

func (r *RemittanceForecastRequiredChecksumRule) Check(item *RemittanceForecast) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceForecastCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceForecastRule = (*RemittanceForecastCodeLengthRule)(nil)

func (r *RemittanceForecastCodeLengthRule) Check(item *RemittanceForecast) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceForecastTitleLengthRule struct {
	MaxLength int
}

var _ RemittanceForecastRule = (*RemittanceForecastTitleLengthRule)(nil)

func (r *RemittanceForecastTitleLengthRule) Check(item *RemittanceForecast) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RemittanceForecastValidator runs every rule of a remittance forecast.
type RemittanceForecastValidator struct {
	Rules []RemittanceForecastRule
}

func (r *RemittanceForecastValidator) Validate(item *RemittanceForecast) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceForecastValidator) RequireValid(item *RemittanceForecast) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceForecastValidator) ValidateAll(items []*RemittanceForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceForecastValidator() *RemittanceForecastValidator {
	return &RemittanceForecastValidator{
		Rules: []RemittanceForecastRule{
			&RemittanceForecastRequiredChecksumRule{Message: "remittance forecast needs an entry"},
			&RemittanceForecastCodeLengthRule{MaxLength: 32},
			&RemittanceForecastTitleLengthRule{MaxLength: 3600},
		},
	}
}

// RemittanceForecastStore keeps remittance forecasts by code.
type RemittanceForecastStore interface {
	Find(code string) (*RemittanceForecast, bool)
	Save(item *RemittanceForecast)
	Remove(code string) bool
	List() []*RemittanceForecast
}

// MemoryRemittanceForecastStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceForecastStore struct {
	Items map[string]*RemittanceForecast
	Order []string
}

var _ RemittanceForecastStore = (*MemoryRemittanceForecastStore)(nil)

func (m *MemoryRemittanceForecastStore) Find(code string) (*RemittanceForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceForecastStore) Save(item *RemittanceForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceForecastStore) Remove(code string) bool {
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

func (m *MemoryRemittanceForecastStore) List() []*RemittanceForecast {
	out := []*RemittanceForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceForecastStore() RemittanceForecastStore {
	return &MemoryRemittanceForecastStore{Items: map[string]*RemittanceForecast{}, Order: []string{}}
}

// CachedRemittanceForecastStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceForecastStore struct {
	Inner  RemittanceForecastStore
	Cache  *cache.TTLCache[*RemittanceForecast]
	Hits   int
	Misses int
}

var _ RemittanceForecastStore = (*CachedRemittanceForecastStore)(nil)

func (c *CachedRemittanceForecastStore) Find(code string) (*RemittanceForecast, bool) {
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

func (c *CachedRemittanceForecastStore) Save(item *RemittanceForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceForecastStore) List() []*RemittanceForecast {
	return c.Inner.List()
}

func NewCachedRemittanceForecastStore(inner RemittanceForecastStore, ttl int, clockValue clock.Clock) RemittanceForecastStore {
	return &CachedRemittanceForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceForecast](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceForecastQuery selects remittance forecasts. Empty fields match all.
type RemittanceForecastQuery struct {
	Source       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (r *RemittanceForecastQuery) Matches(item *RemittanceForecast) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.ListPrice < r.MinListPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceForecastQuery) Apply(items []*RemittanceForecast) []*RemittanceForecast {
	matched := collections.Filter(items, func(candidate *RemittanceForecast) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceForecasts(store RemittanceForecastStore, query *RemittanceForecastQuery) []*RemittanceForecast {
	return query.Apply(store.List())
}

// RemittanceForecastAdjuster is one step of the remittance forecast calculation.
type RemittanceForecastAdjuster interface {
	Describe() string
	Adjust(item *RemittanceForecast, value float64) float64
}

type PercentRemittanceForecastAdjuster struct {
	Percent float64
}

var _ RemittanceForecastAdjuster = (*PercentRemittanceForecastAdjuster)(nil)

func (p *PercentRemittanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceForecastAdjuster) Adjust(item *RemittanceForecast, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapRemittanceForecastAdjuster struct {
	Cap float64
}

var _ RemittanceForecastAdjuster = (*CapRemittanceForecastAdjuster)(nil)

func (c *CapRemittanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceForecastAdjuster) Adjust(item *RemittanceForecast, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRemittanceForecastAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceForecastAdjuster = (*FlaggedRemittanceForecastAdjuster)(nil)

func (f *FlaggedRemittanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceForecastAdjuster) Adjust(item *RemittanceForecast, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumRemittanceForecastAdjuster struct {
	Minimum float64
}

var _ RemittanceForecastAdjuster = (*MinimumRemittanceForecastAdjuster)(nil)

func (m *MinimumRemittanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceForecastAdjuster) Adjust(item *RemittanceForecast, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceRemittanceForecastAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceForecastAdjuster = (*SourceRemittanceForecastAdjuster)(nil)

func (s *SourceRemittanceForecastAdjuster) Describe() string {
	return "by source"
}

func (s *SourceRemittanceForecastAdjuster) Adjust(item *RemittanceForecast, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRemittanceForecastAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceForecastAdjuster = (*TieredRemittanceForecastAdjuster)(nil)

func (trfa *TieredRemittanceForecastAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trfa.Bounds))
}

func (trfa *TieredRemittanceForecastAdjuster) Adjust(item *RemittanceForecast, value float64) float64 {
	for index := range len(trfa.Bounds) {
		if value <= trfa.Bounds[index] && index < len(trfa.Rates) {
			return value * trfa.Rates[index]
		}
	}
	return value
}

// RemittanceForecastEngine runs the remittance forecast steps in order and keeps a trace of each.
type RemittanceForecastEngine struct {
	Steps   []RemittanceForecastAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceForecastEngine) Price(item *RemittanceForecast) float64 {
	current := item.EffectiveExposure()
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

func (r *RemittanceForecastEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceForecastEngine) EvaluateAll(items []*RemittanceForecast) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRemittanceForecastEngine(flagsValue *flags.Registry) *RemittanceForecastEngine {
	return &RemittanceForecastEngine{
		Steps: []RemittanceForecastAdjuster{
			&PercentRemittanceForecastAdjuster{Percent: -11.4},
			&CapRemittanceForecastAdjuster{Cap: 43093.0},
			&FlaggedRemittanceForecastAdjuster{
				Flags:   flagsValue,
				Flag:    "remittance-forecast-global",
				Percent: -3.9,
			},
			&MinimumRemittanceForecastAdjuster{Minimum: 12.9},
			&SourceRemittanceForecastAdjuster{
				Factors: map[string]float64{"central": 1.31, "south": 0.81, "online": 0.88},
			},
			&TieredRemittanceForecastAdjuster{
				Bounds: []float64{129.0, 1085.0, 8667.0},
				Rates:  []float64{0.84, 0.9, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 17335.5,
	}
}

// RemittanceForecastView how screens and exports show a remittance forecast.
type RemittanceForecastView struct {
	CodeText    string
	TitleText   string
	Weight      string
	Checksum    string
	LabelText   string
	SourceText  string
	Aisle       string
	ListPrice   string
	SegmentText string
	FloorValue  string
	StatusLabel string
}

func ToRemittanceForecastView(item *RemittanceForecast) *RemittanceForecastView {
	return &RemittanceForecastView{
		CodeText:    item.Code,
		TitleText:   item.Title,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Checksum:    item.Checksum,
		LabelText:   item.Label,
		SourceText:  item.Source,
		Aisle:       item.Aisle,
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		SegmentText: text.Truncate(item.Segment, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceForecastViews(items []*RemittanceForecast) []*RemittanceForecastView {
	views := []*RemittanceForecastView{}
	for _, item := range items {
		views = append(views, ToRemittanceForecastView(item))
	}
	return views
}

func SumRemittanceForecastView(view *RemittanceForecastView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedWeight + parsedListPrice + parsedFloorValue, nil
}

// RemittanceForecastReport totals of remittance forecasts by source.
type RemittanceForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceForecastReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"source", "count", "total", "share"})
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

func BuildRemittanceForecastReport(title string, items []*RemittanceForecast, clockValue clock.Clock) *RemittanceForecastReport {
	groups := collections.GroupBy(items, func(entry *RemittanceForecast) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceForecast) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RemittanceForecastBudgetFit counts how many amounts fit in a budget of 11508.0, in order.
func RemittanceForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11508.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RemittanceForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
