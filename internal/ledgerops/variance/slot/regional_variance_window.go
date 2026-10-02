package slot

import (
	"fmt"
	"maps"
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

// RegionalVarianceWindowStatus where a regional variance window is in its life cycle.
type RegionalVarianceWindowStatus string

const (
	RegionalVarianceWindowStatusPlanned    RegionalVarianceWindowStatus = "planned"
	RegionalVarianceWindowStatusScheduled  RegionalVarianceWindowStatus = "scheduled"
	RegionalVarianceWindowStatusInProgress RegionalVarianceWindowStatus = "in_progress"
	RegionalVarianceWindowStatusCompleted  RegionalVarianceWindowStatus = "completed"
	RegionalVarianceWindowStatusCancelled  RegionalVarianceWindowStatus = "cancelled"
)

// RegionalVarianceWindow is one regional variance window, with what the planners need to act on it.
type RegionalVarianceWindow struct {
	Code       string
	Label      string
	Rate       float64
	Summary    string
	Notes      string
	Archived   bool
	TaxCode    string
	Country    string
	Attributes map[string]string
	Status     RegionalVarianceWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalVarianceWindow) IsTerminal() bool {
	switch r.Status {
	case RegionalVarianceWindowStatusCancelled:
		return true
	}
	return false
}

func (r *RegionalVarianceWindow) CanMoveTo(next RegionalVarianceWindowStatus) bool {
	switch r.Status {
	case RegionalVarianceWindowStatusPlanned:
		return next == RegionalVarianceWindowStatusInProgress || next == RegionalVarianceWindowStatusCompleted
	case RegionalVarianceWindowStatusScheduled:
		switch next {
		case RegionalVarianceWindowStatusInProgress:
			return true
		}
		return false
	case RegionalVarianceWindowStatusInProgress:
		switch next {
		case RegionalVarianceWindowStatusCompleted:
			return true
		}
		return false
	case RegionalVarianceWindowStatusCompleted:
		switch next {
		case RegionalVarianceWindowStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalVarianceWindow) MoveTo(next RegionalVarianceWindowStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional variance window %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalVarianceWindow) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RegionalVarianceWindow) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RegionalVarianceWindow) MeasuredValue() float64 {
	return r.Rate
}

func (r *RegionalVarianceWindow) Copy() *RegionalVarianceWindow {
	return &RegionalVarianceWindow{
		Code:       r.Code,
		Label:      r.Label,
		Rate:       r.Rate,
		Summary:    r.Summary,
		Notes:      r.Notes,
		Archived:   r.Archived,
		TaxCode:    r.TaxCode,
		Country:    r.Country,
		Attributes: r.Attributes,
		Status:     r.Status,
	}
}

func (r *RegionalVarianceWindow) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRegionalVarianceWindow starts a regional variance window in status planned.
func NewRegionalVarianceWindow(code string, label string) *RegionalVarianceWindow {
	return &RegionalVarianceWindow{
		Code:       code,
		Label:      label,
		Rate:       0.0,
		Summary:    "",
		Notes:      "",
		Archived:   false,
		TaxCode:    "",
		Country:    "",
		Attributes: map[string]string{},
		Status:     RegionalVarianceWindowStatusPlanned,
	}
}

// RegionalVarianceWindowStore keeps regional variance windows by code.
type RegionalVarianceWindowStore interface {
	Find(code string) (*RegionalVarianceWindow, bool)
	Save(item *RegionalVarianceWindow)
	Remove(code string) bool
	List() []*RegionalVarianceWindow
}

// MemoryRegionalVarianceWindowStore keeps records in memory, in the order they were first saved.
type MemoryRegionalVarianceWindowStore struct {
	Items map[string]*RegionalVarianceWindow
	Order []string
}

var _ RegionalVarianceWindowStore = (*MemoryRegionalVarianceWindowStore)(nil)

func (m *MemoryRegionalVarianceWindowStore) Find(code string) (*RegionalVarianceWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalVarianceWindowStore) Save(item *RegionalVarianceWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalVarianceWindowStore) Remove(code string) bool {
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

func (m *MemoryRegionalVarianceWindowStore) List() []*RegionalVarianceWindow {
	out := []*RegionalVarianceWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalVarianceWindowStore() RegionalVarianceWindowStore {
	return &MemoryRegionalVarianceWindowStore{Items: map[string]*RegionalVarianceWindow{}, Order: []string{}}
}

// CachedRegionalVarianceWindowStore serves reads from a short-lived cache in front of another store.
type CachedRegionalVarianceWindowStore struct {
	Inner  RegionalVarianceWindowStore
	Cache  *cache.TTLCache[*RegionalVarianceWindow]
	Hits   int
	Misses int
}

var _ RegionalVarianceWindowStore = (*CachedRegionalVarianceWindowStore)(nil)

func (c *CachedRegionalVarianceWindowStore) Find(code string) (*RegionalVarianceWindow, bool) {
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

func (c *CachedRegionalVarianceWindowStore) Save(item *RegionalVarianceWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalVarianceWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalVarianceWindowStore) List() []*RegionalVarianceWindow {
	return c.Inner.List()
}

func NewCachedRegionalVarianceWindowStore(inner RegionalVarianceWindowStore, ttl int, clockValue clock.Clock) RegionalVarianceWindowStore {
	return &CachedRegionalVarianceWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalVarianceWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalVarianceWindowQuery selects regional variance windows. Empty fields match all.
type RegionalVarianceWindowQuery struct {
	Country  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *RegionalVarianceWindowQuery) Matches(item *RegionalVarianceWindow) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Rate < r.MinRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalVarianceWindowQuery) Apply(items []*RegionalVarianceWindow) []*RegionalVarianceWindow {
	matched := collections.Filter(items, func(candidate *RegionalVarianceWindow) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalVarianceWindows(store RegionalVarianceWindowStore, query *RegionalVarianceWindowQuery) []*RegionalVarianceWindow {
	return query.Apply(store.List())
}

// RegionalVarianceWindowFactor is one step of the regional variance window calculation.
type RegionalVarianceWindowFactor interface {
	Describe() string
	Adjust(item *RegionalVarianceWindow, value float64) float64
}

type CountryRegionalVarianceWindowAdjuster struct {
	Factors map[string]float64
}

var _ RegionalVarianceWindowFactor = (*CountryRegionalVarianceWindowAdjuster)(nil)

func (c *CountryRegionalVarianceWindowAdjuster) Describe() string {
	return "by country"
}

func (c *CountryRegionalVarianceWindowAdjuster) Adjust(item *RegionalVarianceWindow, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRegionalVarianceWindowAdjuster struct {
	Cap float64
}

var _ RegionalVarianceWindowFactor = (*CapRegionalVarianceWindowAdjuster)(nil)

func (c *CapRegionalVarianceWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalVarianceWindowAdjuster) Adjust(item *RegionalVarianceWindow, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRegionalVarianceWindowAdjuster struct {
	Percent float64
}

var _ RegionalVarianceWindowFactor = (*PercentRegionalVarianceWindowAdjuster)(nil)

func (p *PercentRegionalVarianceWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalVarianceWindowAdjuster) Adjust(item *RegionalVarianceWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// RegionalVarianceWindowEngine runs the regional variance window steps in order and keeps a trace of each.
type RegionalVarianceWindowEngine struct {
	Steps   []RegionalVarianceWindowFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalVarianceWindowEngine) Run(item *RegionalVarianceWindow) float64 {
	current := item.MeasuredValue()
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

func (r *RegionalVarianceWindowEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalVarianceWindowEngine) EvaluateAll(items []*RegionalVarianceWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalVarianceWindowEngine() *RegionalVarianceWindowEngine {
	return &RegionalVarianceWindowEngine{
		Steps: []RegionalVarianceWindowFactor{
			&CountryRegionalVarianceWindowAdjuster{
				Factors: map[string]float64{"central": 0.89, "west": 1.0, "retail": 0.76},
			},
			&CapRegionalVarianceWindowAdjuster{Cap: 22798.0},
			&PercentRegionalVarianceWindowAdjuster{Percent: 1.5},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 13084.0,
	}
}

// RegionalVarianceWindowView how screens and exports show a regional variance window.
type RegionalVarianceWindowView struct {
	CodeText    string
	Label       string
	Rate        string
	SummaryText string
	Notes       string
	Archived    string
	TaxCode     string
	Country     string
	StatusLabel string
}

func ToRegionalVarianceWindowView(item *RegionalVarianceWindow) *RegionalVarianceWindowView {
	return &RegionalVarianceWindowView{
		CodeText:    item.Code,
		Label:       item.Label,
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		SummaryText: item.Summary,
		Notes:       item.Notes,
		Archived:    fmt.Sprintf("%v", item.Archived),
		TaxCode:     item.TaxCode,
		Country:     item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalVarianceWindowViews(items []*RegionalVarianceWindow) []*RegionalVarianceWindowView {
	views := []*RegionalVarianceWindowView{}
	for _, item := range items {
		views = append(views, ToRegionalVarianceWindowView(item))
	}
	return views
}

func SumRegionalVarianceWindowView(view *RegionalVarianceWindowView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedRate, nil
}

// RegionalVarianceWindowReport totals of regional variance windows by country.
type RegionalVarianceWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalVarianceWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalVarianceWindowReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"country", "count", "total", "share"})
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

func BuildRegionalVarianceWindowReport(title string, items []*RegionalVarianceWindow, clockValue clock.Clock) *RegionalVarianceWindowReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &RegionalVarianceWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyRegionalVarianceWindow names the band a regional variance window score falls in.
func ClassifyRegionalVarianceWindow(score float64) string {
	if score < 34.7 {
		return "minimal"
	}
	if score < 39.2 {
		return "low"
	}
	return "watch"
}

func RegionalVarianceWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
