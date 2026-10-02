package recorditem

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

// PriceZoneReservationStatus where a price zone reservation is in its life cycle.
type PriceZoneReservationStatus string

const (
	PriceZoneReservationStatusRequested PriceZoneReservationStatus = "requested"
	PriceZoneReservationStatusGranted   PriceZoneReservationStatus = "granted"
	PriceZoneReservationStatusRevoked   PriceZoneReservationStatus = "revoked"
	PriceZoneReservationStatusExpired   PriceZoneReservationStatus = "expired"
)

// PriceZoneReservation is one price zone reservation, with what the planners need to act on it.
type PriceZoneReservation struct {
	Code     string
	Name     string
	Attempts int
	Capacity int
	Brand    string
	StartsAt int
	Maximum  float64
	Locale   string
	Sequence int
	PackSize int
	Status   PriceZoneReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneReservation) IsTerminal() bool {
	switch p.Status {
	case PriceZoneReservationStatusExpired:
		return true
	}
	return false
}

func (p *PriceZoneReservation) CanMoveTo(next PriceZoneReservationStatus) bool {
	switch p.Status {
	case PriceZoneReservationStatusRequested:
		switch next {
		case PriceZoneReservationStatusGranted:
			return true
		}
		return false
	case PriceZoneReservationStatusGranted:
		switch next {
		case PriceZoneReservationStatusRevoked:
			return true
		}
		return false
	case PriceZoneReservationStatusRevoked:
		return next == PriceZoneReservationStatusExpired
	}
	return false
}

func (p *PriceZoneReservation) MoveTo(next PriceZoneReservationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone reservation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneReservation) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PriceZoneReservation) ProjectedExposure() float64 {
	return math.Round(p.Maximum*float64(p.Attempts)*100) / 100
}

func (p *PriceZoneReservation) Copy() *PriceZoneReservation {
	return &PriceZoneReservation{
		Code:     p.Code,
		Name:     p.Name,
		Attempts: p.Attempts,
		Capacity: p.Capacity,
		Brand:    p.Brand,
		StartsAt: p.StartsAt,
		Maximum:  p.Maximum,
		Locale:   p.Locale,
		Sequence: p.Sequence,
		PackSize: p.PackSize,
		Status:   p.Status,
	}
}

func (p *PriceZoneReservation) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPriceZoneReservation starts a price zone reservation in status requested.
func NewPriceZoneReservation(code string, name string) *PriceZoneReservation {
	return &PriceZoneReservation{
		Code:     code,
		Name:     name,
		Attempts: 0,
		Capacity: 0,
		Brand:    "",
		StartsAt: 0,
		Maximum:  0.0,
		Locale:   "",
		Sequence: 0,
		PackSize: 0,
		Status:   PriceZoneReservationStatusRequested,
	}
}

// PriceZoneReservationStore keeps price zone reservations by code.
type PriceZoneReservationStore interface {
	Find(code string) (*PriceZoneReservation, bool)
	Save(item *PriceZoneReservation)
	Remove(code string) bool
	List() []*PriceZoneReservation
}

// MemoryPriceZoneReservationStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneReservationStore struct {
	Items map[string]*PriceZoneReservation
	Order []string
}

var _ PriceZoneReservationStore = (*MemoryPriceZoneReservationStore)(nil)

func (m *MemoryPriceZoneReservationStore) Find(code string) (*PriceZoneReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneReservationStore) Save(item *PriceZoneReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneReservationStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneReservationStore) List() []*PriceZoneReservation {
	out := []*PriceZoneReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneReservationStore() PriceZoneReservationStore {
	return &MemoryPriceZoneReservationStore{Items: map[string]*PriceZoneReservation{}, Order: []string{}}
}

// CachedPriceZoneReservationStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneReservationStore struct {
	Inner  PriceZoneReservationStore
	Cache  *cache.TTLCache[*PriceZoneReservation]
	Hits   int
	Misses int
}

var _ PriceZoneReservationStore = (*CachedPriceZoneReservationStore)(nil)

func (c *CachedPriceZoneReservationStore) Find(code string) (*PriceZoneReservation, bool) {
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

func (c *CachedPriceZoneReservationStore) Save(item *PriceZoneReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneReservationStore) List() []*PriceZoneReservation {
	return c.Inner.List()
}

func NewCachedPriceZoneReservationStore(inner PriceZoneReservationStore, ttl int, clockValue clock.Clock) PriceZoneReservationStore {
	return &CachedPriceZoneReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneReservation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneReservationQuery selects price zone reservations. Empty fields match all.
type PriceZoneReservationQuery struct {
	Locale     string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (p *PriceZoneReservationQuery) Matches(item *PriceZoneReservation) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Maximum < p.MinMaximum {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneReservationQuery) Apply(items []*PriceZoneReservation) []*PriceZoneReservation {
	matched := collections.Filter(items, func(candidate *PriceZoneReservation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneReservations(store PriceZoneReservationStore, query *PriceZoneReservationQuery) []*PriceZoneReservation {
	return query.Apply(store.List())
}

// PriceZoneReservationModifier is one step of the price zone reservation calculation.
type PriceZoneReservationModifier interface {
	Describe() string
	Adjust(item *PriceZoneReservation, value float64) float64
}

type MinimumPriceZoneReservationAdjuster struct {
	Minimum float64
}

var _ PriceZoneReservationModifier = (*MinimumPriceZoneReservationAdjuster)(nil)

func (m *MinimumPriceZoneReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneReservationAdjuster) Adjust(item *PriceZoneReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPriceZoneReservationAdjuster struct {
	Percent float64
}

var _ PriceZoneReservationModifier = (*PercentPriceZoneReservationAdjuster)(nil)

func (p *PercentPriceZoneReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneReservationAdjuster) Adjust(item *PriceZoneReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PriceZoneReservationSequenceOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneReservationModifier = (*PriceZoneReservationSequenceOffsetAdjuster)(nil)

func (p *PriceZoneReservationSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", p.Weight)
}

func (p *PriceZoneReservationSequenceOffsetAdjuster) Adjust(item *PriceZoneReservation, value float64) float64 {
	return value + float64(item.Sequence)*p.Weight
}

type CapPriceZoneReservationAdjuster struct {
	Cap float64
}

var _ PriceZoneReservationModifier = (*CapPriceZoneReservationAdjuster)(nil)

func (c *CapPriceZoneReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneReservationAdjuster) Adjust(item *PriceZoneReservation, value float64) float64 {
	return min(value, c.Cap)
}

type LocalePriceZoneReservationAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneReservationModifier = (*LocalePriceZoneReservationAdjuster)(nil)

func (l *LocalePriceZoneReservationAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePriceZoneReservationAdjuster) Adjust(item *PriceZoneReservation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PriceZoneReservationEngine runs the price zone reservation steps in order and keeps a trace of each.
type PriceZoneReservationEngine struct {
	Steps   []PriceZoneReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneReservationEngine) Evaluate(item *PriceZoneReservation) float64 {
	current := item.ProjectedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneReservationEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneReservationEngine) EvaluateAll(items []*PriceZoneReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceZoneReservationEngine() *PriceZoneReservationEngine {
	return &PriceZoneReservationEngine{
		Steps: []PriceZoneReservationModifier{
			&MinimumPriceZoneReservationAdjuster{Minimum: 16.0},
			&PercentPriceZoneReservationAdjuster{Percent: 0.7},
			&PriceZoneReservationSequenceOffsetAdjuster{Weight: 1.0},
			&CapPriceZoneReservationAdjuster{Cap: 35790.0},
			&LocalePriceZoneReservationAdjuster{
				Factors: map[string]float64{"west": 0.95, "east": 1.27, "south": 1.09},
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 84456.9,
	}
}

// PriceZoneReservationView how screens and exports show a price zone reservation.
type PriceZoneReservationView struct {
	Code         string
	Name         string
	AttemptsText string
	CapacityText string
	Brand        string
	StartsAt     string
	Maximum      string
	Locale       string
	Sequence     string
	PackSizeText string
	StatusLabel  string
}

func ToPriceZoneReservationView(item *PriceZoneReservation) *PriceZoneReservationView {
	return &PriceZoneReservationView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 80),
		AttemptsText: strconv.Itoa(item.Attempts),
		CapacityText: strconv.Itoa(item.Capacity),
		Brand:        item.Brand,
		StartsAt:     strconv.Itoa(item.StartsAt),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Locale:       text.Truncate(item.Locale, 40),
		Sequence:     strconv.Itoa(item.Sequence),
		PackSizeText: strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneReservationViews(items []*PriceZoneReservation) []*PriceZoneReservationView {
	views := []*PriceZoneReservationView{}
	for _, item := range items {
		views = append(views, ToPriceZoneReservationView(item))
	}
	return views
}

func SumPriceZoneReservationView(view *PriceZoneReservationView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedCapacity) + float64(parsedStartsAt), nil
}

// PriceZoneReservationReport totals of price zone reservations by locale.
type PriceZoneReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneReservationReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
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

func BuildPriceZoneReservationReport(title string, items []*PriceZoneReservation, clockValue clock.Clock) *PriceZoneReservationReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneReservation) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func PriceZoneReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergePriceZoneReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizePriceZoneReservationCode puts a price zone reservation code in its canonical PZR- form.
func NormalizePriceZoneReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PZR-") {
		return clean
	}
	return fmt.Sprintf("PZR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PriceZoneReservationBudgetFit counts how many amounts fit in a budget of 89380.0, in order.
func PriceZoneReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 89380.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
