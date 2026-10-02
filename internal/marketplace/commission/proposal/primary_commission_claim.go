package proposal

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

// PrimaryCommissionClaimStatus where a primary commission claim is in its life cycle.
type PrimaryCommissionClaimStatus string

const (
	PrimaryCommissionClaimStatusPlanned    PrimaryCommissionClaimStatus = "planned"
	PrimaryCommissionClaimStatusScheduled  PrimaryCommissionClaimStatus = "scheduled"
	PrimaryCommissionClaimStatusInProgress PrimaryCommissionClaimStatus = "in_progress"
	PrimaryCommissionClaimStatusCompleted  PrimaryCommissionClaimStatus = "completed"
	PrimaryCommissionClaimStatusCancelled  PrimaryCommissionClaimStatus = "cancelled"
)

// PrimaryCommissionClaim is the record of a primary commission claim and its current status.
type PrimaryCommissionClaim struct {
	Code       string
	Title      string
	SKU        string
	Currency   string
	Revision   int
	Attributes map[string]string
	Approved   bool
	GraceDays  int
	PackSize   int
	BatchSize  int
	Status     PrimaryCommissionClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryCommissionClaim) IsTerminal() bool {
	switch p.Status {
	case PrimaryCommissionClaimStatusCancelled:
		return true
	}
	return false
}

func (p *PrimaryCommissionClaim) CanMoveTo(next PrimaryCommissionClaimStatus) bool {
	switch p.Status {
	case PrimaryCommissionClaimStatusPlanned:
		switch next {
		case PrimaryCommissionClaimStatusInProgress:
			return true
		}
		return false
	case PrimaryCommissionClaimStatusScheduled:
		switch next {
		case PrimaryCommissionClaimStatusInProgress, PrimaryCommissionClaimStatusCompleted:
			return true
		}
		return false
	case PrimaryCommissionClaimStatusInProgress:
		return next == PrimaryCommissionClaimStatusCancelled
	case PrimaryCommissionClaimStatusCompleted:
		return next == PrimaryCommissionClaimStatusCancelled
	}
	return false
}

func (p *PrimaryCommissionClaim) MoveTo(next PrimaryCommissionClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary commission claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PrimaryCommissionClaim) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PrimaryCommissionClaim) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PrimaryCommissionClaim) WeightedTotal() float64 {
	return math.Round((float64(p.PackSize)+float64(p.BatchSize))*100) / 100
}

func (p *PrimaryCommissionClaim) Copy() *PrimaryCommissionClaim {
	return &PrimaryCommissionClaim{
		Code:       p.Code,
		Title:      p.Title,
		SKU:        p.SKU,
		Currency:   p.Currency,
		Revision:   p.Revision,
		Attributes: p.Attributes,
		Approved:   p.Approved,
		GraceDays:  p.GraceDays,
		PackSize:   p.PackSize,
		BatchSize:  p.BatchSize,
		Status:     p.Status,
	}
}

func (p *PrimaryCommissionClaim) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryCommissionClaim starts a primary commission claim in status planned.
func NewPrimaryCommissionClaim(code string, title string) *PrimaryCommissionClaim {
	return &PrimaryCommissionClaim{
		Code:       code,
		Title:      title,
		SKU:        "",
		Currency:   "",
		Revision:   0,
		Attributes: map[string]string{},
		Approved:   false,
		GraceDays:  0,
		PackSize:   0,
		BatchSize:  0,
		Status:     PrimaryCommissionClaimStatusPlanned,
	}
}

// PrimaryCommissionClaimRule is a rule a primary commission claim must pass. Check returns its problems, or
// none.
type PrimaryCommissionClaimRule interface {
	Check(item *PrimaryCommissionClaim) []string
}

type PrimaryCommissionClaimSKULengthRule struct {
	MaxLength int
}

var _ PrimaryCommissionClaimRule = (*PrimaryCommissionClaimSKULengthRule)(nil)

func (p *PrimaryCommissionClaimSKULengthRule) Check(item *PrimaryCommissionClaim) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCommissionClaimAllowedCodeRule struct {
	Allowed []string
}

var _ PrimaryCommissionClaimRule = (*PrimaryCommissionClaimAllowedCodeRule)(nil)

func (p *PrimaryCommissionClaimAllowedCodeRule) Check(item *PrimaryCommissionClaim) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type PrimaryCommissionClaimRequiredCurrencyRule struct {
	Message string
}

var _ PrimaryCommissionClaimRule = (*PrimaryCommissionClaimRequiredCurrencyRule)(nil)

func (p *PrimaryCommissionClaimRequiredCurrencyRule) Check(item *PrimaryCommissionClaim) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryCommissionClaimTitleLengthRule struct {
	MaxLength int
}

var _ PrimaryCommissionClaimRule = (*PrimaryCommissionClaimTitleLengthRule)(nil)

func (p *PrimaryCommissionClaimTitleLengthRule) Check(item *PrimaryCommissionClaim) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCommissionClaimRequiredCodeRule struct {
	Message string
}

var _ PrimaryCommissionClaimRule = (*PrimaryCommissionClaimRequiredCodeRule)(nil)

func (p *PrimaryCommissionClaimRequiredCodeRule) Check(item *PrimaryCommissionClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryCommissionClaimRequiredSKURule struct {
	Message string
}

var _ PrimaryCommissionClaimRule = (*PrimaryCommissionClaimRequiredSKURule)(nil)

func (p *PrimaryCommissionClaimRequiredSKURule) Check(item *PrimaryCommissionClaim) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryCommissionClaimValidator runs every rule of a primary commission claim.
type PrimaryCommissionClaimValidator struct {
	Rules []PrimaryCommissionClaimRule
}

func (p *PrimaryCommissionClaimValidator) Validate(item *PrimaryCommissionClaim) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryCommissionClaimValidator) RequireValid(item *PrimaryCommissionClaim) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryCommissionClaimValidator) ValidateAll(items []*PrimaryCommissionClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryCommissionClaimValidator() *PrimaryCommissionClaimValidator {
	return &PrimaryCommissionClaimValidator{
		Rules: []PrimaryCommissionClaimRule{
			&PrimaryCommissionClaimSKULengthRule{MaxLength: 80},
			&PrimaryCommissionClaimAllowedCodeRule{Allowed: []string{}},
			&PrimaryCommissionClaimRequiredCurrencyRule{Message: "primary commission claim needs an entry"},
			&PrimaryCommissionClaimTitleLengthRule{MaxLength: 86400},
			&PrimaryCommissionClaimRequiredCodeRule{Message: "primary commission claim needs a value"},
			&PrimaryCommissionClaimRequiredSKURule{Message: "primary commission claim needs this field"},
		},
	}
}

// PrimaryCommissionClaimStore keeps primary commission claims by code.
type PrimaryCommissionClaimStore interface {
	Find(code string) (*PrimaryCommissionClaim, bool)
	Save(item *PrimaryCommissionClaim)
	Remove(code string) bool
	List() []*PrimaryCommissionClaim
}

// MemoryPrimaryCommissionClaimStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryCommissionClaimStore struct {
	Items map[string]*PrimaryCommissionClaim
	Order []string
}

var _ PrimaryCommissionClaimStore = (*MemoryPrimaryCommissionClaimStore)(nil)

func (m *MemoryPrimaryCommissionClaimStore) Find(code string) (*PrimaryCommissionClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryCommissionClaimStore) Save(item *PrimaryCommissionClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryCommissionClaimStore) Remove(code string) bool {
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

func (m *MemoryPrimaryCommissionClaimStore) List() []*PrimaryCommissionClaim {
	out := []*PrimaryCommissionClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryCommissionClaimStore() PrimaryCommissionClaimStore {
	return &MemoryPrimaryCommissionClaimStore{Items: map[string]*PrimaryCommissionClaim{}, Order: []string{}}
}

// CachedPrimaryCommissionClaimStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryCommissionClaimStore struct {
	Inner  PrimaryCommissionClaimStore
	Cache  *cache.TTLCache[*PrimaryCommissionClaim]
	Hits   int
	Misses int
}

var _ PrimaryCommissionClaimStore = (*CachedPrimaryCommissionClaimStore)(nil)

func (c *CachedPrimaryCommissionClaimStore) Find(code string) (*PrimaryCommissionClaim, bool) {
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

func (c *CachedPrimaryCommissionClaimStore) Save(item *PrimaryCommissionClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryCommissionClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryCommissionClaimStore) List() []*PrimaryCommissionClaim {
	return c.Inner.List()
}

func NewCachedPrimaryCommissionClaimStore(inner PrimaryCommissionClaimStore, ttl int, clockValue clock.Clock) PrimaryCommissionClaimStore {
	return &CachedPrimaryCommissionClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryCommissionClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryCommissionClaimQuery selects primary commission claims. Empty fields match all.
type PrimaryCommissionClaimQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PrimaryCommissionClaimQuery) Matches(item *PrimaryCommissionClaim) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryCommissionClaimQuery) Apply(items []*PrimaryCommissionClaim) []*PrimaryCommissionClaim {
	matched := collections.Filter(items, func(candidate *PrimaryCommissionClaim) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryCommissionClaims(store PrimaryCommissionClaimStore, query *PrimaryCommissionClaimQuery) []*PrimaryCommissionClaim {
	return query.Apply(store.List())
}

// PrimaryCommissionClaimModifier is one step of the primary commission claim calculation.
type PrimaryCommissionClaimModifier interface {
	Describe() string
	Adjust(item *PrimaryCommissionClaim, value float64) float64
}

type FlaggedPrimaryCommissionClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryCommissionClaimModifier = (*FlaggedPrimaryCommissionClaimAdjuster)(nil)

func (f *FlaggedPrimaryCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryCommissionClaimAdjuster) Adjust(item *PrimaryCommissionClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPrimaryCommissionClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryCommissionClaimModifier = (*TieredPrimaryCommissionClaimAdjuster)(nil)

func (tpcca *TieredPrimaryCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpcca.Bounds))
}

func (tpcca *TieredPrimaryCommissionClaimAdjuster) Adjust(item *PrimaryCommissionClaim, value float64) float64 {
	for index := range len(tpcca.Bounds) {
		if value <= tpcca.Bounds[index] && index < len(tpcca.Rates) {
			return value * tpcca.Rates[index]
		}
	}
	return value
}

type MinimumPrimaryCommissionClaimAdjuster struct {
	Minimum float64
}

var _ PrimaryCommissionClaimModifier = (*MinimumPrimaryCommissionClaimAdjuster)(nil)

func (m *MinimumPrimaryCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryCommissionClaimAdjuster) Adjust(item *PrimaryCommissionClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPrimaryCommissionClaimAdjuster struct {
	Cap float64
}

var _ PrimaryCommissionClaimModifier = (*CapPrimaryCommissionClaimAdjuster)(nil)

func (c *CapPrimaryCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryCommissionClaimAdjuster) Adjust(item *PrimaryCommissionClaim, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingPrimaryCommissionClaimAdjuster struct {
	Step float64
}

var _ PrimaryCommissionClaimModifier = (*RoundingPrimaryCommissionClaimAdjuster)(nil)

func (r *RoundingPrimaryCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryCommissionClaimAdjuster) Adjust(item *PrimaryCommissionClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPrimaryCommissionClaimAdjuster struct {
	Percent float64
}

var _ PrimaryCommissionClaimModifier = (*PercentPrimaryCommissionClaimAdjuster)(nil)

func (p *PercentPrimaryCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryCommissionClaimAdjuster) Adjust(item *PrimaryCommissionClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PrimaryCommissionClaimEngine runs the primary commission claim steps in order and keeps a trace of each.
type PrimaryCommissionClaimEngine struct {
	Steps   []PrimaryCommissionClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryCommissionClaimEngine) Price(item *PrimaryCommissionClaim) float64 {
	current := item.WeightedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryCommissionClaimEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryCommissionClaimEngine) EvaluateAll(items []*PrimaryCommissionClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryCommissionClaimEngine(flagsValue *flags.Registry) *PrimaryCommissionClaimEngine {
	return &PrimaryCommissionClaimEngine{
		Steps: []PrimaryCommissionClaimModifier{
			&FlaggedPrimaryCommissionClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-commission-claim-default",
				Percent: 9.7,
			},
			&TieredPrimaryCommissionClaimAdjuster{
				Bounds: []float64{5288.0, 9205.0},
				Rates:  []float64{0.97, 0.82},
			},
			&MinimumPrimaryCommissionClaimAdjuster{Minimum: 31.0},
			&CapPrimaryCommissionClaimAdjuster{Cap: 37331.0},
			&RoundingPrimaryCommissionClaimAdjuster{Step: 0.1},
			&PercentPrimaryCommissionClaimAdjuster{Percent: 2.5},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 86617.8,
	}
}

// PrimaryCommissionClaimReport totals of primary commission claims by title.
type PrimaryCommissionClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryCommissionClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryCommissionClaimReport) Render() string {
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

func BuildPrimaryCommissionClaimReport(title string, items []*PrimaryCommissionClaim, clockValue clock.Clock) *PrimaryCommissionClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &PrimaryCommissionClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergePrimaryCommissionClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryCommissionClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
