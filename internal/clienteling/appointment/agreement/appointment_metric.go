package agreement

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

// AppointmentMetricStatus where a appointment metric is in its life cycle.
type AppointmentMetricStatus string

const (
	AppointmentMetricStatusPlanned    AppointmentMetricStatus = "planned"
	AppointmentMetricStatusScheduled  AppointmentMetricStatus = "scheduled"
	AppointmentMetricStatusInProgress AppointmentMetricStatus = "in_progress"
	AppointmentMetricStatusCompleted  AppointmentMetricStatus = "completed"
	AppointmentMetricStatusCancelled  AppointmentMetricStatus = "cancelled"
)

// AppointmentMetric is one appointment metric, with what the planners need to act on it.
type AppointmentMetric struct {
	Code      string
	Name      string
	Maximum   float64
	PromoCode string
	Threshold float64
	Status    AppointmentMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentMetric) IsTerminal() bool {
	switch a.Status {
	case AppointmentMetricStatusCancelled:
		return true
	}
	return false
}

func (a *AppointmentMetric) CanMoveTo(next AppointmentMetricStatus) bool {
	switch a.Status {
	case AppointmentMetricStatusPlanned:
		switch next {
		case AppointmentMetricStatusCancelled:
			return true
		}
		return false
	case AppointmentMetricStatusScheduled:
		return next == AppointmentMetricStatusCompleted || next == AppointmentMetricStatusCancelled
	case AppointmentMetricStatusInProgress:
		return next == AppointmentMetricStatusCancelled
	case AppointmentMetricStatusCompleted:
		switch next {
		case AppointmentMetricStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentMetric) MoveTo(next AppointmentMetricStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment metric %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentMetric) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AppointmentMetric) ProjectedValue() float64 {
	return math.Round((a.Maximum-a.Threshold)*100) / 100
}

func (a *AppointmentMetric) Copy() *AppointmentMetric {
	return &AppointmentMetric{
		Code:      a.Code,
		Name:      a.Name,
		Maximum:   a.Maximum,
		PromoCode: a.PromoCode,
		Threshold: a.Threshold,
		Status:    a.Status,
	}
}

func (a *AppointmentMetric) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAppointmentMetric starts a appointment metric in status planned.
func NewAppointmentMetric(code string, name string) *AppointmentMetric {
	return &AppointmentMetric{
		Code:      code,
		Name:      name,
		Maximum:   0.0,
		PromoCode: "",
		Threshold: 0.0,
		Status:    AppointmentMetricStatusPlanned,
	}
}

// AppointmentMetricStore keeps appointment metrics by code.
type AppointmentMetricStore interface {
	Find(code string) (*AppointmentMetric, bool)
	Save(item *AppointmentMetric)
	Remove(code string) bool
	List() []*AppointmentMetric
}

// MemoryAppointmentMetricStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentMetricStore struct {
	Items map[string]*AppointmentMetric
	Order []string
}

var _ AppointmentMetricStore = (*MemoryAppointmentMetricStore)(nil)

func (m *MemoryAppointmentMetricStore) Find(code string) (*AppointmentMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentMetricStore) Save(item *AppointmentMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentMetricStore) Remove(code string) bool {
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

func (m *MemoryAppointmentMetricStore) List() []*AppointmentMetric {
	out := []*AppointmentMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentMetricStore() AppointmentMetricStore {
	return &MemoryAppointmentMetricStore{Items: map[string]*AppointmentMetric{}, Order: []string{}}
}

// CachedAppointmentMetricStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentMetricStore struct {
	Inner  AppointmentMetricStore
	Cache  *cache.TTLCache[*AppointmentMetric]
	Hits   int
	Misses int
}

var _ AppointmentMetricStore = (*CachedAppointmentMetricStore)(nil)

func (c *CachedAppointmentMetricStore) Find(code string) (*AppointmentMetric, bool) {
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

func (c *CachedAppointmentMetricStore) Save(item *AppointmentMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentMetricStore) List() []*AppointmentMetric {
	return c.Inner.List()
}

func NewCachedAppointmentMetricStore(inner AppointmentMetricStore, ttl int, clockValue clock.Clock) AppointmentMetricStore {
	return &CachedAppointmentMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentMetricQuery selects appointment metrics. Empty fields match all.
type AppointmentMetricQuery struct {
	Name       string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (a *AppointmentMetricQuery) Matches(item *AppointmentMetric) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Maximum < a.MinMaximum {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentMetricQuery) Apply(items []*AppointmentMetric) []*AppointmentMetric {
	matched := collections.Filter(items, func(candidate *AppointmentMetric) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentMetrics(store AppointmentMetricStore, query *AppointmentMetricQuery) []*AppointmentMetric {
	return query.Apply(store.List())
}

// AppointmentMetricAdjuster is one step of the appointment metric calculation.
type AppointmentMetricAdjuster interface {
	Describe() string
	Adjust(item *AppointmentMetric, value float64) float64
}

type PercentAppointmentMetricAdjuster struct {
	Percent float64
}

var _ AppointmentMetricAdjuster = (*PercentAppointmentMetricAdjuster)(nil)

func (p *PercentAppointmentMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentMetricAdjuster) Adjust(item *AppointmentMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedAppointmentMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentMetricAdjuster = (*FlaggedAppointmentMetricAdjuster)(nil)

func (f *FlaggedAppointmentMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentMetricAdjuster) Adjust(item *AppointmentMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type AppointmentMetricMaximumOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentMetricAdjuster = (*AppointmentMetricMaximumOffsetAdjuster)(nil)

func (a *AppointmentMetricMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", a.Weight)
}

func (a *AppointmentMetricMaximumOffsetAdjuster) Adjust(item *AppointmentMetric, value float64) float64 {
	return value + item.Maximum*a.Weight
}

type CapAppointmentMetricAdjuster struct {
	Cap float64
}

var _ AppointmentMetricAdjuster = (*CapAppointmentMetricAdjuster)(nil)

func (c *CapAppointmentMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentMetricAdjuster) Adjust(item *AppointmentMetric, value float64) float64 {
	return min(value, c.Cap)
}

// AppointmentMetricEngine runs the appointment metric steps in order and keeps a trace of each.
type AppointmentMetricEngine struct {
	Steps   []AppointmentMetricAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentMetricEngine) Price(item *AppointmentMetric) float64 {
	current := item.ProjectedValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AppointmentMetricEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentMetricEngine) EvaluateAll(items []*AppointmentMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentMetricEngine(flagsValue *flags.Registry) *AppointmentMetricEngine {
	return &AppointmentMetricEngine{
		Steps: []AppointmentMetricAdjuster{
			&PercentAppointmentMetricAdjuster{Percent: 21.8},
			&FlaggedAppointmentMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "appointment-metric-lenient",
				Percent: -3.1,
			},
			&AppointmentMetricMaximumOffsetAdjuster{Weight: 0.92},
			&CapAppointmentMetricAdjuster{Cap: 34482.0},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 62357.0,
	}
}

// AppointmentMetricView how screens and exports show a appointment metric.
type AppointmentMetricView struct {
	Code          string
	NameText      string
	Maximum       string
	PromoCodeText string
	Threshold     string
	StatusLabel   string
}

func ToAppointmentMetricView(item *AppointmentMetric) *AppointmentMetricView {
	return &AppointmentMetricView{
		Code:          text.Truncate(item.Code, 64),
		NameText:      item.Name,
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		PromoCodeText: item.PromoCode,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentMetricViews(items []*AppointmentMetric) []*AppointmentMetricView {
	views := []*AppointmentMetricView{}
	for _, item := range items {
		views = append(views, ToAppointmentMetricView(item))
	}
	return views
}

func SumAppointmentMetricView(view *AppointmentMetricView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedMaximum + parsedThreshold, nil
}

// AppointmentMetricReport totals of appointment metrics by name.
type AppointmentMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentMetricReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentMetricReport(title string, items []*AppointmentMetric, clockValue clock.Clock) *AppointmentMetricReport {
	groups := collections.GroupBy(items, func(entry *AppointmentMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentMetric) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentMetricReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func AppointmentMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAppointmentMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
