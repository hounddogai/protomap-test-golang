// Package draft holds the payout hold draft records of marketplace's payout hold work, and the rules, stores,
// and calculations around them.
package draft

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

// PayoutHoldDraftStatus where a payout hold draft is in its life cycle.
type PayoutHoldDraftStatus string

const (
	PayoutHoldDraftStatusCreated   PayoutHoldDraftStatus = "created"
	PayoutHoldDraftStatusValidated PayoutHoldDraftStatus = "validated"
	PayoutHoldDraftStatusPublished PayoutHoldDraftStatus = "published"
	PayoutHoldDraftStatusRetired   PayoutHoldDraftStatus = "retired"
)

// PayoutHoldDraft is a payout hold draft. Its code is unique within a tenant.
type PayoutHoldDraft struct {
	Code         string
	Label        string
	Weight       float64
	PackSize     int
	LeadTimeDays int
	Brand        string
	Rate         float64
	Tags         []string
	Status       PayoutHoldDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldDraft) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldDraftStatusRetired:
		return true
	}
	return false
}

func (p *PayoutHoldDraft) CanMoveTo(next PayoutHoldDraftStatus) bool {
	switch p.Status {
	case PayoutHoldDraftStatusCreated:
		switch next {
		case PayoutHoldDraftStatusPublished, PayoutHoldDraftStatusRetired:
			return true
		}
		return false
	case PayoutHoldDraftStatusValidated:
		switch next {
		case PayoutHoldDraftStatusPublished, PayoutHoldDraftStatusRetired:
			return true
		}
		return false
	case PayoutHoldDraftStatusPublished:
		return next == PayoutHoldDraftStatusRetired
	}
	return false
}

func (p *PayoutHoldDraft) MoveTo(next PayoutHoldDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PayoutHoldDraft) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PayoutHoldDraft) WeightedTotal() float64 {
	return math.Round((p.Rate+float64(p.PackSize))*100) / 100
}

func (p *PayoutHoldDraft) Copy() *PayoutHoldDraft {
	return &PayoutHoldDraft{
		Code:         p.Code,
		Label:        p.Label,
		Weight:       p.Weight,
		PackSize:     p.PackSize,
		LeadTimeDays: p.LeadTimeDays,
		Brand:        p.Brand,
		Rate:         p.Rate,
		Tags:         p.Tags,
		Status:       p.Status,
	}
}

func (p *PayoutHoldDraft) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPayoutHoldDraft starts a payout hold draft in status created.
func NewPayoutHoldDraft(code string, label string) *PayoutHoldDraft {
	return &PayoutHoldDraft{
		Code:         code,
		Label:        label,
		Weight:       0.0,
		PackSize:     0,
		LeadTimeDays: 0,
		Brand:        "",
		Rate:         0.0,
		Tags:         []string{},
		Status:       PayoutHoldDraftStatusCreated,
	}
}

// PayoutHoldDraftRule is a rule a payout hold draft must pass. Check returns its problems, or none.
type PayoutHoldDraftRule interface {
	Check(item *PayoutHoldDraft) []string
}

type PayoutHoldDraftBrandLengthRule struct {
	MaxLength int
}

var _ PayoutHoldDraftRule = (*PayoutHoldDraftBrandLengthRule)(nil)

func (p *PayoutHoldDraftBrandLengthRule) Check(item *PayoutHoldDraft) []string {
	size := len(item.Brand)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldDraftLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldDraftRule = (*PayoutHoldDraftLeadTimeDaysRangeRule)(nil)

func (p *PayoutHoldDraftLeadTimeDaysRangeRule) Check(item *PayoutHoldDraft) []string {
	value := item.LeadTimeDays
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldDraftRequiredBrandRule struct {
	Message string
}

var _ PayoutHoldDraftRule = (*PayoutHoldDraftRequiredBrandRule)(nil)

func (p *PayoutHoldDraftRequiredBrandRule) Check(item *PayoutHoldDraft) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldDraftAllowedLabelRule struct {
	Allowed []string
}

var _ PayoutHoldDraftRule = (*PayoutHoldDraftAllowedLabelRule)(nil)

func (p *PayoutHoldDraftAllowedLabelRule) Check(item *PayoutHoldDraft) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type PayoutHoldDraftRequiredLabelRule struct {
	Message string
}

var _ PayoutHoldDraftRule = (*PayoutHoldDraftRequiredLabelRule)(nil)

func (p *PayoutHoldDraftRequiredLabelRule) Check(item *PayoutHoldDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PayoutHoldDraftValidator runs every rule of a payout hold draft.
type PayoutHoldDraftValidator struct {
	Rules []PayoutHoldDraftRule
}

func (p *PayoutHoldDraftValidator) Validate(item *PayoutHoldDraft) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldDraftValidator) RequireValid(item *PayoutHoldDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldDraftValidator) ValidateAll(items []*PayoutHoldDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldDraftValidator() *PayoutHoldDraftValidator {
	return &PayoutHoldDraftValidator{
		Rules: []PayoutHoldDraftRule{
			&PayoutHoldDraftBrandLengthRule{MaxLength: 1000},
			&PayoutHoldDraftLeadTimeDaysRangeRule{Min: 32, Max: 3600},
			&PayoutHoldDraftRequiredBrandRule{Message: "payout hold draft needs this field"},
			&PayoutHoldDraftAllowedLabelRule{Allowed: []string{"fallback", "primary", "rolling"}},
			&PayoutHoldDraftRequiredLabelRule{Message: "payout hold draft needs an entry"},
		},
	}
}

// PayoutHoldDraftStore keeps payout hold drafts by code.
type PayoutHoldDraftStore interface {
	Find(code string) (*PayoutHoldDraft, bool)
	Save(item *PayoutHoldDraft)
	Remove(code string) bool
	List() []*PayoutHoldDraft
}

// MemoryPayoutHoldDraftStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldDraftStore struct {
	Items map[string]*PayoutHoldDraft
	Order []string
}

var _ PayoutHoldDraftStore = (*MemoryPayoutHoldDraftStore)(nil)

func (m *MemoryPayoutHoldDraftStore) Find(code string) (*PayoutHoldDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldDraftStore) Save(item *PayoutHoldDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldDraftStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldDraftStore) List() []*PayoutHoldDraft {
	out := []*PayoutHoldDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldDraftStore() PayoutHoldDraftStore {
	return &MemoryPayoutHoldDraftStore{Items: map[string]*PayoutHoldDraft{}, Order: []string{}}
}

// CachedPayoutHoldDraftStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldDraftStore struct {
	Inner  PayoutHoldDraftStore
	Cache  *cache.TTLCache[*PayoutHoldDraft]
	Hits   int
	Misses int
}

var _ PayoutHoldDraftStore = (*CachedPayoutHoldDraftStore)(nil)

func (c *CachedPayoutHoldDraftStore) Find(code string) (*PayoutHoldDraft, bool) {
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

func (c *CachedPayoutHoldDraftStore) Save(item *PayoutHoldDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldDraftStore) List() []*PayoutHoldDraft {
	return c.Inner.List()
}

func NewCachedPayoutHoldDraftStore(inner PayoutHoldDraftStore, ttl int, clockValue clock.Clock) PayoutHoldDraftStore {
	return &CachedPayoutHoldDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldDraft](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldDraftQuery selects payout hold drafts. Empty fields match all.
type PayoutHoldDraftQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PayoutHoldDraftQuery) Matches(item *PayoutHoldDraft) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldDraftQuery) Apply(items []*PayoutHoldDraft) []*PayoutHoldDraft {
	matched := collections.Filter(items, func(candidate *PayoutHoldDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldDrafts(store PayoutHoldDraftStore, query *PayoutHoldDraftQuery) []*PayoutHoldDraft {
	return query.Apply(store.List())
}

// PayoutHoldDraftFactor is one step of the payout hold draft calculation.
type PayoutHoldDraftFactor interface {
	Describe() string
	Adjust(item *PayoutHoldDraft, value float64) float64
}

type PayoutHoldDraftPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldDraftFactor = (*PayoutHoldDraftPackSizeOffsetAdjuster)(nil)

func (p *PayoutHoldDraftPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", p.Weight)
}

func (p *PayoutHoldDraftPackSizeOffsetAdjuster) Adjust(item *PayoutHoldDraft, value float64) float64 {
	return value + float64(item.PackSize)*p.Weight
}

type LabelPayoutHoldDraftAdjuster struct {
	Factors map[string]float64
}

var _ PayoutHoldDraftFactor = (*LabelPayoutHoldDraftAdjuster)(nil)

func (l *LabelPayoutHoldDraftAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPayoutHoldDraftAdjuster) Adjust(item *PayoutHoldDraft, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPayoutHoldDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldDraftFactor = (*FlaggedPayoutHoldDraftAdjuster)(nil)

func (f *FlaggedPayoutHoldDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldDraftAdjuster) Adjust(item *PayoutHoldDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PayoutHoldDraftEngine runs the payout hold draft steps in order and keeps a trace of each.
type PayoutHoldDraftEngine struct {
	Steps   []PayoutHoldDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldDraftEngine) Evaluate(item *PayoutHoldDraft) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldDraftEngine) EvaluateAll(items []*PayoutHoldDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPayoutHoldDraftEngine(flagsValue *flags.Registry) *PayoutHoldDraftEngine {
	return &PayoutHoldDraftEngine{
		Steps: []PayoutHoldDraftFactor{
			&PayoutHoldDraftPackSizeOffsetAdjuster{Weight: 1.65},
			&LabelPayoutHoldDraftAdjuster{Factors: map[string]float64{"west": 1.07, "east": 1.02}},
			&FlaggedPayoutHoldDraftAdjuster{Flags: flagsValue, Flag: "payout-hold-draft-strict", Percent: -2.0},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 48642.5,
	}
}

// PayoutHoldDraftReport totals of payout hold drafts by label.
type PayoutHoldDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldDraftReport) Render() string {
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

func BuildPayoutHoldDraftReport(title string, items []*PayoutHoldDraft, clockValue clock.Clock) *PayoutHoldDraftReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldDraft) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PayoutHoldDraftManager moves payout hold drafts through their life cycle and keeps a journal of what it
// did.
type PayoutHoldDraftManager struct {
	Store     PayoutHoldDraftStore
	Validator *PayoutHoldDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PayoutHoldDraftEngine
}

func (p *PayoutHoldDraftManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldDraftManager) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold draft %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldDraftStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PayoutHoldDraftManager) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold draft %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldDraftStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PayoutHoldDraftManager) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("payout hold draft %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PayoutHoldDraftManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPayoutHoldDraftManager(store PayoutHoldDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *PayoutHoldDraftManager {
	return &PayoutHoldDraftManager{
		Store:     store,
		Validator: DefaultPayoutHoldDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPayoutHoldDraftEngine(flagsValue),
	}
}

// NormalizePayoutHoldDraftCode puts a payout hold draft code in its canonical PHD- form.
func NormalizePayoutHoldDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHD-") {
		return clean
	}
	return fmt.Sprintf("PHD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PayoutHoldDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbePayoutHoldDraft runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldDraft() int {
	policy := retry.DefaultPolicy("payout-hold-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PayoutHoldDraftBudgetFit counts how many amounts fit in a budget of 23336.0, in order.
func PayoutHoldDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23336.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
