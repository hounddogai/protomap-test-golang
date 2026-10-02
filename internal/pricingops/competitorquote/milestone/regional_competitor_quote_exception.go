package milestone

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

// RegionalCompetitorQuoteExceptionStatus where a regional competitor quote exception is in its life cycle.
type RegionalCompetitorQuoteExceptionStatus string

const (
	RegionalCompetitorQuoteExceptionStatusProposed  RegionalCompetitorQuoteExceptionStatus = "proposed"
	RegionalCompetitorQuoteExceptionStatusApproved  RegionalCompetitorQuoteExceptionStatus = "approved"
	RegionalCompetitorQuoteExceptionStatusRejected  RegionalCompetitorQuoteExceptionStatus = "rejected"
	RegionalCompetitorQuoteExceptionStatusWithdrawn RegionalCompetitorQuoteExceptionStatus = "withdrawn"
)

// RegionalCompetitorQuoteException is the record of a regional competitor quote exception and its current
// status.
type RegionalCompetitorQuoteException struct {
	Code      string
	Name      string
	Ratio     float64
	SKU       string
	Discount  float64
	ExpiresAt int
	Unit      string
	Status    RegionalCompetitorQuoteExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCompetitorQuoteException) IsTerminal() bool {
	switch r.Status {
	case RegionalCompetitorQuoteExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalCompetitorQuoteException) CanMoveTo(next RegionalCompetitorQuoteExceptionStatus) bool {
	switch r.Status {
	case RegionalCompetitorQuoteExceptionStatusProposed:
		switch next {
		case RegionalCompetitorQuoteExceptionStatusRejected, RegionalCompetitorQuoteExceptionStatusWithdrawn:
			return true
		}
		return false
	case RegionalCompetitorQuoteExceptionStatusApproved:
		switch next {
		case RegionalCompetitorQuoteExceptionStatusRejected:
			return true
		}
		return false
	case RegionalCompetitorQuoteExceptionStatusRejected:
		switch next {
		case RegionalCompetitorQuoteExceptionStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCompetitorQuoteException) MoveTo(next RegionalCompetitorQuoteExceptionStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional competitor quote exception %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalCompetitorQuoteException) Label() string {
	return fmt.Sprintf("%v %v", "regional competitor quote exception", r.Code)
}

func (r *RegionalCompetitorQuoteException) NetVolume() float64 {
	return math.Round((float64(r.ExpiresAt)-r.Ratio)*100) / 100
}

func (r *RegionalCompetitorQuoteException) Copy() *RegionalCompetitorQuoteException {
	return &RegionalCompetitorQuoteException{
		Code:      r.Code,
		Name:      r.Name,
		Ratio:     r.Ratio,
		SKU:       r.SKU,
		Discount:  r.Discount,
		ExpiresAt: r.ExpiresAt,
		Unit:      r.Unit,
		Status:    r.Status,
	}
}

func (r *RegionalCompetitorQuoteException) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRegionalCompetitorQuoteException starts a regional competitor quote exception in status proposed.
func NewRegionalCompetitorQuoteException(code string, name string) *RegionalCompetitorQuoteException {
	return &RegionalCompetitorQuoteException{
		Code:      code,
		Name:      name,
		Ratio:     0.0,
		SKU:       "",
		Discount:  0.0,
		ExpiresAt: 0,
		Unit:      "",
		Status:    RegionalCompetitorQuoteExceptionStatusProposed,
	}
}

// RegionalCompetitorQuoteExceptionStore keeps regional competitor quote exceptions by code.
type RegionalCompetitorQuoteExceptionStore interface {
	Find(code string) (*RegionalCompetitorQuoteException, bool)
	Save(item *RegionalCompetitorQuoteException)
	Remove(code string) bool
	List() []*RegionalCompetitorQuoteException
}

// MemoryRegionalCompetitorQuoteExceptionStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCompetitorQuoteExceptionStore struct {
	Items map[string]*RegionalCompetitorQuoteException
	Order []string
}

var _ RegionalCompetitorQuoteExceptionStore = (*MemoryRegionalCompetitorQuoteExceptionStore)(nil)

func (m *MemoryRegionalCompetitorQuoteExceptionStore) Find(code string) (*RegionalCompetitorQuoteException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCompetitorQuoteExceptionStore) Save(item *RegionalCompetitorQuoteException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCompetitorQuoteExceptionStore) Remove(code string) bool {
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

func (m *MemoryRegionalCompetitorQuoteExceptionStore) List() []*RegionalCompetitorQuoteException {
	out := []*RegionalCompetitorQuoteException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCompetitorQuoteExceptionStore() RegionalCompetitorQuoteExceptionStore {
	return &MemoryRegionalCompetitorQuoteExceptionStore{
		Items: map[string]*RegionalCompetitorQuoteException{},
		Order: []string{},
	}
}

// CachedRegionalCompetitorQuoteExceptionStore serves reads from a short-lived cache in front of another
// store.
type CachedRegionalCompetitorQuoteExceptionStore struct {
	Inner  RegionalCompetitorQuoteExceptionStore
	Cache  *cache.TTLCache[*RegionalCompetitorQuoteException]
	Hits   int
	Misses int
}

var _ RegionalCompetitorQuoteExceptionStore = (*CachedRegionalCompetitorQuoteExceptionStore)(nil)

func (c *CachedRegionalCompetitorQuoteExceptionStore) Find(code string) (*RegionalCompetitorQuoteException, bool) {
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

func (c *CachedRegionalCompetitorQuoteExceptionStore) Save(item *RegionalCompetitorQuoteException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCompetitorQuoteExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCompetitorQuoteExceptionStore) List() []*RegionalCompetitorQuoteException {
	return c.Inner.List()
}

func NewCachedRegionalCompetitorQuoteExceptionStore(inner RegionalCompetitorQuoteExceptionStore, ttl int, clockValue clock.Clock) RegionalCompetitorQuoteExceptionStore {
	return &CachedRegionalCompetitorQuoteExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCompetitorQuoteException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCompetitorQuoteExceptionQuery selects regional competitor quote exceptions. Empty fields match all.
type RegionalCompetitorQuoteExceptionQuery struct {
	Unit         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (r *RegionalCompetitorQuoteExceptionQuery) Matches(item *RegionalCompetitorQuoteException) bool {
	if r.Unit != "" && text.Normalize(item.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if item.ExpiresAt < r.MinExpiresAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCompetitorQuoteExceptionQuery) Apply(items []*RegionalCompetitorQuoteException) []*RegionalCompetitorQuoteException {
	matched := collections.Filter(items, func(candidate *RegionalCompetitorQuoteException) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCompetitorQuoteExceptions(store RegionalCompetitorQuoteExceptionStore, query *RegionalCompetitorQuoteExceptionQuery) []*RegionalCompetitorQuoteException {
	return query.Apply(store.List())
}

// RegionalCompetitorQuoteExceptionFactor is one step of the regional competitor quote exception calculation.
type RegionalCompetitorQuoteExceptionFactor interface {
	Describe() string
	Adjust(item *RegionalCompetitorQuoteException, value float64) float64
}

type FlaggedRegionalCompetitorQuoteExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalCompetitorQuoteExceptionFactor = (*FlaggedRegionalCompetitorQuoteExceptionAdjuster)(nil)

func (f *FlaggedRegionalCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalCompetitorQuoteExceptionAdjuster) Adjust(item *RegionalCompetitorQuoteException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumRegionalCompetitorQuoteExceptionAdjuster struct {
	Minimum float64
}

var _ RegionalCompetitorQuoteExceptionFactor = (*MinimumRegionalCompetitorQuoteExceptionAdjuster)(nil)

func (m *MinimumRegionalCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalCompetitorQuoteExceptionAdjuster) Adjust(item *RegionalCompetitorQuoteException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapRegionalCompetitorQuoteExceptionAdjuster struct {
	Cap float64
}

var _ RegionalCompetitorQuoteExceptionFactor = (*CapRegionalCompetitorQuoteExceptionAdjuster)(nil)

func (c *CapRegionalCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCompetitorQuoteExceptionAdjuster) Adjust(item *RegionalCompetitorQuoteException, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRegionalCompetitorQuoteExceptionAdjuster struct {
	Percent float64
}

var _ RegionalCompetitorQuoteExceptionFactor = (*PercentRegionalCompetitorQuoteExceptionAdjuster)(nil)

func (p *PercentRegionalCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCompetitorQuoteExceptionAdjuster) Adjust(item *RegionalCompetitorQuoteException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRegionalCompetitorQuoteExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalCompetitorQuoteExceptionFactor = (*TieredRegionalCompetitorQuoteExceptionAdjuster)(nil)

func (trcqea *TieredRegionalCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcqea.Bounds))
}

func (trcqea *TieredRegionalCompetitorQuoteExceptionAdjuster) Adjust(item *RegionalCompetitorQuoteException, value float64) float64 {
	for index := range len(trcqea.Bounds) {
		if value <= trcqea.Bounds[index] && index < len(trcqea.Rates) {
			return value * trcqea.Rates[index]
		}
	}
	return value
}

// RegionalCompetitorQuoteExceptionEngine runs the regional competitor quote exception steps in order and
// keeps a trace of each.
type RegionalCompetitorQuoteExceptionEngine struct {
	Steps   []RegionalCompetitorQuoteExceptionFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCompetitorQuoteExceptionEngine) Evaluate(item *RegionalCompetitorQuoteException) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalCompetitorQuoteExceptionEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCompetitorQuoteExceptionEngine) EvaluateAll(items []*RegionalCompetitorQuoteException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRegionalCompetitorQuoteExceptionEngine(flagsValue *flags.Registry) *RegionalCompetitorQuoteExceptionEngine {
	return &RegionalCompetitorQuoteExceptionEngine{
		Steps: []RegionalCompetitorQuoteExceptionFactor{
			&FlaggedRegionalCompetitorQuoteExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-competitor-quote-exception-legacy",
				Percent: 4.4,
			},
			&MinimumRegionalCompetitorQuoteExceptionAdjuster{Minimum: 26.8},
			&CapRegionalCompetitorQuoteExceptionAdjuster{Cap: 28787.0},
			&PercentRegionalCompetitorQuoteExceptionAdjuster{Percent: 13.7},
			&TieredRegionalCompetitorQuoteExceptionAdjuster{
				Bounds: []float64{2184.0, 4217.0, 6531.0},
				Rates:  []float64{0.82, 1.01, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 14376.3,
	}
}

// RegionalCompetitorQuoteExceptionView how screens and exports show a regional competitor quote exception.
type RegionalCompetitorQuoteExceptionView struct {
	Code        string
	Name        string
	Ratio       string
	SKU         string
	Discount    string
	ExpiresAt   string
	UnitText    string
	StatusLabel string
}

func ToRegionalCompetitorQuoteExceptionView(item *RegionalCompetitorQuoteException) *RegionalCompetitorQuoteExceptionView {
	return &RegionalCompetitorQuoteExceptionView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SKU:         item.SKU,
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		UnitText:    item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalCompetitorQuoteExceptionViews(items []*RegionalCompetitorQuoteException) []*RegionalCompetitorQuoteExceptionView {
	views := []*RegionalCompetitorQuoteExceptionView{}
	for _, item := range items {
		views = append(views, ToRegionalCompetitorQuoteExceptionView(item))
	}
	return views
}

func SumRegionalCompetitorQuoteExceptionView(view *RegionalCompetitorQuoteExceptionView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedRatio + parsedDiscount + float64(parsedExpiresAt), nil
}

// RegionalCompetitorQuoteExceptionReport totals of regional competitor quote exceptions by unit.
type RegionalCompetitorQuoteExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCompetitorQuoteExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCompetitorQuoteExceptionReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"unit", "count", "total", "share"})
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

func BuildRegionalCompetitorQuoteExceptionReport(title string, items []*RegionalCompetitorQuoteException, clockValue clock.Clock) *RegionalCompetitorQuoteExceptionReport {
	groups := collections.GroupBy(items, func(entry *RegionalCompetitorQuoteException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalCompetitorQuoteException) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalCompetitorQuoteExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalCompetitorQuoteExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// NormalizeRegionalCompetitorQuoteExceptionCode puts a regional competitor quote exception code in its
// canonical RCQE- form.
func NormalizeRegionalCompetitorQuoteExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCQE-") {
		return clean
	}
	return fmt.Sprintf("RCQE-%v", strings.ReplaceAll(clean, " ", "-"))
}
