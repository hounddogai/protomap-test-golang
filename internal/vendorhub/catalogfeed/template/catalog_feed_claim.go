package template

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

// CatalogFeedClaimStatus where a catalog feed claim is in its life cycle.
type CatalogFeedClaimStatus string

const (
	CatalogFeedClaimStatusIdle     CatalogFeedClaimStatus = "idle"
	CatalogFeedClaimStatusWarming  CatalogFeedClaimStatus = "warming"
	CatalogFeedClaimStatusReady    CatalogFeedClaimStatus = "ready"
	CatalogFeedClaimStatusDraining CatalogFeedClaimStatus = "draining"
	CatalogFeedClaimStatusStopped  CatalogFeedClaimStatus = "stopped"
)

// CatalogFeedClaim is one catalog feed claim, with what the planners need to act on it.
type CatalogFeedClaim struct {
	Code      string
	Label     string
	ShelfCode string
	Budget    float64
	Active    bool
	Visible   bool
	Status    CatalogFeedClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedClaim) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedClaimStatusStopped:
		return true
	}
	return false
}

func (c *CatalogFeedClaim) CanMoveTo(next CatalogFeedClaimStatus) bool {
	switch c.Status {
	case CatalogFeedClaimStatusIdle:
		return next == CatalogFeedClaimStatusWarming || next == CatalogFeedClaimStatusStopped
	case CatalogFeedClaimStatusWarming:
		switch next {
		case CatalogFeedClaimStatusReady, CatalogFeedClaimStatusDraining:
			return true
		}
		return false
	case CatalogFeedClaimStatusReady:
		switch next {
		case CatalogFeedClaimStatusDraining:
			return true
		}
		return false
	case CatalogFeedClaimStatusDraining:
		switch next {
		case CatalogFeedClaimStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedClaim) MoveTo(next CatalogFeedClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedClaim) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CatalogFeedClaim) MeasuredValue() float64 {
	return c.Budget
}

func (c *CatalogFeedClaim) Copy() *CatalogFeedClaim {
	return &CatalogFeedClaim{
		Code:      c.Code,
		Label:     c.Label,
		ShelfCode: c.ShelfCode,
		Budget:    c.Budget,
		Active:    c.Active,
		Visible:   c.Visible,
		Status:    c.Status,
	}
}

func (c *CatalogFeedClaim) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedClaim starts a catalog feed claim in status idle.
func NewCatalogFeedClaim(code string, label string) *CatalogFeedClaim {
	return &CatalogFeedClaim{
		Code:      code,
		Label:     label,
		ShelfCode: "",
		Budget:    0.0,
		Active:    false,
		Visible:   false,
		Status:    CatalogFeedClaimStatusIdle,
	}
}

// CatalogFeedClaimRule is a rule a catalog feed claim must pass. Check returns its problems, or none.
type CatalogFeedClaimRule interface {
	Check(item *CatalogFeedClaim) []string
}

type CatalogFeedClaimCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedClaimRule = (*CatalogFeedClaimCodeLengthRule)(nil)

func (c *CatalogFeedClaimCodeLengthRule) Check(item *CatalogFeedClaim) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedClaimShelfCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedClaimRule = (*CatalogFeedClaimShelfCodeLengthRule)(nil)

func (c *CatalogFeedClaimShelfCodeLengthRule) Check(item *CatalogFeedClaim) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedClaimLabelLengthRule struct {
	MaxLength int
}

var _ CatalogFeedClaimRule = (*CatalogFeedClaimLabelLengthRule)(nil)

func (c *CatalogFeedClaimLabelLengthRule) Check(item *CatalogFeedClaim) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedClaimBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedClaimRule = (*CatalogFeedClaimBudgetRangeRule)(nil)

func (c *CatalogFeedClaimBudgetRangeRule) Check(item *CatalogFeedClaim) []string {
	value := item.Budget
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedClaimAllowedShelfCodeRule struct {
	Allowed []string
}

var _ CatalogFeedClaimRule = (*CatalogFeedClaimAllowedShelfCodeRule)(nil)

func (c *CatalogFeedClaimAllowedShelfCodeRule) Check(item *CatalogFeedClaim) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is too long", item.ShelfCode)}
	}
	return []string{}
}

// CatalogFeedClaimValidator runs every rule of a catalog feed claim.
type CatalogFeedClaimValidator struct {
	Rules []CatalogFeedClaimRule
}

func (c *CatalogFeedClaimValidator) Validate(item *CatalogFeedClaim) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CatalogFeedClaimValidator) RequireValid(item *CatalogFeedClaim) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedClaimValidator) ValidateAll(items []*CatalogFeedClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedClaimValidator() *CatalogFeedClaimValidator {
	return &CatalogFeedClaimValidator{
		Rules: []CatalogFeedClaimRule{
			&CatalogFeedClaimCodeLengthRule{MaxLength: 16},
			&CatalogFeedClaimShelfCodeLengthRule{MaxLength: 120},
			&CatalogFeedClaimLabelLengthRule{MaxLength: 120},
			&CatalogFeedClaimBudgetRangeRule{Min: 4.3, Max: 2957.1},
			&CatalogFeedClaimAllowedShelfCodeRule{Allowed: []string{}},
		},
	}
}

// CatalogFeedClaimStore keeps catalog feed claims by code.
type CatalogFeedClaimStore interface {
	Find(code string) (*CatalogFeedClaim, bool)
	Save(item *CatalogFeedClaim)
	Remove(code string) bool
	List() []*CatalogFeedClaim
}

// MemoryCatalogFeedClaimStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedClaimStore struct {
	Items map[string]*CatalogFeedClaim
	Order []string
}

var _ CatalogFeedClaimStore = (*MemoryCatalogFeedClaimStore)(nil)

func (m *MemoryCatalogFeedClaimStore) Find(code string) (*CatalogFeedClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedClaimStore) Save(item *CatalogFeedClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedClaimStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedClaimStore) List() []*CatalogFeedClaim {
	out := []*CatalogFeedClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedClaimStore() CatalogFeedClaimStore {
	return &MemoryCatalogFeedClaimStore{Items: map[string]*CatalogFeedClaim{}, Order: []string{}}
}

// CachedCatalogFeedClaimStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedClaimStore struct {
	Inner  CatalogFeedClaimStore
	Cache  *cache.TTLCache[*CatalogFeedClaim]
	Hits   int
	Misses int
}

var _ CatalogFeedClaimStore = (*CachedCatalogFeedClaimStore)(nil)

func (c *CachedCatalogFeedClaimStore) Find(code string) (*CatalogFeedClaim, bool) {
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

func (c *CachedCatalogFeedClaimStore) Save(item *CatalogFeedClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedClaimStore) List() []*CatalogFeedClaim {
	return c.Inner.List()
}

func NewCachedCatalogFeedClaimStore(inner CatalogFeedClaimStore, ttl int, clockValue clock.Clock) CatalogFeedClaimStore {
	return &CachedCatalogFeedClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedClaimQuery selects catalog feed claims. Empty fields match all.
type CatalogFeedClaimQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (c *CatalogFeedClaimQuery) Matches(item *CatalogFeedClaim) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Budget < c.MinBudget {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedClaimQuery) Apply(items []*CatalogFeedClaim) []*CatalogFeedClaim {
	matched := collections.Filter(items, func(candidate *CatalogFeedClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedClaims(store CatalogFeedClaimStore, query *CatalogFeedClaimQuery) []*CatalogFeedClaim {
	return query.Apply(store.List())
}

// CatalogFeedClaimFactor is one step of the catalog feed claim calculation.
type CatalogFeedClaimFactor interface {
	Describe() string
	Adjust(item *CatalogFeedClaim, value float64) float64
}

type CapCatalogFeedClaimAdjuster struct {
	Cap float64
}

var _ CatalogFeedClaimFactor = (*CapCatalogFeedClaimAdjuster)(nil)

func (c *CapCatalogFeedClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedClaimAdjuster) Adjust(item *CatalogFeedClaim, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCatalogFeedClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedClaimFactor = (*TieredCatalogFeedClaimAdjuster)(nil)

func (tcfca *TieredCatalogFeedClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfca.Bounds))
}

func (tcfca *TieredCatalogFeedClaimAdjuster) Adjust(item *CatalogFeedClaim, value float64) float64 {
	for index := range len(tcfca.Bounds) {
		if value <= tcfca.Bounds[index] && index < len(tcfca.Rates) {
			return value * tcfca.Rates[index]
		}
	}
	return value
}

type RoundingCatalogFeedClaimAdjuster struct {
	Step float64
}

var _ CatalogFeedClaimFactor = (*RoundingCatalogFeedClaimAdjuster)(nil)

func (r *RoundingCatalogFeedClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedClaimAdjuster) Adjust(item *CatalogFeedClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentCatalogFeedClaimAdjuster struct {
	Percent float64
}

var _ CatalogFeedClaimFactor = (*PercentCatalogFeedClaimAdjuster)(nil)

func (p *PercentCatalogFeedClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedClaimAdjuster) Adjust(item *CatalogFeedClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CatalogFeedClaimBudgetOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedClaimFactor = (*CatalogFeedClaimBudgetOffsetAdjuster)(nil)

func (c *CatalogFeedClaimBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", c.Weight)
}

func (c *CatalogFeedClaimBudgetOffsetAdjuster) Adjust(item *CatalogFeedClaim, value float64) float64 {
	return value + item.Budget*c.Weight
}

type FlaggedCatalogFeedClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedClaimFactor = (*FlaggedCatalogFeedClaimAdjuster)(nil)

func (f *FlaggedCatalogFeedClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedClaimAdjuster) Adjust(item *CatalogFeedClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CatalogFeedClaimEngine runs the catalog feed claim steps in order and keeps a trace of each.
type CatalogFeedClaimEngine struct {
	Steps   []CatalogFeedClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedClaimEngine) Price(item *CatalogFeedClaim) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedClaimEngine) EvaluateAll(items []*CatalogFeedClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedClaimEngine(flagsValue *flags.Registry) *CatalogFeedClaimEngine {
	return &CatalogFeedClaimEngine{
		Steps: []CatalogFeedClaimFactor{
			&CapCatalogFeedClaimAdjuster{Cap: 1633.0},
			&TieredCatalogFeedClaimAdjuster{
				Bounds: []float64{4531.0, 4746.0, 9711.0},
				Rates:  []float64{1.2, 0.81, 1.18},
			},
			&RoundingCatalogFeedClaimAdjuster{Step: 1.0},
			&PercentCatalogFeedClaimAdjuster{Percent: -20.7},
			&CatalogFeedClaimBudgetOffsetAdjuster{Weight: 1.68},
			&FlaggedCatalogFeedClaimAdjuster{Flags: flagsValue, Flag: "catalog-feed-claim-capped", Percent: 1.3},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 59339.1,
	}
}

// CatalogFeedClaimView how screens and exports show a catalog feed claim.
type CatalogFeedClaimView struct {
	CodeText    string
	Label       string
	ShelfCode   string
	BudgetText  string
	Active      string
	Visible     string
	StatusLabel string
}

func ToCatalogFeedClaimView(item *CatalogFeedClaim) *CatalogFeedClaimView {
	return &CatalogFeedClaimView{
		CodeText:    item.Code,
		Label:       item.Label,
		ShelfCode:   item.ShelfCode,
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		Visible:     fmt.Sprintf("%v", item.Visible),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedClaimViews(items []*CatalogFeedClaim) []*CatalogFeedClaimView {
	views := []*CatalogFeedClaimView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedClaimView(item))
	}
	return views
}

func SumCatalogFeedClaimView(view *CatalogFeedClaimView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedBudget, nil
}

// CatalogFeedClaimReport totals of catalog feed claims by label.
type CatalogFeedClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedClaimReport) Render() string {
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

func BuildCatalogFeedClaimReport(title string, items []*CatalogFeedClaim, clockValue clock.Clock) *CatalogFeedClaimReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedClaim) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func CatalogFeedClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func CatalogFeedClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyCatalogFeedClaim names the band a catalog feed claim score falls in.
func ClassifyCatalogFeedClaim(score float64) string {
	if score < 40.7 {
		return "elevated"
	}
	if score < 69.6 {
		return "low"
	}
	return "critical"
}
