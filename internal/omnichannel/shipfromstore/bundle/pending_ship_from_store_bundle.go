// Package bundle holds the pending ship from store bundle records of omnichannel's ship from store work, and
// the rules, stores, and calculations around them.
package bundle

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

// PendingShipFromStoreBundleStatus where a pending ship from store bundle is in its life cycle.
type PendingShipFromStoreBundleStatus string

const (
	PendingShipFromStoreBundleStatusRequested PendingShipFromStoreBundleStatus = "requested"
	PendingShipFromStoreBundleStatusGranted   PendingShipFromStoreBundleStatus = "granted"
	PendingShipFromStoreBundleStatusRevoked   PendingShipFromStoreBundleStatus = "revoked"
	PendingShipFromStoreBundleStatusExpired   PendingShipFromStoreBundleStatus = "expired"
)

// PendingShipFromStoreBundle is one pending ship from store bundle, with what the planners need to act on it.
type PendingShipFromStoreBundle struct {
	Code            string
	Title           string
	VendorID        string
	CreatedAt       int
	DurationMinutes int
	BasketSize      int
	Capacity        int
	UpdatedAt       int
	Maximum         float64
	PackSize        int
	Status          PendingShipFromStoreBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingShipFromStoreBundle) IsTerminal() bool {
	switch p.Status {
	case PendingShipFromStoreBundleStatusExpired:
		return true
	}
	return false
}

func (p *PendingShipFromStoreBundle) CanMoveTo(next PendingShipFromStoreBundleStatus) bool {
	switch p.Status {
	case PendingShipFromStoreBundleStatusRequested:
		return next == PendingShipFromStoreBundleStatusGranted || next == PendingShipFromStoreBundleStatusRevoked
	case PendingShipFromStoreBundleStatusGranted:
		switch next {
		case PendingShipFromStoreBundleStatusRevoked:
			return true
		}
		return false
	case PendingShipFromStoreBundleStatusRevoked:
		return next == PendingShipFromStoreBundleStatusExpired
	}
	return false
}

func (p *PendingShipFromStoreBundle) MoveTo(next PendingShipFromStoreBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending ship from store bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PendingShipFromStoreBundle) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PendingShipFromStoreBundle) WeightedVolume() float64 {
	return math.Round(float64(p.UpdatedAt)*float64(p.Capacity)*100) / 100
}

func (p *PendingShipFromStoreBundle) Copy() *PendingShipFromStoreBundle {
	return &PendingShipFromStoreBundle{
		Code:            p.Code,
		Title:           p.Title,
		VendorID:        p.VendorID,
		CreatedAt:       p.CreatedAt,
		DurationMinutes: p.DurationMinutes,
		BasketSize:      p.BasketSize,
		Capacity:        p.Capacity,
		UpdatedAt:       p.UpdatedAt,
		Maximum:         p.Maximum,
		PackSize:        p.PackSize,
		Status:          p.Status,
	}
}

func (p *PendingShipFromStoreBundle) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingShipFromStoreBundle starts a pending ship from store bundle in status requested.
func NewPendingShipFromStoreBundle(code string, title string) *PendingShipFromStoreBundle {
	return &PendingShipFromStoreBundle{
		Code:            code,
		Title:           title,
		VendorID:        "",
		CreatedAt:       0,
		DurationMinutes: 0,
		BasketSize:      0,
		Capacity:        0,
		UpdatedAt:       0,
		Maximum:         0.0,
		PackSize:        0,
		Status:          PendingShipFromStoreBundleStatusRequested,
	}
}

// PendingShipFromStoreBundleRule is a rule a pending ship from store bundle must pass. Check returns its
// problems, or none.
type PendingShipFromStoreBundleRule interface {
	Check(item *PendingShipFromStoreBundle) []string
}

type PendingShipFromStoreBundleBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PendingShipFromStoreBundleRule = (*PendingShipFromStoreBundleBasketSizeRangeRule)(nil)

func (p *PendingShipFromStoreBundleBasketSizeRangeRule) Check(item *PendingShipFromStoreBundle) []string {
	value := item.BasketSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, p.Max))
	}
	return problems
}

type PendingShipFromStoreBundleAllowedVendorIDRule struct {
	Allowed []string
}

var _ PendingShipFromStoreBundleRule = (*PendingShipFromStoreBundleAllowedVendorIDRule)(nil)

func (p *PendingShipFromStoreBundleAllowedVendorIDRule) Check(item *PendingShipFromStoreBundle) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is too long", item.VendorID)}
	}
	return []string{}
}

type PendingShipFromStoreBundleRequiredTitleRule struct {
	Message string
}

var _ PendingShipFromStoreBundleRule = (*PendingShipFromStoreBundleRequiredTitleRule)(nil)

func (p *PendingShipFromStoreBundleRequiredTitleRule) Check(item *PendingShipFromStoreBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingShipFromStoreBundleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PendingShipFromStoreBundleRule = (*PendingShipFromStoreBundleDurationMinutesRangeRule)(nil)

func (p *PendingShipFromStoreBundleDurationMinutesRangeRule) Check(item *PendingShipFromStoreBundle) []string {
	value := item.DurationMinutes
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PendingShipFromStoreBundleValidator runs every rule of a pending ship from store bundle.
type PendingShipFromStoreBundleValidator struct {
	Rules []PendingShipFromStoreBundleRule
}

func (p *PendingShipFromStoreBundleValidator) Validate(item *PendingShipFromStoreBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingShipFromStoreBundleValidator) RequireValid(item *PendingShipFromStoreBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingShipFromStoreBundleValidator) ValidateAll(items []*PendingShipFromStoreBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingShipFromStoreBundleValidator() *PendingShipFromStoreBundleValidator {
	return &PendingShipFromStoreBundleValidator{
		Rules: []PendingShipFromStoreBundleRule{
			&PendingShipFromStoreBundleBasketSizeRangeRule{Min: 80, Max: 86400},
			&PendingShipFromStoreBundleAllowedVendorIDRule{Allowed: []string{"lenient"}},
			&PendingShipFromStoreBundleRequiredTitleRule{
				Message: "pending ship from store bundle needs a value",
			},
			&PendingShipFromStoreBundleDurationMinutesRangeRule{Min: 64, Max: 80},
		},
	}
}

// PendingShipFromStoreBundleStore keeps pending ship from store bundles by code.
type PendingShipFromStoreBundleStore interface {
	Find(code string) (*PendingShipFromStoreBundle, bool)
	Save(item *PendingShipFromStoreBundle)
	Remove(code string) bool
	List() []*PendingShipFromStoreBundle
}

// MemoryPendingShipFromStoreBundleStore keeps records in memory, in the order they were first saved.
type MemoryPendingShipFromStoreBundleStore struct {
	Items map[string]*PendingShipFromStoreBundle
	Order []string
}

var _ PendingShipFromStoreBundleStore = (*MemoryPendingShipFromStoreBundleStore)(nil)

func (m *MemoryPendingShipFromStoreBundleStore) Find(code string) (*PendingShipFromStoreBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingShipFromStoreBundleStore) Save(item *PendingShipFromStoreBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingShipFromStoreBundleStore) Remove(code string) bool {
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

func (m *MemoryPendingShipFromStoreBundleStore) List() []*PendingShipFromStoreBundle {
	out := []*PendingShipFromStoreBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingShipFromStoreBundleStore() PendingShipFromStoreBundleStore {
	return &MemoryPendingShipFromStoreBundleStore{
		Items: map[string]*PendingShipFromStoreBundle{},
		Order: []string{},
	}
}

// CachedPendingShipFromStoreBundleStore serves reads from a short-lived cache in front of another store.
type CachedPendingShipFromStoreBundleStore struct {
	Inner  PendingShipFromStoreBundleStore
	Cache  *cache.TTLCache[*PendingShipFromStoreBundle]
	Hits   int
	Misses int
}

var _ PendingShipFromStoreBundleStore = (*CachedPendingShipFromStoreBundleStore)(nil)

func (c *CachedPendingShipFromStoreBundleStore) Find(code string) (*PendingShipFromStoreBundle, bool) {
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

func (c *CachedPendingShipFromStoreBundleStore) Save(item *PendingShipFromStoreBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingShipFromStoreBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingShipFromStoreBundleStore) List() []*PendingShipFromStoreBundle {
	return c.Inner.List()
}

func NewCachedPendingShipFromStoreBundleStore(inner PendingShipFromStoreBundleStore, ttl int, clockValue clock.Clock) PendingShipFromStoreBundleStore {
	return &CachedPendingShipFromStoreBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingShipFromStoreBundle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingShipFromStoreBundleQuery selects pending ship from store bundles. Empty fields match all.
type PendingShipFromStoreBundleQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (p *PendingShipFromStoreBundleQuery) Matches(item *PendingShipFromStoreBundle) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Capacity < p.MinCapacity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingShipFromStoreBundleQuery) Apply(items []*PendingShipFromStoreBundle) []*PendingShipFromStoreBundle {
	matched := collections.Filter(items, func(candidate *PendingShipFromStoreBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingShipFromStoreBundles(store PendingShipFromStoreBundleStore, query *PendingShipFromStoreBundleQuery) []*PendingShipFromStoreBundle {
	return query.Apply(store.List())
}

// PendingShipFromStoreBundleAdjuster is one step of the pending ship from store bundle calculation.
type PendingShipFromStoreBundleAdjuster interface {
	Describe() string
	Adjust(item *PendingShipFromStoreBundle, value float64) float64
}

type FlaggedPendingShipFromStoreBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingShipFromStoreBundleAdjuster = (*FlaggedPendingShipFromStoreBundleAdjuster)(nil)

func (f *FlaggedPendingShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingShipFromStoreBundleAdjuster) Adjust(item *PendingShipFromStoreBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPendingShipFromStoreBundleAdjuster struct {
	Percent float64
}

var _ PendingShipFromStoreBundleAdjuster = (*PercentPendingShipFromStoreBundleAdjuster)(nil)

func (p *PercentPendingShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingShipFromStoreBundleAdjuster) Adjust(item *PendingShipFromStoreBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPendingShipFromStoreBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingShipFromStoreBundleAdjuster = (*TieredPendingShipFromStoreBundleAdjuster)(nil)

func (tpsfsba *TieredPendingShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsfsba.Bounds))
}

func (tpsfsba *TieredPendingShipFromStoreBundleAdjuster) Adjust(item *PendingShipFromStoreBundle, value float64) float64 {
	for index := range len(tpsfsba.Bounds) {
		if value <= tpsfsba.Bounds[index] && index < len(tpsfsba.Rates) {
			return value * tpsfsba.Rates[index]
		}
	}
	return value
}

type CapPendingShipFromStoreBundleAdjuster struct {
	Cap float64
}

var _ PendingShipFromStoreBundleAdjuster = (*CapPendingShipFromStoreBundleAdjuster)(nil)

func (c *CapPendingShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingShipFromStoreBundleAdjuster) Adjust(item *PendingShipFromStoreBundle, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPendingShipFromStoreBundleAdjuster struct {
	Step float64
}

var _ PendingShipFromStoreBundleAdjuster = (*RoundingPendingShipFromStoreBundleAdjuster)(nil)

func (r *RoundingPendingShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingShipFromStoreBundleAdjuster) Adjust(item *PendingShipFromStoreBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitlePendingShipFromStoreBundleAdjuster struct {
	Factors map[string]float64
}

var _ PendingShipFromStoreBundleAdjuster = (*TitlePendingShipFromStoreBundleAdjuster)(nil)

func (tpsfsba *TitlePendingShipFromStoreBundleAdjuster) Describe() string {
	return "by title"
}

func (tpsfsba *TitlePendingShipFromStoreBundleAdjuster) Adjust(item *PendingShipFromStoreBundle, value float64) float64 {
	factor, ok := tpsfsba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingShipFromStoreBundleEngine runs the pending ship from store bundle steps in order and keeps a trace
// of each.
type PendingShipFromStoreBundleEngine struct {
	Steps   []PendingShipFromStoreBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingShipFromStoreBundleEngine) Price(item *PendingShipFromStoreBundle) float64 {
	current := item.WeightedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingShipFromStoreBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingShipFromStoreBundleEngine) EvaluateAll(items []*PendingShipFromStoreBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPendingShipFromStoreBundleEngine(flagsValue *flags.Registry) *PendingShipFromStoreBundleEngine {
	return &PendingShipFromStoreBundleEngine{
		Steps: []PendingShipFromStoreBundleAdjuster{
			&FlaggedPendingShipFromStoreBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-ship-from-store-bundle-rolling",
				Percent: 2.3,
			},
			&PercentPendingShipFromStoreBundleAdjuster{Percent: -22.1},
			&TieredPendingShipFromStoreBundleAdjuster{
				Bounds: []float64{1538.0, 2221.0},
				Rates:  []float64{1.13, 0.83},
			},
			&CapPendingShipFromStoreBundleAdjuster{Cap: 2410.0},
			&RoundingPendingShipFromStoreBundleAdjuster{Step: 0.1},
			&TitlePendingShipFromStoreBundleAdjuster{Factors: map[string]float64{"south": 1.32}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 10515.4,
	}
}

// PendingShipFromStoreBundleView how screens and exports show a pending ship from store bundle.
type PendingShipFromStoreBundleView struct {
	CodeText            string
	Title               string
	VendorIDText        string
	CreatedAtText       string
	DurationMinutesText string
	BasketSize          string
	Capacity            string
	UpdatedAt           string
	Maximum             string
	PackSizeText        string
	StatusLabel         string
}

func ToPendingShipFromStoreBundleView(item *PendingShipFromStoreBundle) *PendingShipFromStoreBundleView {
	return &PendingShipFromStoreBundleView{
		CodeText:            item.Code,
		Title:               item.Title,
		VendorIDText:        item.VendorID,
		CreatedAtText:       strconv.Itoa(item.CreatedAt),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		BasketSize:          strconv.Itoa(item.BasketSize),
		Capacity:            strconv.Itoa(item.Capacity),
		UpdatedAt:           strconv.Itoa(item.UpdatedAt),
		Maximum:             strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		PackSizeText:        strconv.Itoa(item.PackSize),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToPendingShipFromStoreBundleViews(items []*PendingShipFromStoreBundle) []*PendingShipFromStoreBundleView {
	views := []*PendingShipFromStoreBundleView{}
	for _, item := range items {
		views = append(views, ToPendingShipFromStoreBundleView(item))
	}
	return views
}

func SumPendingShipFromStoreBundleView(view *PendingShipFromStoreBundleView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedDurationMinutes) + float64(parsedBasketSize), nil
}

// PendingShipFromStoreBundleReport totals of pending ship from store bundles by title.
type PendingShipFromStoreBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingShipFromStoreBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingShipFromStoreBundleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPendingShipFromStoreBundleReport(title string, items []*PendingShipFromStoreBundle, clockValue clock.Clock) *PendingShipFromStoreBundleReport {
	groups := collections.GroupBy(items, func(entry *PendingShipFromStoreBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingShipFromStoreBundle) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingShipFromStoreBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingShipFromStoreBundleService moves pending ship from store bundles through their life cycle and keeps
// a journal of what it did.
type PendingShipFromStoreBundleService struct {
	Store     PendingShipFromStoreBundleStore
	Validator *PendingShipFromStoreBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingShipFromStoreBundleEngine
}

func (p *PendingShipFromStoreBundleService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingShipFromStoreBundleService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending ship from store bundle %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingShipFromStoreBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PendingShipFromStoreBundleService) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending ship from store bundle %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingShipFromStoreBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PendingShipFromStoreBundleService) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending ship from store bundle %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingShipFromStoreBundleService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingShipFromStoreBundleService(store PendingShipFromStoreBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingShipFromStoreBundleService {
	return &PendingShipFromStoreBundleService{
		Store:     store,
		Validator: DefaultPendingShipFromStoreBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingShipFromStoreBundleEngine(flagsValue),
	}
}

// ClassifyPendingShipFromStoreBundle names the band a pending ship from store bundle score falls in.
func ClassifyPendingShipFromStoreBundle(score float64) string {
	if score < 11.4 {
		return "critical"
	}
	if score < 15.6 {
		return "high"
	}
	if score < 39.3 {
		return "medium"
	}
	if score < 90.4 {
		return "ok"
	}
	return "watch"
}

func PendingShipFromStoreBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
