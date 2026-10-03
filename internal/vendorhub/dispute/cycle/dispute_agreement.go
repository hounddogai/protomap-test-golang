package cycle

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

// DisputeAgreementStatus where a dispute agreement is in its life cycle.
type DisputeAgreementStatus string

const (
	DisputeAgreementStatusRequested DisputeAgreementStatus = "requested"
	DisputeAgreementStatusGranted   DisputeAgreementStatus = "granted"
	DisputeAgreementStatusRevoked   DisputeAgreementStatus = "revoked"
	DisputeAgreementStatusExpired   DisputeAgreementStatus = "expired"
)

// DisputeAgreement is a dispute agreement. Its code is unique within a tenant.
type DisputeAgreement struct {
	Code         string
	Title        string
	DiscountRate float64
	Threshold    float64
	Retries      int
	UpdatedAt    int
	PromoCode    string
	BasketSize   int
	Status       DisputeAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeAgreement) IsTerminal() bool {
	switch d.Status {
	case DisputeAgreementStatusExpired:
		return true
	}
	return false
}

func (d *DisputeAgreement) CanMoveTo(next DisputeAgreementStatus) bool {
	switch d.Status {
	case DisputeAgreementStatusRequested:
		switch next {
		case DisputeAgreementStatusExpired:
			return true
		}
		return false
	case DisputeAgreementStatusGranted:
		switch next {
		case DisputeAgreementStatusRevoked:
			return true
		}
		return false
	case DisputeAgreementStatusRevoked:
		switch next {
		case DisputeAgreementStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeAgreement) MoveTo(next DisputeAgreementStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute agreement %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeAgreement) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DisputeAgreement) ProjectedExposure() float64 {
	return math.Round((float64(d.Retries)-d.DiscountRate)*100) / 100
}

func (d *DisputeAgreement) Copy() *DisputeAgreement {
	return &DisputeAgreement{
		Code:         d.Code,
		Title:        d.Title,
		DiscountRate: d.DiscountRate,
		Threshold:    d.Threshold,
		Retries:      d.Retries,
		UpdatedAt:    d.UpdatedAt,
		PromoCode:    d.PromoCode,
		BasketSize:   d.BasketSize,
		Status:       d.Status,
	}
}

func (d *DisputeAgreement) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDisputeAgreement starts a dispute agreement in status requested.
func NewDisputeAgreement(code string, title string) *DisputeAgreement {
	return &DisputeAgreement{
		Code:         code,
		Title:        title,
		DiscountRate: 0.0,
		Threshold:    0.0,
		Retries:      0,
		UpdatedAt:    0,
		PromoCode:    "",
		BasketSize:   0,
		Status:       DisputeAgreementStatusRequested,
	}
}

// DisputeAgreementStore keeps dispute agreements by code.
type DisputeAgreementStore interface {
	Find(code string) (*DisputeAgreement, bool)
	Save(item *DisputeAgreement)
	Remove(code string) bool
	List() []*DisputeAgreement
}

// MemoryDisputeAgreementStore keeps records in memory, in the order they were first saved.
type MemoryDisputeAgreementStore struct {
	Items map[string]*DisputeAgreement
	Order []string
}

var _ DisputeAgreementStore = (*MemoryDisputeAgreementStore)(nil)

func (m *MemoryDisputeAgreementStore) Find(code string) (*DisputeAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeAgreementStore) Save(item *DisputeAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeAgreementStore) Remove(code string) bool {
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

func (m *MemoryDisputeAgreementStore) List() []*DisputeAgreement {
	out := []*DisputeAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeAgreementStore() DisputeAgreementStore {
	return &MemoryDisputeAgreementStore{Items: map[string]*DisputeAgreement{}, Order: []string{}}
}

// CachedDisputeAgreementStore serves reads from a short-lived cache in front of another store.
type CachedDisputeAgreementStore struct {
	Inner  DisputeAgreementStore
	Cache  *cache.TTLCache[*DisputeAgreement]
	Hits   int
	Misses int
}

var _ DisputeAgreementStore = (*CachedDisputeAgreementStore)(nil)

func (c *CachedDisputeAgreementStore) Find(code string) (*DisputeAgreement, bool) {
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

func (c *CachedDisputeAgreementStore) Save(item *DisputeAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeAgreementStore) List() []*DisputeAgreement {
	return c.Inner.List()
}

func NewCachedDisputeAgreementStore(inner DisputeAgreementStore, ttl int, clockValue clock.Clock) DisputeAgreementStore {
	return &CachedDisputeAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeAgreementQuery selects dispute agreements. Empty fields match all.
type DisputeAgreementQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (d *DisputeAgreementQuery) Matches(item *DisputeAgreement) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.BasketSize < d.MinBasketSize {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeAgreementQuery) Apply(items []*DisputeAgreement) []*DisputeAgreement {
	matched := collections.Filter(items, func(candidate *DisputeAgreement) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeAgreements(store DisputeAgreementStore, query *DisputeAgreementQuery) []*DisputeAgreement {
	return query.Apply(store.List())
}

// DisputeAgreementFactor is one step of the dispute agreement calculation.
type DisputeAgreementFactor interface {
	Describe() string
	Adjust(item *DisputeAgreement, value float64) float64
}

type DisputeAgreementThresholdOffsetAdjuster struct {
	Weight float64
}

var _ DisputeAgreementFactor = (*DisputeAgreementThresholdOffsetAdjuster)(nil)

func (d *DisputeAgreementThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", d.Weight)
}

func (d *DisputeAgreementThresholdOffsetAdjuster) Adjust(item *DisputeAgreement, value float64) float64 {
	return value + item.Threshold*d.Weight
}

type TieredDisputeAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeAgreementFactor = (*TieredDisputeAgreementAdjuster)(nil)

func (tdaa *TieredDisputeAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdaa.Bounds))
}

func (tdaa *TieredDisputeAgreementAdjuster) Adjust(item *DisputeAgreement, value float64) float64 {
	for index := range len(tdaa.Bounds) {
		if value <= tdaa.Bounds[index] && index < len(tdaa.Rates) {
			return value * tdaa.Rates[index]
		}
	}
	return value
}

type TitleDisputeAgreementAdjuster struct {
	Factors map[string]float64
}

var _ DisputeAgreementFactor = (*TitleDisputeAgreementAdjuster)(nil)

func (tdaa *TitleDisputeAgreementAdjuster) Describe() string {
	return "by title"
}

func (tdaa *TitleDisputeAgreementAdjuster) Adjust(item *DisputeAgreement, value float64) float64 {
	factor, ok := tdaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDisputeAgreementAdjuster struct {
	Step float64
}

var _ DisputeAgreementFactor = (*RoundingDisputeAgreementAdjuster)(nil)

func (r *RoundingDisputeAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeAgreementAdjuster) Adjust(item *DisputeAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDisputeAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeAgreementFactor = (*FlaggedDisputeAgreementAdjuster)(nil)

func (f *FlaggedDisputeAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeAgreementAdjuster) Adjust(item *DisputeAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DisputeAgreementEngine runs the dispute agreement steps in order and keeps a trace of each.
type DisputeAgreementEngine struct {
	Steps   []DisputeAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeAgreementEngine) Evaluate(item *DisputeAgreement) float64 {
	current := item.ProjectedExposure()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeAgreementEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeAgreementEngine) EvaluateAll(items []*DisputeAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeAgreementEngine(flagsValue *flags.Registry) *DisputeAgreementEngine {
	return &DisputeAgreementEngine{
		Steps: []DisputeAgreementFactor{
			&DisputeAgreementThresholdOffsetAdjuster{Weight: 0.28},
			&TieredDisputeAgreementAdjuster{
				Bounds: []float64{898.0, 3266.0, 9424.0},
				Rates:  []float64{0.94, 0.86, 0.8},
			},
			&TitleDisputeAgreementAdjuster{
				Factors: map[string]float64{"retail": 0.92, "north": 0.89, "south": 0.85},
			},
			&RoundingDisputeAgreementAdjuster{Step: 0.1},
			&FlaggedDisputeAgreementAdjuster{Flags: flagsValue, Flag: "dispute-agreement-global", Percent: 8.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 29165.6,
	}
}

// DisputeAgreementView how screens and exports show a dispute agreement.
type DisputeAgreementView struct {
	CodeText      string
	Title         string
	DiscountRate  string
	Threshold     string
	Retries       string
	UpdatedAtText string
	PromoCode     string
	BasketSize    string
	StatusLabel   string
}

func ToDisputeAgreementView(item *DisputeAgreement) *DisputeAgreementView {
	return &DisputeAgreementView{
		CodeText:      item.Code,
		Title:         text.Truncate(item.Title, 40),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Retries:       strconv.Itoa(item.Retries),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		PromoCode:     text.Truncate(item.PromoCode, 120),
		BasketSize:    strconv.Itoa(item.BasketSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeAgreementViews(items []*DisputeAgreement) []*DisputeAgreementView {
	views := []*DisputeAgreementView{}
	for _, item := range items {
		views = append(views, ToDisputeAgreementView(item))
	}
	return views
}

func SumDisputeAgreementView(view *DisputeAgreementView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedDiscountRate + parsedThreshold + float64(parsedRetries), nil
}

// DisputeAgreementReport totals of dispute agreements by title.
type DisputeAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeAgreementReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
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

func BuildDisputeAgreementReport(title string, items []*DisputeAgreement, clockValue clock.Clock) *DisputeAgreementReport {
	groups := collections.GroupBy(items, func(entry *DisputeAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DisputeAgreement) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DisputeAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeDisputeAgreementCode puts a dispute agreement code in its canonical DA- form.
func NormalizeDisputeAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DA-") {
		return clean
	}
	return fmt.Sprintf("DA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// DisputeAgreementBudgetFit counts how many amounts fit in a budget of 45684.0, in order.
func DisputeAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45684.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
