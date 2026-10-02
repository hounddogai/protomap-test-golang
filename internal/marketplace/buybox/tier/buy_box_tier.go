// Package tier holds the buy box tier records of marketplace's buy box work, and the rules, stores, and
// calculations around them.
package tier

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

// BuyBoxTierStatus where a buy box tier is in its life cycle.
type BuyBoxTierStatus string

const (
	BuyBoxTierStatusIdle     BuyBoxTierStatus = "idle"
	BuyBoxTierStatusWarming  BuyBoxTierStatus = "warming"
	BuyBoxTierStatusReady    BuyBoxTierStatus = "ready"
	BuyBoxTierStatusDraining BuyBoxTierStatus = "draining"
	BuyBoxTierStatusStopped  BuyBoxTierStatus = "stopped"
)

// BuyBoxTier is a buy box tier. Its code is unique within a tenant.
type BuyBoxTier struct {
	Code      string
	Title     string
	ShelfCode string
	Capacity  int
	Priority  int
	Status    BuyBoxTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxTier) IsTerminal() bool {
	switch b.Status {
	case BuyBoxTierStatusStopped:
		return true
	}
	return false
}

func (b *BuyBoxTier) CanMoveTo(next BuyBoxTierStatus) bool {
	switch b.Status {
	case BuyBoxTierStatusIdle:
		return next == BuyBoxTierStatusReady
	case BuyBoxTierStatusWarming:
		return next == BuyBoxTierStatusReady || next == BuyBoxTierStatusStopped
	case BuyBoxTierStatusReady:
		switch next {
		case BuyBoxTierStatusStopped:
			return true
		}
		return false
	case BuyBoxTierStatusDraining:
		return next == BuyBoxTierStatusStopped
	}
	return false
}

func (b *BuyBoxTier) MoveTo(next BuyBoxTierStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box tier %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxTier) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Title)
}

func (b *BuyBoxTier) NetTotal() float64 {
	return math.Round((float64(b.Capacity)-float64(b.Priority))*100) / 100
}

func (b *BuyBoxTier) Copy() *BuyBoxTier {
	return &BuyBoxTier{
		Code:      b.Code,
		Title:     b.Title,
		ShelfCode: b.ShelfCode,
		Capacity:  b.Capacity,
		Priority:  b.Priority,
		Status:    b.Status,
	}
}

func (b *BuyBoxTier) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBuyBoxTier starts a buy box tier in status idle.
func NewBuyBoxTier(code string, title string) *BuyBoxTier {
	return &BuyBoxTier{
		Code:      code,
		Title:     title,
		ShelfCode: "",
		Capacity:  0,
		Priority:  0,
		Status:    BuyBoxTierStatusIdle,
	}
}

// BuyBoxTierRule is a rule a buy box tier must pass. Check returns its problems, or none.
type BuyBoxTierRule interface {
	Check(item *BuyBoxTier) []string
}

type BuyBoxTierTitleLengthRule struct {
	MaxLength int
}

var _ BuyBoxTierRule = (*BuyBoxTierTitleLengthRule)(nil)

func (b *BuyBoxTierTitleLengthRule) Check(item *BuyBoxTier) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxTierShelfCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxTierRule = (*BuyBoxTierShelfCodeLengthRule)(nil)

func (b *BuyBoxTierShelfCodeLengthRule) Check(item *BuyBoxTier) []string {
	size := len(item.ShelfCode)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxTierRequiredCodeRule struct {
	Message string
}

var _ BuyBoxTierRule = (*BuyBoxTierRequiredCodeRule)(nil)

func (b *BuyBoxTierRequiredCodeRule) Check(item *BuyBoxTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxTierCodePrefixRule struct {
	Prefix string
}

var _ BuyBoxTierRule = (*BuyBoxTierCodePrefixRule)(nil)

func (b *BuyBoxTierCodePrefixRule) Check(item *BuyBoxTier) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BuyBoxTierCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxTierRule = (*BuyBoxTierCodeLengthRule)(nil)

func (b *BuyBoxTierCodeLengthRule) Check(item *BuyBoxTier) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxTierAllowedShelfCodeRule struct {
	Allowed []string
}

var _ BuyBoxTierRule = (*BuyBoxTierAllowedShelfCodeRule)(nil)

func (b *BuyBoxTierAllowedShelfCodeRule) Check(item *BuyBoxTier) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is expired", item.ShelfCode)}
	}
	return []string{}
}

// BuyBoxTierValidator runs every rule of a buy box tier.
type BuyBoxTierValidator struct {
	Rules []BuyBoxTierRule
}

func (b *BuyBoxTierValidator) Validate(item *BuyBoxTier) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxTierValidator) RequireValid(item *BuyBoxTier) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxTierValidator) ValidateAll(items []*BuyBoxTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxTierValidator() *BuyBoxTierValidator {
	return &BuyBoxTierValidator{
		Rules: []BuyBoxTierRule{
			&BuyBoxTierTitleLengthRule{MaxLength: 3600},
			&BuyBoxTierShelfCodeLengthRule{MaxLength: 255},
			&BuyBoxTierRequiredCodeRule{Message: "buy box tier needs a value"},
			&BuyBoxTierCodePrefixRule{Prefix: "REF"},
			&BuyBoxTierCodeLengthRule{MaxLength: 86400},
			&BuyBoxTierAllowedShelfCodeRule{Allowed: []string{"legacy", "rolling"}},
		},
	}
}

// BuyBoxTierStore keeps buy box tiers by code.
type BuyBoxTierStore interface {
	Find(code string) (*BuyBoxTier, bool)
	Save(item *BuyBoxTier)
	Remove(code string) bool
	List() []*BuyBoxTier
}

// MemoryBuyBoxTierStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxTierStore struct {
	Items map[string]*BuyBoxTier
	Order []string
}

var _ BuyBoxTierStore = (*MemoryBuyBoxTierStore)(nil)

func (m *MemoryBuyBoxTierStore) Find(code string) (*BuyBoxTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxTierStore) Save(item *BuyBoxTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxTierStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxTierStore) List() []*BuyBoxTier {
	out := []*BuyBoxTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxTierStore() BuyBoxTierStore {
	return &MemoryBuyBoxTierStore{Items: map[string]*BuyBoxTier{}, Order: []string{}}
}

// CachedBuyBoxTierStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxTierStore struct {
	Inner  BuyBoxTierStore
	Cache  *cache.TTLCache[*BuyBoxTier]
	Hits   int
	Misses int
}

var _ BuyBoxTierStore = (*CachedBuyBoxTierStore)(nil)

func (c *CachedBuyBoxTierStore) Find(code string) (*BuyBoxTier, bool) {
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

func (c *CachedBuyBoxTierStore) Save(item *BuyBoxTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxTierStore) List() []*BuyBoxTier {
	return c.Inner.List()
}

func NewCachedBuyBoxTierStore(inner BuyBoxTierStore, ttl int, clockValue clock.Clock) BuyBoxTierStore {
	return &CachedBuyBoxTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxTier](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxTierQuery selects buy box tiers. Empty fields match all.
type BuyBoxTierQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (b *BuyBoxTierQuery) Matches(item *BuyBoxTier) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.Priority < b.MinPriority {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxTierQuery) Apply(items []*BuyBoxTier) []*BuyBoxTier {
	matched := collections.Filter(items, func(candidate *BuyBoxTier) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxTiers(store BuyBoxTierStore, query *BuyBoxTierQuery) []*BuyBoxTier {
	return query.Apply(store.List())
}

// BuyBoxTierModifier is one step of the buy box tier calculation.
type BuyBoxTierModifier interface {
	Describe() string
	Adjust(item *BuyBoxTier, value float64) float64
}

type MinimumBuyBoxTierAdjuster struct {
	Minimum float64
}

var _ BuyBoxTierModifier = (*MinimumBuyBoxTierAdjuster)(nil)

func (m *MinimumBuyBoxTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxTierAdjuster) Adjust(item *BuyBoxTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedBuyBoxTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxTierModifier = (*FlaggedBuyBoxTierAdjuster)(nil)

func (f *FlaggedBuyBoxTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxTierAdjuster) Adjust(item *BuyBoxTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapBuyBoxTierAdjuster struct {
	Cap float64
}

var _ BuyBoxTierModifier = (*CapBuyBoxTierAdjuster)(nil)

func (c *CapBuyBoxTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxTierAdjuster) Adjust(item *BuyBoxTier, value float64) float64 {
	return min(value, c.Cap)
}

type TieredBuyBoxTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxTierModifier = (*TieredBuyBoxTierAdjuster)(nil)

func (tbbta *TieredBuyBoxTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbta.Bounds))
}

func (tbbta *TieredBuyBoxTierAdjuster) Adjust(item *BuyBoxTier, value float64) float64 {
	for index := range len(tbbta.Bounds) {
		if value <= tbbta.Bounds[index] && index < len(tbbta.Rates) {
			return value * tbbta.Rates[index]
		}
	}
	return value
}

// BuyBoxTierEngine runs the buy box tier steps in order and keeps a trace of each.
type BuyBoxTierEngine struct {
	Steps   []BuyBoxTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxTierEngine) Run(item *BuyBoxTier) float64 {
	current := item.NetTotal()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxTierEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxTierEngine) EvaluateAll(items []*BuyBoxTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBuyBoxTierEngine(flagsValue *flags.Registry) *BuyBoxTierEngine {
	return &BuyBoxTierEngine{
		Steps: []BuyBoxTierModifier{
			&MinimumBuyBoxTierAdjuster{Minimum: 46.8},
			&FlaggedBuyBoxTierAdjuster{Flags: flagsValue, Flag: "buy-box-tier-primary", Percent: -0.3},
			&CapBuyBoxTierAdjuster{Cap: 25360.0},
			&TieredBuyBoxTierAdjuster{
				Bounds: []float64{2580.0, 4211.0, 5823.0},
				Rates:  []float64{1.1, 1.08, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 10389.9,
	}
}

// BuyBoxTierView how screens and exports show a buy box tier.
type BuyBoxTierView struct {
	Code        string
	Title       string
	ShelfCode   string
	Capacity    string
	Priority    string
	StatusLabel string
}

func ToBuyBoxTierView(item *BuyBoxTier) *BuyBoxTierView {
	return &BuyBoxTierView{
		Code:        text.Truncate(item.Code, 120),
		Title:       text.Truncate(item.Title, 80),
		ShelfCode:   text.Truncate(item.ShelfCode, 40),
		Capacity:    strconv.Itoa(item.Capacity),
		Priority:    strconv.Itoa(item.Priority),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxTierViews(items []*BuyBoxTier) []*BuyBoxTierView {
	views := []*BuyBoxTierView{}
	for _, item := range items {
		views = append(views, ToBuyBoxTierView(item))
	}
	return views
}

func SumBuyBoxTierView(view *BuyBoxTierView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedPriority), nil
}

// BuyBoxTierReport totals of buy box tiers by title.
type BuyBoxTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxTierReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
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

func BuildBuyBoxTierReport(title string, items []*BuyBoxTier, clockValue clock.Clock) *BuyBoxTierReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &BuyBoxTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxTierService moves buy box tiers through their life cycle and keeps a journal of what it did.
type BuyBoxTierService struct {
	Store     BuyBoxTierStore
	Validator *BuyBoxTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BuyBoxTierEngine
}

func (b *BuyBoxTierService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BuyBoxTierService) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box tier %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BuyBoxTierStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (b *BuyBoxTierService) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box tier %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BuyBoxTierStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (b *BuyBoxTierService) Score(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("buy box tier %v not found", code)
	}
	result := b.Engine.Run(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BuyBoxTierService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBuyBoxTierService(store BuyBoxTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *BuyBoxTierService {
	return &BuyBoxTierService{
		Store:     store,
		Validator: DefaultBuyBoxTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBuyBoxTierEngine(flagsValue),
	}
}

// BuyBoxTierBudgetFit counts how many amounts fit in a budget of 12886.0, in order.
func BuyBoxTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 12886.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBuyBoxTier names the band a buy box tier score falls in.
func ClassifyBuyBoxTier(score float64) string {
	if score < 7.4 {
		return "elevated"
	}
	if score < 9.8 {
		return "minimal"
	}
	if score < 35.0 {
		return "high"
	}
	return "medium"
}

func BuyBoxTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func BuyBoxTierBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
