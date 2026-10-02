package disputesummary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeRollupStatus where a dispute rollup is in its life cycle.
type DisputeRollupStatus string

const (
	DisputeRollupStatusPlanned    DisputeRollupStatus = "planned"
	DisputeRollupStatusScheduled  DisputeRollupStatus = "scheduled"
	DisputeRollupStatusInProgress DisputeRollupStatus = "in_progress"
	DisputeRollupStatusCompleted  DisputeRollupStatus = "completed"
	DisputeRollupStatusCancelled  DisputeRollupStatus = "cancelled"
)

// DisputeRollup is a dispute rollup as the dispute team keeps it.
type DisputeRollup struct {
	Code      string
	Name      string
	Currency  string
	Margin    float64
	Brand     string
	CreatedAt int
	EndsAt    int
	Channel   string
	Minimum   float64
	GraceDays int
	Status    DisputeRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeRollup) IsTerminal() bool {
	switch d.Status {
	case DisputeRollupStatusCancelled:
		return true
	}
	return false
}

func (d *DisputeRollup) CanMoveTo(next DisputeRollupStatus) bool {
	switch d.Status {
	case DisputeRollupStatusPlanned:
		switch next {
		case DisputeRollupStatusInProgress, DisputeRollupStatusCancelled:
			return true
		}
		return false
	case DisputeRollupStatusScheduled:
		switch next {
		case DisputeRollupStatusInProgress, DisputeRollupStatusCompleted:
			return true
		}
		return false
	case DisputeRollupStatusInProgress:
		switch next {
		case DisputeRollupStatusCompleted, DisputeRollupStatusCancelled:
			return true
		}
		return false
	case DisputeRollupStatusCompleted:
		return next == DisputeRollupStatusCancelled
	}
	return false
}

func (d *DisputeRollup) MoveTo(next DisputeRollupStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute rollup %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeRollup) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DisputeRollup) WeightedTotal() float64 {
	return math.Round(float64(d.GraceDays)*d.Margin*100) / 100
}

func (d *DisputeRollup) Copy() *DisputeRollup {
	return &DisputeRollup{
		Code:      d.Code,
		Name:      d.Name,
		Currency:  d.Currency,
		Margin:    d.Margin,
		Brand:     d.Brand,
		CreatedAt: d.CreatedAt,
		EndsAt:    d.EndsAt,
		Channel:   d.Channel,
		Minimum:   d.Minimum,
		GraceDays: d.GraceDays,
		Status:    d.Status,
	}
}

func (d *DisputeRollup) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDisputeRollup starts a dispute rollup in status planned.
func NewDisputeRollup(code string, name string) *DisputeRollup {
	return &DisputeRollup{
		Code:      code,
		Name:      name,
		Currency:  "",
		Margin:    0.0,
		Brand:     "",
		CreatedAt: 0,
		EndsAt:    0,
		Channel:   "",
		Minimum:   0.0,
		GraceDays: 0,
		Status:    DisputeRollupStatusPlanned,
	}
}

// DisputeRollupStore keeps dispute rollups by code.
type DisputeRollupStore interface {
	Find(code string) (*DisputeRollup, bool)
	Save(item *DisputeRollup)
	Remove(code string) bool
	List() []*DisputeRollup
}

// MemoryDisputeRollupStore keeps records in memory, in the order they were first saved.
type MemoryDisputeRollupStore struct {
	Items map[string]*DisputeRollup
	Order []string
}

var _ DisputeRollupStore = (*MemoryDisputeRollupStore)(nil)

func (m *MemoryDisputeRollupStore) Find(code string) (*DisputeRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeRollupStore) Save(item *DisputeRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeRollupStore) Remove(code string) bool {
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

func (m *MemoryDisputeRollupStore) List() []*DisputeRollup {
	out := []*DisputeRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeRollupStore() DisputeRollupStore {
	return &MemoryDisputeRollupStore{Items: map[string]*DisputeRollup{}, Order: []string{}}
}

// CachedDisputeRollupStore serves reads from a short-lived cache in front of another store.
type CachedDisputeRollupStore struct {
	Inner  DisputeRollupStore
	Cache  *cache.TTLCache[*DisputeRollup]
	Hits   int
	Misses int
}

var _ DisputeRollupStore = (*CachedDisputeRollupStore)(nil)

func (c *CachedDisputeRollupStore) Find(code string) (*DisputeRollup, bool) {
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

func (c *CachedDisputeRollupStore) Save(item *DisputeRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeRollupStore) List() []*DisputeRollup {
	return c.Inner.List()
}

func NewCachedDisputeRollupStore(inner DisputeRollupStore, ttl int, clockValue clock.Clock) DisputeRollupStore {
	return &CachedDisputeRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeRollupQuery selects dispute rollups. Empty fields match all.
type DisputeRollupQuery struct {
	Channel   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (d *DisputeRollupQuery) Matches(item *DisputeRollup) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.EndsAt < d.MinEndsAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeRollupQuery) Apply(items []*DisputeRollup) []*DisputeRollup {
	matched := collections.Filter(items, func(candidate *DisputeRollup) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeRollups(store DisputeRollupStore, query *DisputeRollupQuery) []*DisputeRollup {
	return query.Apply(store.List())
}

// DisputeRollupStep is one step of the dispute rollup calculation.
type DisputeRollupStep interface {
	Describe() string
	Adjust(item *DisputeRollup, value float64) float64
}

type PercentDisputeRollupAdjuster struct {
	Percent float64
}

var _ DisputeRollupStep = (*PercentDisputeRollupAdjuster)(nil)

func (p *PercentDisputeRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeRollupAdjuster) Adjust(item *DisputeRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDisputeRollupAdjuster struct {
	Minimum float64
}

var _ DisputeRollupStep = (*MinimumDisputeRollupAdjuster)(nil)

func (m *MinimumDisputeRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDisputeRollupAdjuster) Adjust(item *DisputeRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingDisputeRollupAdjuster struct {
	Step float64
}

var _ DisputeRollupStep = (*RoundingDisputeRollupAdjuster)(nil)

func (r *RoundingDisputeRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeRollupAdjuster) Adjust(item *DisputeRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DisputeRollupMinimumOffsetAdjuster struct {
	Weight float64
}

var _ DisputeRollupStep = (*DisputeRollupMinimumOffsetAdjuster)(nil)

func (d *DisputeRollupMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", d.Weight)
}

func (d *DisputeRollupMinimumOffsetAdjuster) Adjust(item *DisputeRollup, value float64) float64 {
	return value + item.Minimum*d.Weight
}

type FlaggedDisputeRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeRollupStep = (*FlaggedDisputeRollupAdjuster)(nil)

func (f *FlaggedDisputeRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeRollupAdjuster) Adjust(item *DisputeRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredDisputeRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeRollupStep = (*TieredDisputeRollupAdjuster)(nil)

func (tdra *TieredDisputeRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdra.Bounds))
}

func (tdra *TieredDisputeRollupAdjuster) Adjust(item *DisputeRollup, value float64) float64 {
	for index := range len(tdra.Bounds) {
		if value <= tdra.Bounds[index] && index < len(tdra.Rates) {
			return value * tdra.Rates[index]
		}
	}
	return value
}

// DisputeRollupEngine runs the dispute rollup steps in order and keeps a trace of each.
type DisputeRollupEngine struct {
	Steps   []DisputeRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeRollupEngine) Run(item *DisputeRollup) float64 {
	current := item.WeightedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeRollupEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeRollupEngine) EvaluateAll(items []*DisputeRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDisputeRollupEngine(flagsValue *flags.Registry) *DisputeRollupEngine {
	return &DisputeRollupEngine{
		Steps: []DisputeRollupStep{
			&PercentDisputeRollupAdjuster{Percent: -8.4},
			&MinimumDisputeRollupAdjuster{Minimum: 22.3},
			&RoundingDisputeRollupAdjuster{Step: 0.25},
			&DisputeRollupMinimumOffsetAdjuster{Weight: 0.76},
			&FlaggedDisputeRollupAdjuster{Flags: flagsValue, Flag: "dispute-rollup-manual", Percent: -9.1},
			&TieredDisputeRollupAdjuster{
				Bounds: []float64{2680.0, 2865.0, 4123.0, 6932.0},
				Rates:  []float64{0.81, 1.14, 1.01, 0.84},
			},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 51191.3,
	}
}

// DisputeRollupView how screens and exports show a dispute rollup.
type DisputeRollupView struct {
	Code          string
	NameText      string
	CurrencyText  string
	Margin        string
	Brand         string
	CreatedAtText string
	EndsAtText    string
	Channel       string
	MinimumText   string
	GraceDays     string
	StatusLabel   string
}

func ToDisputeRollupView(item *DisputeRollup) *DisputeRollupView {
	return &DisputeRollupView{
		Code:          item.Code,
		NameText:      item.Name,
		CurrencyText:  item.Currency,
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Brand:         item.Brand,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		EndsAtText:    strconv.Itoa(item.EndsAt),
		Channel:       item.Channel,
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		GraceDays:     strconv.Itoa(item.GraceDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeRollupViews(items []*DisputeRollup) []*DisputeRollupView {
	views := []*DisputeRollupView{}
	for _, item := range items {
		views = append(views, ToDisputeRollupView(item))
	}
	return views
}

func SumDisputeRollupView(view *DisputeRollupView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedMargin + float64(parsedCreatedAt) + float64(parsedEndsAt), nil
}

// DisputeRollupReport totals of dispute rollups by channel.
type DisputeRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeRollupReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeRollupReport(title string, items []*DisputeRollup, clockValue clock.Clock) *DisputeRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &DisputeRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeRollupBudgetFit counts how many amounts fit in a budget of 42230.0, in order.
func DisputeRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 42230.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDisputeRollupCode puts a dispute rollup code in its canonical DR- form.
func NormalizeDisputeRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DR-") {
		return clean
	}
	return fmt.Sprintf("DR-%v", strings.ReplaceAll(clean, " ", "-"))
}
