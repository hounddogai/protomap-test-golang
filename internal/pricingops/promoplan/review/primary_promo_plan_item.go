package review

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

// PrimaryPromoPlanItemStatus where a primary promo plan item is in its life cycle.
type PrimaryPromoPlanItemStatus string

const (
	PrimaryPromoPlanItemStatusOpen     PrimaryPromoPlanItemStatus = "open"
	PrimaryPromoPlanItemStatusInReview PrimaryPromoPlanItemStatus = "in_review"
	PrimaryPromoPlanItemStatusResolved PrimaryPromoPlanItemStatus = "resolved"
	PrimaryPromoPlanItemStatusReopened PrimaryPromoPlanItemStatus = "reopened"
	PrimaryPromoPlanItemStatusArchived PrimaryPromoPlanItemStatus = "archived"
)

// PrimaryPromoPlanItem is a primary promo plan item as the promo plan team keeps it.
type PrimaryPromoPlanItem struct {
	Code         string
	Label        string
	Name         string
	Pinned       bool
	ContactEmail string
	PackSize     int
	Ratio        float64
	Ceiling      float64
	EndsAt       int
	Status       PrimaryPromoPlanItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPromoPlanItem) IsTerminal() bool {
	switch p.Status {
	case PrimaryPromoPlanItemStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryPromoPlanItem) CanMoveTo(next PrimaryPromoPlanItemStatus) bool {
	switch p.Status {
	case PrimaryPromoPlanItemStatusOpen:
		switch next {
		case PrimaryPromoPlanItemStatusReopened, PrimaryPromoPlanItemStatusArchived:
			return true
		}
		return false
	case PrimaryPromoPlanItemStatusInReview:
		return next == PrimaryPromoPlanItemStatusArchived
	case PrimaryPromoPlanItemStatusResolved:
		return next == PrimaryPromoPlanItemStatusArchived
	case PrimaryPromoPlanItemStatusReopened:
		return next == PrimaryPromoPlanItemStatusArchived
	}
	return false
}

func (p *PrimaryPromoPlanItem) MoveTo(next PrimaryPromoPlanItemStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary promo plan item %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryPromoPlanItem) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "primary promo plan item", p.Code)
}

func (p *PrimaryPromoPlanItem) AdjustedTotal() float64 {
	return math.Round(float64(p.PackSize)*p.Ceiling*100) / 100
}

func (p *PrimaryPromoPlanItem) Copy() *PrimaryPromoPlanItem {
	return &PrimaryPromoPlanItem{
		Code:         p.Code,
		Label:        p.Label,
		Name:         p.Name,
		Pinned:       p.Pinned,
		ContactEmail: p.ContactEmail,
		PackSize:     p.PackSize,
		Ratio:        p.Ratio,
		Ceiling:      p.Ceiling,
		EndsAt:       p.EndsAt,
		Status:       p.Status,
	}
}

func (p *PrimaryPromoPlanItem) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryPromoPlanItem starts a primary promo plan item in status open.
func NewPrimaryPromoPlanItem(code string, label string) *PrimaryPromoPlanItem {
	return &PrimaryPromoPlanItem{
		Code:         code,
		Label:        label,
		Name:         "",
		Pinned:       false,
		ContactEmail: "",
		PackSize:     0,
		Ratio:        0.0,
		Ceiling:      0.0,
		EndsAt:       0,
		Status:       PrimaryPromoPlanItemStatusOpen,
	}
}

// PrimaryPromoPlanItemRule is a rule a primary promo plan item must pass. Check returns its problems, or
// none.
type PrimaryPromoPlanItemRule interface {
	Check(item *PrimaryPromoPlanItem) []string
}

type PrimaryPromoPlanItemRequiredCodeRule struct {
	Message string
}

var _ PrimaryPromoPlanItemRule = (*PrimaryPromoPlanItemRequiredCodeRule)(nil)

func (p *PrimaryPromoPlanItemRequiredCodeRule) Check(item *PrimaryPromoPlanItem) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPromoPlanItemRequiredNameRule struct {
	Message string
}

var _ PrimaryPromoPlanItemRule = (*PrimaryPromoPlanItemRequiredNameRule)(nil)

func (p *PrimaryPromoPlanItemRequiredNameRule) Check(item *PrimaryPromoPlanItem) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPromoPlanItemCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryPromoPlanItemRule = (*PrimaryPromoPlanItemCodeLengthRule)(nil)

func (p *PrimaryPromoPlanItemCodeLengthRule) Check(item *PrimaryPromoPlanItem) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPromoPlanItemLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryPromoPlanItemRule = (*PrimaryPromoPlanItemLabelLengthRule)(nil)

func (p *PrimaryPromoPlanItemLabelLengthRule) Check(item *PrimaryPromoPlanItem) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPromoPlanItemAllowedContactEmailRule struct {
	Allowed []string
}

var _ PrimaryPromoPlanItemRule = (*PrimaryPromoPlanItemAllowedContactEmailRule)(nil)

func (p *PrimaryPromoPlanItemAllowedContactEmailRule) Check(item *PrimaryPromoPlanItem) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is duplicated", item.ContactEmail)}
	}
	return []string{}
}

type PrimaryPromoPlanItemCodePrefixRule struct {
	Prefix string
}

var _ PrimaryPromoPlanItemRule = (*PrimaryPromoPlanItemCodePrefixRule)(nil)

func (p *PrimaryPromoPlanItemCodePrefixRule) Check(item *PrimaryPromoPlanItem) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PrimaryPromoPlanItemValidator runs every rule of a primary promo plan item.
type PrimaryPromoPlanItemValidator struct {
	Rules []PrimaryPromoPlanItemRule
}

func (p *PrimaryPromoPlanItemValidator) Validate(item *PrimaryPromoPlanItem) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryPromoPlanItemValidator) RequireValid(item *PrimaryPromoPlanItem) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPromoPlanItemValidator) ValidateAll(items []*PrimaryPromoPlanItem) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPromoPlanItemValidator() *PrimaryPromoPlanItemValidator {
	return &PrimaryPromoPlanItemValidator{
		Rules: []PrimaryPromoPlanItemRule{
			&PrimaryPromoPlanItemRequiredCodeRule{Message: "primary promo plan item needs this field"},
			&PrimaryPromoPlanItemRequiredNameRule{Message: "primary promo plan item needs an entry"},
			&PrimaryPromoPlanItemCodeLengthRule{MaxLength: 255},
			&PrimaryPromoPlanItemLabelLengthRule{MaxLength: 1000},
			&PrimaryPromoPlanItemAllowedContactEmailRule{Allowed: []string{"weighted"}},
			&PrimaryPromoPlanItemCodePrefixRule{Prefix: "REF"},
		},
	}
}

// PrimaryPromoPlanItemStore keeps primary promo plan items by code.
type PrimaryPromoPlanItemStore interface {
	Find(code string) (*PrimaryPromoPlanItem, bool)
	Save(item *PrimaryPromoPlanItem)
	Remove(code string) bool
	List() []*PrimaryPromoPlanItem
}

// MemoryPrimaryPromoPlanItemStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPromoPlanItemStore struct {
	Items map[string]*PrimaryPromoPlanItem
	Order []string
}

var _ PrimaryPromoPlanItemStore = (*MemoryPrimaryPromoPlanItemStore)(nil)

func (m *MemoryPrimaryPromoPlanItemStore) Find(code string) (*PrimaryPromoPlanItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPromoPlanItemStore) Save(item *PrimaryPromoPlanItem) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPromoPlanItemStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPromoPlanItemStore) List() []*PrimaryPromoPlanItem {
	out := []*PrimaryPromoPlanItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPromoPlanItemStore() PrimaryPromoPlanItemStore {
	return &MemoryPrimaryPromoPlanItemStore{Items: map[string]*PrimaryPromoPlanItem{}, Order: []string{}}
}

// CachedPrimaryPromoPlanItemStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPromoPlanItemStore struct {
	Inner  PrimaryPromoPlanItemStore
	Cache  *cache.TTLCache[*PrimaryPromoPlanItem]
	Hits   int
	Misses int
}

var _ PrimaryPromoPlanItemStore = (*CachedPrimaryPromoPlanItemStore)(nil)

func (c *CachedPrimaryPromoPlanItemStore) Find(code string) (*PrimaryPromoPlanItem, bool) {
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

func (c *CachedPrimaryPromoPlanItemStore) Save(item *PrimaryPromoPlanItem) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPromoPlanItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPromoPlanItemStore) List() []*PrimaryPromoPlanItem {
	return c.Inner.List()
}

func NewCachedPrimaryPromoPlanItemStore(inner PrimaryPromoPlanItemStore, ttl int, clockValue clock.Clock) PrimaryPromoPlanItemStore {
	return &CachedPrimaryPromoPlanItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPromoPlanItem](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPromoPlanItemQuery selects primary promo plan items. Empty fields match all.
type PrimaryPromoPlanItemQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PrimaryPromoPlanItemQuery) Matches(item *PrimaryPromoPlanItem) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPromoPlanItemQuery) Apply(items []*PrimaryPromoPlanItem) []*PrimaryPromoPlanItem {
	matched := collections.Filter(items, func(candidate *PrimaryPromoPlanItem) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPromoPlanItems(store PrimaryPromoPlanItemStore, query *PrimaryPromoPlanItemQuery) []*PrimaryPromoPlanItem {
	return query.Apply(store.List())
}

// PrimaryPromoPlanItemAdjuster is one step of the primary promo plan item calculation.
type PrimaryPromoPlanItemAdjuster interface {
	Describe() string
	Adjust(item *PrimaryPromoPlanItem, value float64) float64
}

type RoundingPrimaryPromoPlanItemAdjuster struct {
	Step float64
}

var _ PrimaryPromoPlanItemAdjuster = (*RoundingPrimaryPromoPlanItemAdjuster)(nil)

func (r *RoundingPrimaryPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryPromoPlanItemAdjuster) Adjust(item *PrimaryPromoPlanItem, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPrimaryPromoPlanItemAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryPromoPlanItemAdjuster = (*TieredPrimaryPromoPlanItemAdjuster)(nil)

func (tpppia *TieredPrimaryPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpppia.Bounds))
}

func (tpppia *TieredPrimaryPromoPlanItemAdjuster) Adjust(item *PrimaryPromoPlanItem, value float64) float64 {
	for index := range len(tpppia.Bounds) {
		if value <= tpppia.Bounds[index] && index < len(tpppia.Rates) {
			return value * tpppia.Rates[index]
		}
	}
	return value
}

type PercentPrimaryPromoPlanItemAdjuster struct {
	Percent float64
}

var _ PrimaryPromoPlanItemAdjuster = (*PercentPrimaryPromoPlanItemAdjuster)(nil)

func (p *PercentPrimaryPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryPromoPlanItemAdjuster) Adjust(item *PrimaryPromoPlanItem, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPrimaryPromoPlanItemAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryPromoPlanItemAdjuster = (*FlaggedPrimaryPromoPlanItemAdjuster)(nil)

func (f *FlaggedPrimaryPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryPromoPlanItemAdjuster) Adjust(item *PrimaryPromoPlanItem, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelPrimaryPromoPlanItemAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryPromoPlanItemAdjuster = (*LabelPrimaryPromoPlanItemAdjuster)(nil)

func (l *LabelPrimaryPromoPlanItemAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPrimaryPromoPlanItemAdjuster) Adjust(item *PrimaryPromoPlanItem, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPrimaryPromoPlanItemAdjuster struct {
	Cap float64
}

var _ PrimaryPromoPlanItemAdjuster = (*CapPrimaryPromoPlanItemAdjuster)(nil)

func (c *CapPrimaryPromoPlanItemAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryPromoPlanItemAdjuster) Adjust(item *PrimaryPromoPlanItem, value float64) float64 {
	return min(value, c.Cap)
}

// PrimaryPromoPlanItemEngine runs the primary promo plan item steps in order and keeps a trace of each.
type PrimaryPromoPlanItemEngine struct {
	Steps   []PrimaryPromoPlanItemAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPromoPlanItemEngine) Compute(item *PrimaryPromoPlanItem) float64 {
	current := item.AdjustedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryPromoPlanItemEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPromoPlanItemEngine) EvaluateAll(items []*PrimaryPromoPlanItem) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPrimaryPromoPlanItemEngine(flagsValue *flags.Registry) *PrimaryPromoPlanItemEngine {
	return &PrimaryPromoPlanItemEngine{
		Steps: []PrimaryPromoPlanItemAdjuster{
			&RoundingPrimaryPromoPlanItemAdjuster{Step: 0.5},
			&TieredPrimaryPromoPlanItemAdjuster{
				Bounds: []float64{7817.0, 8946.0, 9775.0},
				Rates:  []float64{0.93, 1.01, 0.94},
			},
			&PercentPrimaryPromoPlanItemAdjuster{Percent: -19.3},
			&FlaggedPrimaryPromoPlanItemAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-promo-plan-item-fallback",
				Percent: -8.8,
			},
			&LabelPrimaryPromoPlanItemAdjuster{Factors: map[string]float64{"retail": 1.05, "central": 1.11}},
			&CapPrimaryPromoPlanItemAdjuster{Cap: 40931.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 91311.4,
	}
}

// PrimaryPromoPlanItemReport totals of primary promo plan items by label.
type PrimaryPromoPlanItemReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryPromoPlanItemReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryPromoPlanItemReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPrimaryPromoPlanItemReport(title string, items []*PrimaryPromoPlanItem, clockValue clock.Clock) *PrimaryPromoPlanItemReport {
	groups := collections.GroupBy(items, func(entry *PrimaryPromoPlanItem) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryPromoPlanItem) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryPromoPlanItemReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryPromoPlanItemWorkflow moves primary promo plan items through their life cycle and keeps a journal of
// what it did.
type PrimaryPromoPlanItemWorkflow struct {
	Store     PrimaryPromoPlanItemStore
	Validator *PrimaryPromoPlanItemValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryPromoPlanItemEngine
}

func (p *PrimaryPromoPlanItemWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryPromoPlanItemWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary promo plan item %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryPromoPlanItemStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PrimaryPromoPlanItemWorkflow) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary promo plan item %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryPromoPlanItemStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PrimaryPromoPlanItemWorkflow) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary promo plan item %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryPromoPlanItemWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPrimaryPromoPlanItemWorkflow(store PrimaryPromoPlanItemStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryPromoPlanItemWorkflow {
	return &PrimaryPromoPlanItemWorkflow{
		Store:     store,
		Validator: DefaultPrimaryPromoPlanItemValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryPromoPlanItemEngine(flagsValue),
	}
}

// PrimaryPromoPlanItemBudgetFit counts how many amounts fit in a budget of 1683.0, in order.
func PrimaryPromoPlanItemBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1683.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryPromoPlanItemSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func PrimaryPromoPlanItemBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbePrimaryPromoPlanItem runs the default retry policy against a probe that succeeds late.
func ProbePrimaryPromoPlanItem() int {
	policy := retry.DefaultPolicy("primary-promo-plan-item")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
