package claim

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

// PlanogramEstimateStatus where a planogram estimate is in its life cycle.
type PlanogramEstimateStatus string

const (
	PlanogramEstimateStatusRequested PlanogramEstimateStatus = "requested"
	PlanogramEstimateStatusGranted   PlanogramEstimateStatus = "granted"
	PlanogramEstimateStatusRevoked   PlanogramEstimateStatus = "revoked"
	PlanogramEstimateStatusExpired   PlanogramEstimateStatus = "expired"
)

// PlanogramEstimate is one planogram estimate, with what the planners need to act on it.
type PlanogramEstimate struct {
	Code         string
	Name         string
	ContactEmail string
	Checksum     string
	Approved     bool
	Unit         string
	LeadTimeDays int
	Amount       float64
	Rate         float64
	Country      string
	Status       PlanogramEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramEstimate) IsTerminal() bool {
	switch p.Status {
	case PlanogramEstimateStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramEstimate) CanMoveTo(next PlanogramEstimateStatus) bool {
	switch p.Status {
	case PlanogramEstimateStatusRequested:
		switch next {
		case PlanogramEstimateStatusRevoked, PlanogramEstimateStatusExpired:
			return true
		}
		return false
	case PlanogramEstimateStatusGranted:
		return next == PlanogramEstimateStatusRevoked || next == PlanogramEstimateStatusExpired
	case PlanogramEstimateStatusRevoked:
		return next == PlanogramEstimateStatusExpired
	}
	return false
}

func (p *PlanogramEstimate) MoveTo(next PlanogramEstimateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram estimate %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramEstimate) Label() string {
	return fmt.Sprintf("%v %v", "planogram estimate", p.Code)
}

func (p *PlanogramEstimate) WeightedValue() float64 {
	return math.Round((p.Amount-p.Rate)*100) / 100
}

func (p *PlanogramEstimate) Copy() *PlanogramEstimate {
	return &PlanogramEstimate{
		Code:         p.Code,
		Name:         p.Name,
		ContactEmail: p.ContactEmail,
		Checksum:     p.Checksum,
		Approved:     p.Approved,
		Unit:         p.Unit,
		LeadTimeDays: p.LeadTimeDays,
		Amount:       p.Amount,
		Rate:         p.Rate,
		Country:      p.Country,
		Status:       p.Status,
	}
}

func (p *PlanogramEstimate) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPlanogramEstimate starts a planogram estimate in status requested.
func NewPlanogramEstimate(code string, name string) *PlanogramEstimate {
	return &PlanogramEstimate{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		Checksum:     "",
		Approved:     false,
		Unit:         "",
		LeadTimeDays: 0,
		Amount:       0.0,
		Rate:         0.0,
		Country:      "",
		Status:       PlanogramEstimateStatusRequested,
	}
}

// PlanogramEstimateStore keeps planogram estimates by code.
type PlanogramEstimateStore interface {
	Find(code string) (*PlanogramEstimate, bool)
	Save(item *PlanogramEstimate)
	Remove(code string) bool
	List() []*PlanogramEstimate
}

// MemoryPlanogramEstimateStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramEstimateStore struct {
	Items map[string]*PlanogramEstimate
	Order []string
}

var _ PlanogramEstimateStore = (*MemoryPlanogramEstimateStore)(nil)

func (m *MemoryPlanogramEstimateStore) Find(code string) (*PlanogramEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramEstimateStore) Save(item *PlanogramEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramEstimateStore) Remove(code string) bool {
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

func (m *MemoryPlanogramEstimateStore) List() []*PlanogramEstimate {
	out := []*PlanogramEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramEstimateStore() PlanogramEstimateStore {
	return &MemoryPlanogramEstimateStore{Items: map[string]*PlanogramEstimate{}, Order: []string{}}
}

// CachedPlanogramEstimateStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramEstimateStore struct {
	Inner  PlanogramEstimateStore
	Cache  *cache.TTLCache[*PlanogramEstimate]
	Hits   int
	Misses int
}

var _ PlanogramEstimateStore = (*CachedPlanogramEstimateStore)(nil)

func (c *CachedPlanogramEstimateStore) Find(code string) (*PlanogramEstimate, bool) {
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

func (c *CachedPlanogramEstimateStore) Save(item *PlanogramEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramEstimateStore) List() []*PlanogramEstimate {
	return c.Inner.List()
}

func NewCachedPlanogramEstimateStore(inner PlanogramEstimateStore, ttl int, clockValue clock.Clock) PlanogramEstimateStore {
	return &CachedPlanogramEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramEstimateQuery selects planogram estimates. Empty fields match all.
type PlanogramEstimateQuery struct {
	Unit            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (p *PlanogramEstimateQuery) Matches(item *PlanogramEstimate) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.LeadTimeDays < p.MinLeadTimeDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramEstimateQuery) Apply(items []*PlanogramEstimate) []*PlanogramEstimate {
	matched := collections.Filter(items, func(candidate *PlanogramEstimate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramEstimates(store PlanogramEstimateStore, query *PlanogramEstimateQuery) []*PlanogramEstimate {
	return query.Apply(store.List())
}

// PlanogramEstimateModifier is one step of the planogram estimate calculation.
type PlanogramEstimateModifier interface {
	Describe() string
	Adjust(item *PlanogramEstimate, value float64) float64
}

type PercentPlanogramEstimateAdjuster struct {
	Percent float64
}

var _ PlanogramEstimateModifier = (*PercentPlanogramEstimateAdjuster)(nil)

func (p *PercentPlanogramEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramEstimateAdjuster) Adjust(item *PlanogramEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPlanogramEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramEstimateModifier = (*FlaggedPlanogramEstimateAdjuster)(nil)

func (f *FlaggedPlanogramEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramEstimateAdjuster) Adjust(item *PlanogramEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPlanogramEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramEstimateModifier = (*TieredPlanogramEstimateAdjuster)(nil)

func (tpea *TieredPlanogramEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpea.Bounds))
}

func (tpea *TieredPlanogramEstimateAdjuster) Adjust(item *PlanogramEstimate, value float64) float64 {
	for index := range len(tpea.Bounds) {
		if value <= tpea.Bounds[index] && index < len(tpea.Rates) {
			return value * tpea.Rates[index]
		}
	}
	return value
}

type PlanogramEstimateRateOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramEstimateModifier = (*PlanogramEstimateRateOffsetAdjuster)(nil)

func (p *PlanogramEstimateRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", p.Weight)
}

func (p *PlanogramEstimateRateOffsetAdjuster) Adjust(item *PlanogramEstimate, value float64) float64 {
	return value + item.Rate*p.Weight
}

type UnitPlanogramEstimateAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramEstimateModifier = (*UnitPlanogramEstimateAdjuster)(nil)

func (u *UnitPlanogramEstimateAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitPlanogramEstimateAdjuster) Adjust(item *PlanogramEstimate, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PlanogramEstimateEngine runs the planogram estimate steps in order and keeps a trace of each.
type PlanogramEstimateEngine struct {
	Steps   []PlanogramEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramEstimateEngine) Price(item *PlanogramEstimate) float64 {
	current := item.WeightedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramEstimateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramEstimateEngine) EvaluateAll(items []*PlanogramEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPlanogramEstimateEngine(flagsValue *flags.Registry) *PlanogramEstimateEngine {
	return &PlanogramEstimateEngine{
		Steps: []PlanogramEstimateModifier{
			&PercentPlanogramEstimateAdjuster{Percent: -15.1},
			&FlaggedPlanogramEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "planogram-estimate-tiered",
				Percent: -3.1,
			},
			&TieredPlanogramEstimateAdjuster{
				Bounds: []float64{3984.0, 5222.0, 5620.0, 8899.0},
				Rates:  []float64{1.19, 0.88, 0.98, 0.89},
			},
			&PlanogramEstimateRateOffsetAdjuster{Weight: 1.9},
			&UnitPlanogramEstimateAdjuster{Factors: map[string]float64{"online": 0.88}},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 42717.5,
	}
}

// PlanogramEstimateView how screens and exports show a planogram estimate.
type PlanogramEstimateView struct {
	Code         string
	Name         string
	ContactEmail string
	Checksum     string
	Approved     string
	Unit         string
	LeadTimeDays string
	Amount       string
	Rate         string
	Country      string
	StatusLabel  string
}

func ToPlanogramEstimateView(item *PlanogramEstimate) *PlanogramEstimateView {
	return &PlanogramEstimateView{
		Code:         item.Code,
		Name:         item.Name,
		ContactEmail: item.ContactEmail,
		Checksum:     text.Truncate(item.Checksum, 120),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Unit:         text.Truncate(item.Unit, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Country:      text.Truncate(item.Country, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramEstimateViews(items []*PlanogramEstimate) []*PlanogramEstimateView {
	views := []*PlanogramEstimateView{}
	for _, item := range items {
		views = append(views, ToPlanogramEstimateView(item))
	}
	return views
}

func SumPlanogramEstimateView(view *PlanogramEstimateView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedAmount + parsedRate, nil
}

// PlanogramEstimateReport totals of planogram estimates by unit.
type PlanogramEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramEstimateReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPlanogramEstimateReport(title string, items []*PlanogramEstimate, clockValue clock.Clock) *PlanogramEstimateReport {
	groups := collections.GroupBy(items, func(entry *PlanogramEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramEstimate) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePlanogramEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePlanogramEstimate runs the default retry policy against a probe that succeeds late.
func ProbePlanogramEstimate() int {
	policy := retry.DefaultPolicy("planogram-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PlanogramEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
