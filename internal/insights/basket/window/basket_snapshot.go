package window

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

// BasketSnapshotStatus where a basket snapshot is in its life cycle.
type BasketSnapshotStatus string

const (
	BasketSnapshotStatusNew     BasketSnapshotStatus = "new"
	BasketSnapshotStatusQueued  BasketSnapshotStatus = "queued"
	BasketSnapshotStatusRunning BasketSnapshotStatus = "running"
	BasketSnapshotStatusDone    BasketSnapshotStatus = "done"
	BasketSnapshotStatusFailed  BasketSnapshotStatus = "failed"
)

// BasketSnapshot is the record of a basket snapshot and its current status.
type BasketSnapshot struct {
	Code     string
	Name     string
	Capacity int
	Currency string
	Notes    string
	Locale   string
	Cost     float64
	Revision int
	Sequence int
	Rate     float64
	Status   BasketSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketSnapshot) IsTerminal() bool {
	switch b.Status {
	case BasketSnapshotStatusFailed:
		return true
	}
	return false
}

func (b *BasketSnapshot) CanMoveTo(next BasketSnapshotStatus) bool {
	switch b.Status {
	case BasketSnapshotStatusNew:
		return next == BasketSnapshotStatusQueued
	case BasketSnapshotStatusQueued:
		return next == BasketSnapshotStatusDone
	case BasketSnapshotStatusRunning:
		return next == BasketSnapshotStatusFailed
	case BasketSnapshotStatusDone:
		switch next {
		case BasketSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BasketSnapshot) MoveTo(next BasketSnapshotStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket snapshot %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Revision += 1
	return nil
}

func (b *BasketSnapshot) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Name)
}

func (b *BasketSnapshot) AdjustedExposure() float64 {
	return math.Round((float64(b.Sequence)+b.Cost)*100) / 100
}

func (b *BasketSnapshot) Copy() *BasketSnapshot {
	return &BasketSnapshot{
		Code:     b.Code,
		Name:     b.Name,
		Capacity: b.Capacity,
		Currency: b.Currency,
		Notes:    b.Notes,
		Locale:   b.Locale,
		Cost:     b.Cost,
		Revision: b.Revision,
		Sequence: b.Sequence,
		Rate:     b.Rate,
		Status:   b.Status,
	}
}

func (b *BasketSnapshot) GroupKey() string {
	return text.Normalize(b.Locale)
}

// NewBasketSnapshot starts a basket snapshot in status new.
func NewBasketSnapshot(code string, name string) *BasketSnapshot {
	return &BasketSnapshot{
		Code:     code,
		Name:     name,
		Capacity: 0,
		Currency: "",
		Notes:    "",
		Locale:   "",
		Cost:     0.0,
		Revision: 0,
		Sequence: 0,
		Rate:     0.0,
		Status:   BasketSnapshotStatusNew,
	}
}

// BasketSnapshotRule is a rule a basket snapshot must pass. Check returns its problems, or none.
type BasketSnapshotRule interface {
	Check(item *BasketSnapshot) []string
}

type BasketSnapshotNameLengthRule struct {
	MaxLength int
}

var _ BasketSnapshotRule = (*BasketSnapshotNameLengthRule)(nil)

func (b *BasketSnapshotNameLengthRule) Check(item *BasketSnapshot) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketSnapshotCurrencyLengthRule struct {
	MaxLength int
}

var _ BasketSnapshotRule = (*BasketSnapshotCurrencyLengthRule)(nil)

func (b *BasketSnapshotCurrencyLengthRule) Check(item *BasketSnapshot) []string {
	size := len(item.Currency)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketSnapshotRequiredCodeRule struct {
	Message string
}

var _ BasketSnapshotRule = (*BasketSnapshotRequiredCodeRule)(nil)

func (b *BasketSnapshotRequiredCodeRule) Check(item *BasketSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketSnapshotRequiredCurrencyRule struct {
	Message string
}

var _ BasketSnapshotRule = (*BasketSnapshotRequiredCurrencyRule)(nil)

func (b *BasketSnapshotRequiredCurrencyRule) Check(item *BasketSnapshot) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketSnapshotValidator runs every rule of a basket snapshot.
type BasketSnapshotValidator struct {
	Rules []BasketSnapshotRule
}

func (b *BasketSnapshotValidator) Validate(item *BasketSnapshot) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (b *BasketSnapshotValidator) RequireValid(item *BasketSnapshot) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketSnapshotValidator) ValidateAll(items []*BasketSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketSnapshotValidator() *BasketSnapshotValidator {
	return &BasketSnapshotValidator{
		Rules: []BasketSnapshotRule{
			&BasketSnapshotNameLengthRule{MaxLength: 80},
			&BasketSnapshotCurrencyLengthRule{MaxLength: 16},
			&BasketSnapshotRequiredCodeRule{Message: "basket snapshot needs this field"},
			&BasketSnapshotRequiredCurrencyRule{Message: "basket snapshot needs a value"},
		},
	}
}

// BasketSnapshotStore keeps basket snapshots by code.
type BasketSnapshotStore interface {
	Find(code string) (*BasketSnapshot, bool)
	Save(item *BasketSnapshot)
	Remove(code string) bool
	List() []*BasketSnapshot
}

// MemoryBasketSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryBasketSnapshotStore struct {
	Items map[string]*BasketSnapshot
	Order []string
}

var _ BasketSnapshotStore = (*MemoryBasketSnapshotStore)(nil)

func (m *MemoryBasketSnapshotStore) Find(code string) (*BasketSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketSnapshotStore) Save(item *BasketSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketSnapshotStore) Remove(code string) bool {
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

func (m *MemoryBasketSnapshotStore) List() []*BasketSnapshot {
	out := []*BasketSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketSnapshotStore() BasketSnapshotStore {
	return &MemoryBasketSnapshotStore{Items: map[string]*BasketSnapshot{}, Order: []string{}}
}

// CachedBasketSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedBasketSnapshotStore struct {
	Inner  BasketSnapshotStore
	Cache  *cache.TTLCache[*BasketSnapshot]
	Hits   int
	Misses int
}

var _ BasketSnapshotStore = (*CachedBasketSnapshotStore)(nil)

func (c *CachedBasketSnapshotStore) Find(code string) (*BasketSnapshot, bool) {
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

func (c *CachedBasketSnapshotStore) Save(item *BasketSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketSnapshotStore) List() []*BasketSnapshot {
	return c.Inner.List()
}

func NewCachedBasketSnapshotStore(inner BasketSnapshotStore, ttl int, clockValue clock.Clock) BasketSnapshotStore {
	return &CachedBasketSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketSnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketSnapshotQuery selects basket snapshots. Empty fields match all.
type BasketSnapshotQuery struct {
	Locale      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (b *BasketSnapshotQuery) Matches(item *BasketSnapshot) bool {
	if b.Locale != "" && text.Normalize(item.Locale) != text.Normalize(b.Locale) {
		return false
	}
	if item.Capacity < b.MinCapacity {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketSnapshotQuery) Apply(items []*BasketSnapshot) []*BasketSnapshot {
	matched := collections.Filter(items, func(candidate *BasketSnapshot) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketSnapshots(store BasketSnapshotStore, query *BasketSnapshotQuery) []*BasketSnapshot {
	return query.Apply(store.List())
}

// BasketSnapshotFactor is one step of the basket snapshot calculation.
type BasketSnapshotFactor interface {
	Describe() string
	Adjust(item *BasketSnapshot, value float64) float64
}

type RoundingBasketSnapshotAdjuster struct {
	Step float64
}

var _ BasketSnapshotFactor = (*RoundingBasketSnapshotAdjuster)(nil)

func (r *RoundingBasketSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketSnapshotAdjuster) Adjust(item *BasketSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentBasketSnapshotAdjuster struct {
	Percent float64
}

var _ BasketSnapshotFactor = (*PercentBasketSnapshotAdjuster)(nil)

func (p *PercentBasketSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketSnapshotAdjuster) Adjust(item *BasketSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedBasketSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketSnapshotFactor = (*FlaggedBasketSnapshotAdjuster)(nil)

func (f *FlaggedBasketSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketSnapshotAdjuster) Adjust(item *BasketSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// BasketSnapshotEngine runs the basket snapshot steps in order and keeps a trace of each.
type BasketSnapshotEngine struct {
	Steps   []BasketSnapshotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketSnapshotEngine) Run(item *BasketSnapshot) float64 {
	current := item.AdjustedExposure()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketSnapshotEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketSnapshotEngine) EvaluateAll(items []*BasketSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBasketSnapshotEngine(flagsValue *flags.Registry) *BasketSnapshotEngine {
	return &BasketSnapshotEngine{
		Steps: []BasketSnapshotFactor{
			&RoundingBasketSnapshotAdjuster{Step: 1.0},
			&PercentBasketSnapshotAdjuster{Percent: -8.1},
			&FlaggedBasketSnapshotAdjuster{Flags: flagsValue, Flag: "basket-snapshot-regional", Percent: -0.1},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 88392.0,
	}
}

// BasketSnapshotView how screens and exports show a basket snapshot.
type BasketSnapshotView struct {
	Code         string
	Name         string
	CapacityText string
	Currency     string
	Notes        string
	Locale       string
	CostText     string
	Revision     string
	Sequence     string
	RateText     string
	StatusLabel  string
}

func ToBasketSnapshotView(item *BasketSnapshot) *BasketSnapshotView {
	return &BasketSnapshotView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		CapacityText: strconv.Itoa(item.Capacity),
		Currency:     item.Currency,
		Notes:        text.Truncate(item.Notes, 40),
		Locale:       item.Locale,
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Revision:     strconv.Itoa(item.Revision),
		Sequence:     strconv.Itoa(item.Sequence),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBasketSnapshotViews(items []*BasketSnapshot) []*BasketSnapshotView {
	views := []*BasketSnapshotView{}
	for _, item := range items {
		views = append(views, ToBasketSnapshotView(item))
	}
	return views
}

func SumBasketSnapshotView(view *BasketSnapshotView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedCapacity) + parsedCost + float64(parsedRevision), nil
}

// BasketSnapshotReport totals of basket snapshots by locale.
type BasketSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketSnapshotReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketSnapshotReport(title string, items []*BasketSnapshot, clockValue clock.Clock) *BasketSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &BasketSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BasketSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyBasketSnapshot names the band a basket snapshot score falls in.
func ClassifyBasketSnapshot(score float64) string {
	if score < 48.4 {
		return "watch"
	}
	if score < 93.9 {
		return "medium"
	}
	if score < 97.0 {
		return "critical"
	}
	return "ok"
}

// BasketSnapshotBudgetFit counts how many amounts fit in a budget of 6309.0, in order.
func BasketSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 6309.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
