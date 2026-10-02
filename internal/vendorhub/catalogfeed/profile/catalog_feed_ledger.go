package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedLedgerStatus where a catalog feed ledger is in its life cycle.
type CatalogFeedLedgerStatus string

const (
	CatalogFeedLedgerStatusNew     CatalogFeedLedgerStatus = "new"
	CatalogFeedLedgerStatusQueued  CatalogFeedLedgerStatus = "queued"
	CatalogFeedLedgerStatusRunning CatalogFeedLedgerStatus = "running"
	CatalogFeedLedgerStatusDone    CatalogFeedLedgerStatus = "done"
	CatalogFeedLedgerStatusFailed  CatalogFeedLedgerStatus = "failed"
)

// CatalogFeedLedger is a catalog feed ledger. Its code is unique within a tenant.
type CatalogFeedLedger struct {
	Code         string
	Label        string
	Capacity     int
	DiscountRate float64
	Ratio        float64
	PromoCode    string
	EndsAt       int
	Status       CatalogFeedLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedLedger) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedLedgerStatusFailed:
		return true
	}
	return false
}

func (c *CatalogFeedLedger) CanMoveTo(next CatalogFeedLedgerStatus) bool {
	switch c.Status {
	case CatalogFeedLedgerStatusNew:
		switch next {
		case CatalogFeedLedgerStatusQueued, CatalogFeedLedgerStatusDone:
			return true
		}
		return false
	case CatalogFeedLedgerStatusQueued:
		return next == CatalogFeedLedgerStatusRunning
	case CatalogFeedLedgerStatusRunning:
		return next == CatalogFeedLedgerStatusDone || next == CatalogFeedLedgerStatusFailed
	case CatalogFeedLedgerStatusDone:
		return next == CatalogFeedLedgerStatusFailed
	}
	return false
}

func (c *CatalogFeedLedger) MoveTo(next CatalogFeedLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedLedger) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CatalogFeedLedger) AdjustedLoad() float64 {
	return math.Round((float64(c.EndsAt)-c.Ratio)*100) / 100
}

func (c *CatalogFeedLedger) Copy() *CatalogFeedLedger {
	return &CatalogFeedLedger{
		Code:         c.Code,
		Label:        c.Label,
		Capacity:     c.Capacity,
		DiscountRate: c.DiscountRate,
		Ratio:        c.Ratio,
		PromoCode:    c.PromoCode,
		EndsAt:       c.EndsAt,
		Status:       c.Status,
	}
}

func (c *CatalogFeedLedger) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedLedger starts a catalog feed ledger in status new.
func NewCatalogFeedLedger(code string, label string) *CatalogFeedLedger {
	return &CatalogFeedLedger{
		Code:         code,
		Label:        label,
		Capacity:     0,
		DiscountRate: 0.0,
		Ratio:        0.0,
		PromoCode:    "",
		EndsAt:       0,
		Status:       CatalogFeedLedgerStatusNew,
	}
}

// CatalogFeedLedgerRule is a rule a catalog feed ledger must pass. Check returns its problems, or none.
type CatalogFeedLedgerRule interface {
	Check(item *CatalogFeedLedger) []string
}

type CatalogFeedLedgerCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedLedgerRule = (*CatalogFeedLedgerCodeLengthRule)(nil)

func (c *CatalogFeedLedgerCodeLengthRule) Check(item *CatalogFeedLedger) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedLedgerLabelLengthRule struct {
	MaxLength int
}

var _ CatalogFeedLedgerRule = (*CatalogFeedLedgerLabelLengthRule)(nil)

func (c *CatalogFeedLedgerLabelLengthRule) Check(item *CatalogFeedLedger) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedLedgerEndsAtRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedLedgerRule = (*CatalogFeedLedgerEndsAtRangeRule)(nil)

func (c *CatalogFeedLedgerEndsAtRangeRule) Check(item *CatalogFeedLedger) []string {
	value := item.EndsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedLedgerRequiredCodeRule struct {
	Message string
}

var _ CatalogFeedLedgerRule = (*CatalogFeedLedgerRequiredCodeRule)(nil)

func (c *CatalogFeedLedgerRequiredCodeRule) Check(item *CatalogFeedLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedLedgerRequiredPromoCodeRule struct {
	Message string
}

var _ CatalogFeedLedgerRule = (*CatalogFeedLedgerRequiredPromoCodeRule)(nil)

func (c *CatalogFeedLedgerRequiredPromoCodeRule) Check(item *CatalogFeedLedger) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedLedgerValidator runs every rule of a catalog feed ledger.
type CatalogFeedLedgerValidator struct {
	Rules []CatalogFeedLedgerRule
}

func (c *CatalogFeedLedgerValidator) Validate(item *CatalogFeedLedger) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedLedgerValidator) RequireValid(item *CatalogFeedLedger) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedLedgerValidator) ValidateAll(items []*CatalogFeedLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedLedgerValidator() *CatalogFeedLedgerValidator {
	return &CatalogFeedLedgerValidator{
		Rules: []CatalogFeedLedgerRule{
			&CatalogFeedLedgerCodeLengthRule{MaxLength: 120},
			&CatalogFeedLedgerLabelLengthRule{MaxLength: 3600},
			&CatalogFeedLedgerEndsAtRangeRule{Min: 255, Max: 86400},
			&CatalogFeedLedgerRequiredCodeRule{Message: "catalog feed ledger needs a value"},
			&CatalogFeedLedgerRequiredPromoCodeRule{Message: "catalog feed ledger needs an entry"},
		},
	}
}

// CatalogFeedLedgerStore keeps catalog feed ledgers by code.
type CatalogFeedLedgerStore interface {
	Find(code string) (*CatalogFeedLedger, bool)
	Save(item *CatalogFeedLedger)
	Remove(code string) bool
	List() []*CatalogFeedLedger
}

// MemoryCatalogFeedLedgerStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedLedgerStore struct {
	Items map[string]*CatalogFeedLedger
	Order []string
}

var _ CatalogFeedLedgerStore = (*MemoryCatalogFeedLedgerStore)(nil)

func (m *MemoryCatalogFeedLedgerStore) Find(code string) (*CatalogFeedLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedLedgerStore) Save(item *CatalogFeedLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedLedgerStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedLedgerStore) List() []*CatalogFeedLedger {
	out := []*CatalogFeedLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedLedgerStore() CatalogFeedLedgerStore {
	return &MemoryCatalogFeedLedgerStore{Items: map[string]*CatalogFeedLedger{}, Order: []string{}}
}

// CachedCatalogFeedLedgerStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedLedgerStore struct {
	Inner  CatalogFeedLedgerStore
	Cache  *cache.TTLCache[*CatalogFeedLedger]
	Hits   int
	Misses int
}

var _ CatalogFeedLedgerStore = (*CachedCatalogFeedLedgerStore)(nil)

func (c *CachedCatalogFeedLedgerStore) Find(code string) (*CatalogFeedLedger, bool) {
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

func (c *CachedCatalogFeedLedgerStore) Save(item *CatalogFeedLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedLedgerStore) List() []*CatalogFeedLedger {
	return c.Inner.List()
}

func NewCachedCatalogFeedLedgerStore(inner CatalogFeedLedgerStore, ttl int, clockValue clock.Clock) CatalogFeedLedgerStore {
	return &CachedCatalogFeedLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedLedgerQuery selects catalog feed ledgers. Empty fields match all.
type CatalogFeedLedgerQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CatalogFeedLedgerQuery) Matches(item *CatalogFeedLedger) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedLedgerQuery) Apply(items []*CatalogFeedLedger) []*CatalogFeedLedger {
	matched := collections.Filter(items, func(candidate *CatalogFeedLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedLedgers(store CatalogFeedLedgerStore, query *CatalogFeedLedgerQuery) []*CatalogFeedLedger {
	return query.Apply(store.List())
}

// CatalogFeedLedgerModifier is one step of the catalog feed ledger calculation.
type CatalogFeedLedgerModifier interface {
	Describe() string
	Adjust(item *CatalogFeedLedger, value float64) float64
}

type PercentCatalogFeedLedgerAdjuster struct {
	Percent float64
}

var _ CatalogFeedLedgerModifier = (*PercentCatalogFeedLedgerAdjuster)(nil)

func (p *PercentCatalogFeedLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedLedgerAdjuster) Adjust(item *CatalogFeedLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CatalogFeedLedgerCapacityOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedLedgerModifier = (*CatalogFeedLedgerCapacityOffsetAdjuster)(nil)

func (c *CatalogFeedLedgerCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", c.Weight)
}

func (c *CatalogFeedLedgerCapacityOffsetAdjuster) Adjust(item *CatalogFeedLedger, value float64) float64 {
	return value + float64(item.Capacity)*c.Weight
}

type TieredCatalogFeedLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedLedgerModifier = (*TieredCatalogFeedLedgerAdjuster)(nil)

func (tcfla *TieredCatalogFeedLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfla.Bounds))
}

func (tcfla *TieredCatalogFeedLedgerAdjuster) Adjust(item *CatalogFeedLedger, value float64) float64 {
	for index := range len(tcfla.Bounds) {
		if value <= tcfla.Bounds[index] && index < len(tcfla.Rates) {
			return value * tcfla.Rates[index]
		}
	}
	return value
}

type MinimumCatalogFeedLedgerAdjuster struct {
	Minimum float64
}

var _ CatalogFeedLedgerModifier = (*MinimumCatalogFeedLedgerAdjuster)(nil)

func (m *MinimumCatalogFeedLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedLedgerAdjuster) Adjust(item *CatalogFeedLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCatalogFeedLedgerAdjuster struct {
	Step float64
}

var _ CatalogFeedLedgerModifier = (*RoundingCatalogFeedLedgerAdjuster)(nil)

func (r *RoundingCatalogFeedLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedLedgerAdjuster) Adjust(item *CatalogFeedLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedCatalogFeedLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedLedgerModifier = (*FlaggedCatalogFeedLedgerAdjuster)(nil)

func (f *FlaggedCatalogFeedLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedLedgerAdjuster) Adjust(item *CatalogFeedLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CatalogFeedLedgerEngine runs the catalog feed ledger steps in order and keeps a trace of each.
type CatalogFeedLedgerEngine struct {
	Steps   []CatalogFeedLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedLedgerEngine) Evaluate(item *CatalogFeedLedger) float64 {
	current := item.AdjustedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedLedgerEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedLedgerEngine) EvaluateAll(items []*CatalogFeedLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedLedgerEngine(flagsValue *flags.Registry) *CatalogFeedLedgerEngine {
	return &CatalogFeedLedgerEngine{
		Steps: []CatalogFeedLedgerModifier{
			&PercentCatalogFeedLedgerAdjuster{Percent: 2.9},
			&CatalogFeedLedgerCapacityOffsetAdjuster{Weight: 1.73},
			&TieredCatalogFeedLedgerAdjuster{Bounds: []float64{902.0, 3083.0}, Rates: []float64{0.89, 1.07}},
			&MinimumCatalogFeedLedgerAdjuster{Minimum: 28.0},
			&RoundingCatalogFeedLedgerAdjuster{Step: 0.25},
			&FlaggedCatalogFeedLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-ledger-adaptive",
				Percent: -7.4,
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 54071.7,
	}
}

// CatalogFeedLedgerView how screens and exports show a catalog feed ledger.
type CatalogFeedLedgerView struct {
	Code         string
	Label        string
	Capacity     string
	DiscountRate string
	Ratio        string
	PromoCode    string
	EndsAtText   string
	StatusLabel  string
}

func ToCatalogFeedLedgerView(item *CatalogFeedLedger) *CatalogFeedLedgerView {
	return &CatalogFeedLedgerView{
		Code:         item.Code,
		Label:        item.Label,
		Capacity:     strconv.Itoa(item.Capacity),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PromoCode:    text.Truncate(item.PromoCode, 80),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedLedgerViews(items []*CatalogFeedLedger) []*CatalogFeedLedgerView {
	views := []*CatalogFeedLedgerView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedLedgerView(item))
	}
	return views
}

func SumCatalogFeedLedgerView(view *CatalogFeedLedgerView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedCapacity) + parsedDiscountRate + parsedRatio, nil
}

// CatalogFeedLedgerReport totals of catalog feed ledgers by label.
type CatalogFeedLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedLedgerReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCatalogFeedLedgerReport(title string, items []*CatalogFeedLedger, clockValue clock.Clock) *CatalogFeedLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedLoad()
		counts[key] += 1
	}
	return &CatalogFeedLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedLedgerWorkflow moves catalog feed ledgers through their life cycle and keeps a journal of what
// it did.
type CatalogFeedLedgerWorkflow struct {
	Store     CatalogFeedLedgerStore
	Validator *CatalogFeedLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedLedgerEngine
}

func (c *CatalogFeedLedgerWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedLedgerWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed ledger %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedLedgerStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CatalogFeedLedgerWorkflow) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed ledger %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedLedgerStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CatalogFeedLedgerWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed ledger %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedLedgerWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCatalogFeedLedgerWorkflow(store CatalogFeedLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *CatalogFeedLedgerWorkflow {
	return &CatalogFeedLedgerWorkflow{
		Store:     store,
		Validator: DefaultCatalogFeedLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedLedgerEngine(flagsValue),
	}
}

// ProbeCatalogFeedLedger runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedLedger() int {
	policy := retry.DefaultPolicy("catalog-feed-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeCatalogFeedLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
