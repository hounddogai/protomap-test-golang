// Package exception holds the primary shrink exception records of storeops's shrink work, and the rules,
// stores, and calculations around them.
package exception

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

// PrimaryShrinkExceptionStatus where a primary shrink exception is in its life cycle.
type PrimaryShrinkExceptionStatus string

const (
	PrimaryShrinkExceptionStatusNew     PrimaryShrinkExceptionStatus = "new"
	PrimaryShrinkExceptionStatusQueued  PrimaryShrinkExceptionStatus = "queued"
	PrimaryShrinkExceptionStatusRunning PrimaryShrinkExceptionStatus = "running"
	PrimaryShrinkExceptionStatusDone    PrimaryShrinkExceptionStatus = "done"
	PrimaryShrinkExceptionStatusFailed  PrimaryShrinkExceptionStatus = "failed"
)

// PrimaryShrinkException is a primary shrink exception as the shrink team keeps it.
type PrimaryShrinkException struct {
	Code        string
	Label       string
	TaxCode     string
	OwnerID     string
	Brand       string
	GraceDays   int
	Retries     int
	Region      string
	VendorID    string
	Description string
	CreatedAt   int
	Status      PrimaryShrinkExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryShrinkException) IsTerminal() bool {
	switch p.Status {
	case PrimaryShrinkExceptionStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryShrinkException) CanMoveTo(next PrimaryShrinkExceptionStatus) bool {
	switch p.Status {
	case PrimaryShrinkExceptionStatusNew:
		return next == PrimaryShrinkExceptionStatusQueued || next == PrimaryShrinkExceptionStatusFailed
	case PrimaryShrinkExceptionStatusQueued:
		switch next {
		case PrimaryShrinkExceptionStatusFailed:
			return true
		}
		return false
	case PrimaryShrinkExceptionStatusRunning:
		switch next {
		case PrimaryShrinkExceptionStatusDone:
			return true
		}
		return false
	case PrimaryShrinkExceptionStatusDone:
		switch next {
		case PrimaryShrinkExceptionStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryShrinkException) MoveTo(next PrimaryShrinkExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary shrink exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryShrinkException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary shrink exception", p.Code)
}

func (p *PrimaryShrinkException) NetVolume() float64 {
	return math.Round((float64(p.CreatedAt)+float64(p.GraceDays))*100) / 100
}

func (p *PrimaryShrinkException) Copy() *PrimaryShrinkException {
	return &PrimaryShrinkException{
		Code:        p.Code,
		Label:       p.Label,
		TaxCode:     p.TaxCode,
		OwnerID:     p.OwnerID,
		Brand:       p.Brand,
		GraceDays:   p.GraceDays,
		Retries:     p.Retries,
		Region:      p.Region,
		VendorID:    p.VendorID,
		Description: p.Description,
		CreatedAt:   p.CreatedAt,
		Status:      p.Status,
	}
}

func (p *PrimaryShrinkException) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPrimaryShrinkException starts a primary shrink exception in status new.
func NewPrimaryShrinkException(code string, label string) *PrimaryShrinkException {
	return &PrimaryShrinkException{
		Code:        code,
		Label:       label,
		TaxCode:     "",
		OwnerID:     "",
		Brand:       "",
		GraceDays:   0,
		Retries:     0,
		Region:      "",
		VendorID:    "",
		Description: "",
		CreatedAt:   0,
		Status:      PrimaryShrinkExceptionStatusNew,
	}
}

// PrimaryShrinkExceptionStore keeps primary shrink exceptions by code.
type PrimaryShrinkExceptionStore interface {
	Find(code string) (*PrimaryShrinkException, bool)
	Save(item *PrimaryShrinkException)
	Remove(code string) bool
	List() []*PrimaryShrinkException
}

// MemoryPrimaryShrinkExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryShrinkExceptionStore struct {
	Items map[string]*PrimaryShrinkException
	Order []string
}

var _ PrimaryShrinkExceptionStore = (*MemoryPrimaryShrinkExceptionStore)(nil)

func (m *MemoryPrimaryShrinkExceptionStore) Find(code string) (*PrimaryShrinkException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryShrinkExceptionStore) Save(item *PrimaryShrinkException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryShrinkExceptionStore) Remove(code string) bool {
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

func (m *MemoryPrimaryShrinkExceptionStore) List() []*PrimaryShrinkException {
	out := []*PrimaryShrinkException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryShrinkExceptionStore() PrimaryShrinkExceptionStore {
	return &MemoryPrimaryShrinkExceptionStore{Items: map[string]*PrimaryShrinkException{}, Order: []string{}}
}

// CachedPrimaryShrinkExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryShrinkExceptionStore struct {
	Inner  PrimaryShrinkExceptionStore
	Cache  *cache.TTLCache[*PrimaryShrinkException]
	Hits   int
	Misses int
}

var _ PrimaryShrinkExceptionStore = (*CachedPrimaryShrinkExceptionStore)(nil)

func (c *CachedPrimaryShrinkExceptionStore) Find(code string) (*PrimaryShrinkException, bool) {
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

func (c *CachedPrimaryShrinkExceptionStore) Save(item *PrimaryShrinkException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryShrinkExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryShrinkExceptionStore) List() []*PrimaryShrinkException {
	return c.Inner.List()
}

func NewCachedPrimaryShrinkExceptionStore(inner PrimaryShrinkExceptionStore, ttl int, clockValue clock.Clock) PrimaryShrinkExceptionStore {
	return &CachedPrimaryShrinkExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryShrinkException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryShrinkExceptionQuery selects primary shrink exceptions. Empty fields match all.
type PrimaryShrinkExceptionQuery struct {
	Region       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PrimaryShrinkExceptionQuery) Matches(item *PrimaryShrinkException) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryShrinkExceptionQuery) Apply(items []*PrimaryShrinkException) []*PrimaryShrinkException {
	matched := collections.Filter(items, func(candidate *PrimaryShrinkException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryShrinkExceptions(store PrimaryShrinkExceptionStore, query *PrimaryShrinkExceptionQuery) []*PrimaryShrinkException {
	return query.Apply(store.List())
}

// PrimaryShrinkExceptionModifier is one step of the primary shrink exception calculation.
type PrimaryShrinkExceptionModifier interface {
	Describe() string
	Adjust(item *PrimaryShrinkException, value float64) float64
}

type TieredPrimaryShrinkExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryShrinkExceptionModifier = (*TieredPrimaryShrinkExceptionAdjuster)(nil)

func (tpsea *TieredPrimaryShrinkExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsea.Bounds))
}

func (tpsea *TieredPrimaryShrinkExceptionAdjuster) Adjust(item *PrimaryShrinkException, value float64) float64 {
	for index := range len(tpsea.Bounds) {
		if value <= tpsea.Bounds[index] && index < len(tpsea.Rates) {
			return value * tpsea.Rates[index]
		}
	}
	return value
}

type RegionPrimaryShrinkExceptionAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryShrinkExceptionModifier = (*RegionPrimaryShrinkExceptionAdjuster)(nil)

func (r *RegionPrimaryShrinkExceptionAdjuster) Describe() string {
	return "by region"
}

func (r *RegionPrimaryShrinkExceptionAdjuster) Adjust(item *PrimaryShrinkException, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPrimaryShrinkExceptionAdjuster struct {
	Cap float64
}

var _ PrimaryShrinkExceptionModifier = (*CapPrimaryShrinkExceptionAdjuster)(nil)

func (c *CapPrimaryShrinkExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryShrinkExceptionAdjuster) Adjust(item *PrimaryShrinkException, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPrimaryShrinkExceptionAdjuster struct {
	Step float64
}

var _ PrimaryShrinkExceptionModifier = (*RoundingPrimaryShrinkExceptionAdjuster)(nil)

func (r *RoundingPrimaryShrinkExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryShrinkExceptionAdjuster) Adjust(item *PrimaryShrinkException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PrimaryShrinkExceptionEngine runs the primary shrink exception steps in order and keeps a trace of each.
type PrimaryShrinkExceptionEngine struct {
	Steps   []PrimaryShrinkExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryShrinkExceptionEngine) Compute(item *PrimaryShrinkException) float64 {
	current := item.NetVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryShrinkExceptionEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryShrinkExceptionEngine) EvaluateAll(items []*PrimaryShrinkException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryShrinkExceptionEngine() *PrimaryShrinkExceptionEngine {
	return &PrimaryShrinkExceptionEngine{
		Steps: []PrimaryShrinkExceptionModifier{
			&TieredPrimaryShrinkExceptionAdjuster{
				Bounds: []float64{2383.0, 4593.0, 9277.0},
				Rates:  []float64{0.88, 0.81, 1.1},
			},
			&RegionPrimaryShrinkExceptionAdjuster{Factors: map[string]float64{"online": 0.8}},
			&CapPrimaryShrinkExceptionAdjuster{Cap: 20615.0},
			&RoundingPrimaryShrinkExceptionAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 91367.3,
	}
}

// PrimaryShrinkExceptionView how screens and exports show a primary shrink exception.
type PrimaryShrinkExceptionView struct {
	Code          string
	Label         string
	TaxCode       string
	OwnerID       string
	Brand         string
	GraceDays     string
	Retries       string
	RegionText    string
	VendorIDText  string
	Description   string
	CreatedAtText string
	StatusLabel   string
}

func ToPrimaryShrinkExceptionView(item *PrimaryShrinkException) *PrimaryShrinkExceptionView {
	return &PrimaryShrinkExceptionView{
		Code:          item.Code,
		Label:         item.Label,
		TaxCode:       item.TaxCode,
		OwnerID:       item.OwnerID,
		Brand:         text.Truncate(item.Brand, 80),
		GraceDays:     strconv.Itoa(item.GraceDays),
		Retries:       strconv.Itoa(item.Retries),
		RegionText:    item.Region,
		VendorIDText:  item.VendorID,
		Description:   text.Truncate(item.Description, 80),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryShrinkExceptionViews(items []*PrimaryShrinkException) []*PrimaryShrinkExceptionView {
	views := []*PrimaryShrinkExceptionView{}
	for _, item := range items {
		views = append(views, ToPrimaryShrinkExceptionView(item))
	}
	return views
}

func SumPrimaryShrinkExceptionView(view *PrimaryShrinkExceptionView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedRetries) + float64(parsedCreatedAt), nil
}

// PrimaryShrinkExceptionReport totals of primary shrink exceptions by region.
type PrimaryShrinkExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryShrinkExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryShrinkExceptionReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"region", "count", "total", "share"})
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

func BuildPrimaryShrinkExceptionReport(title string, items []*PrimaryShrinkException, clockValue clock.Clock) *PrimaryShrinkExceptionReport {
	groups := collections.GroupBy(items, func(entry *PrimaryShrinkException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryShrinkException) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryShrinkExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryShrinkExceptionBudgetFit counts how many amounts fit in a budget of 19643.0, in order.
func PrimaryShrinkExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19643.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryShrinkExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func PrimaryShrinkExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyPrimaryShrinkException names the band a primary shrink exception score falls in.
func ClassifyPrimaryShrinkException(score float64) string {
	if score < 2.6 {
		return "high"
	}
	if score < 60.3 {
		return "watch"
	}
	if score < 63.9 {
		return "minimal"
	}
	if score < 90.8 {
		return "low"
	}
	return "elevated"
}
