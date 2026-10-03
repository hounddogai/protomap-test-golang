package variance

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

// CommissionAgreementStatus where a commission agreement is in its life cycle.
type CommissionAgreementStatus string

const (
	CommissionAgreementStatusPlanned    CommissionAgreementStatus = "planned"
	CommissionAgreementStatusScheduled  CommissionAgreementStatus = "scheduled"
	CommissionAgreementStatusInProgress CommissionAgreementStatus = "in_progress"
	CommissionAgreementStatusCompleted  CommissionAgreementStatus = "completed"
	CommissionAgreementStatusCancelled  CommissionAgreementStatus = "cancelled"
)

// CommissionAgreement is a commission agreement. Its code is unique within a tenant.
type CommissionAgreement struct {
	Code         string
	Title        string
	Priority     int
	ListPrice    float64
	Phone        string
	Currency     string
	LeadTimeDays int
	StoreID      string
	UnitPrice    float64
	SKU          string
	Status       CommissionAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionAgreement) IsTerminal() bool {
	switch c.Status {
	case CommissionAgreementStatusCancelled:
		return true
	}
	return false
}

func (c *CommissionAgreement) CanMoveTo(next CommissionAgreementStatus) bool {
	switch c.Status {
	case CommissionAgreementStatusPlanned:
		switch next {
		case CommissionAgreementStatusInProgress:
			return true
		}
		return false
	case CommissionAgreementStatusScheduled:
		return next == CommissionAgreementStatusInProgress || next == CommissionAgreementStatusCompleted
	case CommissionAgreementStatusInProgress:
		return next == CommissionAgreementStatusCompleted || next == CommissionAgreementStatusCancelled
	case CommissionAgreementStatusCompleted:
		switch next {
		case CommissionAgreementStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionAgreement) MoveTo(next CommissionAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionAgreement) Label() string {
	return fmt.Sprintf("%v %v", "commission agreement", c.Code)
}

func (c *CommissionAgreement) NetLoad() float64 {
	return math.Round((c.UnitPrice+float64(c.LeadTimeDays))*100) / 100
}

func (c *CommissionAgreement) Copy() *CommissionAgreement {
	return &CommissionAgreement{
		Code:         c.Code,
		Title:        c.Title,
		Priority:     c.Priority,
		ListPrice:    c.ListPrice,
		Phone:        c.Phone,
		Currency:     c.Currency,
		LeadTimeDays: c.LeadTimeDays,
		StoreID:      c.StoreID,
		UnitPrice:    c.UnitPrice,
		SKU:          c.SKU,
		Status:       c.Status,
	}
}

func (c *CommissionAgreement) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCommissionAgreement starts a commission agreement in status planned.
func NewCommissionAgreement(code string, title string) *CommissionAgreement {
	return &CommissionAgreement{
		Code:         code,
		Title:        title,
		Priority:     0,
		ListPrice:    0.0,
		Phone:        "",
		Currency:     "",
		LeadTimeDays: 0,
		StoreID:      "",
		UnitPrice:    0.0,
		SKU:          "",
		Status:       CommissionAgreementStatusPlanned,
	}
}

// CommissionAgreementRule is a rule a commission agreement must pass. Check returns its problems, or none.
type CommissionAgreementRule interface {
	Check(item *CommissionAgreement) []string
}

type CommissionAgreementRequiredTitleRule struct {
	Message string
}

var _ CommissionAgreementRule = (*CommissionAgreementRequiredTitleRule)(nil)

func (c *CommissionAgreementRequiredTitleRule) Check(item *CommissionAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionAgreementCodePrefixRule struct {
	Prefix string
}

var _ CommissionAgreementRule = (*CommissionAgreementCodePrefixRule)(nil)

func (c *CommissionAgreementCodePrefixRule) Check(item *CommissionAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionAgreementRequiredPhoneRule struct {
	Message string
}

var _ CommissionAgreementRule = (*CommissionAgreementRequiredPhoneRule)(nil)

func (c *CommissionAgreementRequiredPhoneRule) Check(item *CommissionAgreement) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionAgreementRequiredCodeRule struct {
	Message string
}

var _ CommissionAgreementRule = (*CommissionAgreementRequiredCodeRule)(nil)

func (c *CommissionAgreementRequiredCodeRule) Check(item *CommissionAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionAgreementValidator runs every rule of a commission agreement.
type CommissionAgreementValidator struct {
	Rules []CommissionAgreementRule
}

func (c *CommissionAgreementValidator) Validate(item *CommissionAgreement) []string {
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

func (c *CommissionAgreementValidator) RequireValid(item *CommissionAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionAgreementValidator) ValidateAll(items []*CommissionAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionAgreementValidator() *CommissionAgreementValidator {
	return &CommissionAgreementValidator{
		Rules: []CommissionAgreementRule{
			&CommissionAgreementRequiredTitleRule{Message: "commission agreement needs this field"},
			&CommissionAgreementCodePrefixRule{Prefix: "REF"},
			&CommissionAgreementRequiredPhoneRule{Message: "commission agreement needs a value"},
			&CommissionAgreementRequiredCodeRule{Message: "commission agreement needs this field"},
		},
	}
}

// CommissionAgreementStore keeps commission agreements by code.
type CommissionAgreementStore interface {
	Find(code string) (*CommissionAgreement, bool)
	Save(item *CommissionAgreement)
	Remove(code string) bool
	List() []*CommissionAgreement
}

// MemoryCommissionAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCommissionAgreementStore struct {
	Items map[string]*CommissionAgreement
	Order []string
}

var _ CommissionAgreementStore = (*MemoryCommissionAgreementStore)(nil)

func (m *MemoryCommissionAgreementStore) Find(code string) (*CommissionAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionAgreementStore) Save(item *CommissionAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionAgreementStore) Remove(code string) bool {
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

func (m *MemoryCommissionAgreementStore) List() []*CommissionAgreement {
	out := []*CommissionAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionAgreementStore() CommissionAgreementStore {
	return &MemoryCommissionAgreementStore{Items: map[string]*CommissionAgreement{}, Order: []string{}}
}

// CachedCommissionAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCommissionAgreementStore struct {
	Inner  CommissionAgreementStore
	Cache  *cache.TTLCache[*CommissionAgreement]
	Hits   int
	Misses int
}

var _ CommissionAgreementStore = (*CachedCommissionAgreementStore)(nil)

func (c *CachedCommissionAgreementStore) Find(code string) (*CommissionAgreement, bool) {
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

func (c *CachedCommissionAgreementStore) Save(item *CommissionAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionAgreementStore) List() []*CommissionAgreement {
	return c.Inner.List()
}

func NewCachedCommissionAgreementStore(inner CommissionAgreementStore, ttl int, clockValue clock.Clock) CommissionAgreementStore {
	return &CachedCommissionAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionAgreementQuery selects commission agreements. Empty fields match all.
type CommissionAgreementQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (c *CommissionAgreementQuery) Matches(item *CommissionAgreement) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Priority < c.MinPriority {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionAgreementQuery) Apply(items []*CommissionAgreement) []*CommissionAgreement {
	matched := collections.Filter(items, func(candidate *CommissionAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionAgreements(store CommissionAgreementStore, query *CommissionAgreementQuery) []*CommissionAgreement {
	return query.Apply(store.List())
}

// CommissionAgreementStep is one step of the commission agreement calculation.
type CommissionAgreementStep interface {
	Describe() string
	Adjust(item *CommissionAgreement, value float64) float64
}

type CommissionAgreementUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ CommissionAgreementStep = (*CommissionAgreementUnitPriceOffsetAdjuster)(nil)

func (c *CommissionAgreementUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", c.Weight)
}

func (c *CommissionAgreementUnitPriceOffsetAdjuster) Adjust(item *CommissionAgreement, value float64) float64 {
	return value + item.UnitPrice*c.Weight
}

type CapCommissionAgreementAdjuster struct {
	Cap float64
}

var _ CommissionAgreementStep = (*CapCommissionAgreementAdjuster)(nil)

func (c *CapCommissionAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionAgreementAdjuster) Adjust(item *CommissionAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCommissionAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionAgreementStep = (*TieredCommissionAgreementAdjuster)(nil)

func (tcaa *TieredCommissionAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredCommissionAgreementAdjuster) Adjust(item *CommissionAgreement, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

type PercentCommissionAgreementAdjuster struct {
	Percent float64
}

var _ CommissionAgreementStep = (*PercentCommissionAgreementAdjuster)(nil)

func (p *PercentCommissionAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionAgreementAdjuster) Adjust(item *CommissionAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCommissionAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionAgreementStep = (*FlaggedCommissionAgreementAdjuster)(nil)

func (f *FlaggedCommissionAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionAgreementAdjuster) Adjust(item *CommissionAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CommissionAgreementEngine runs the commission agreement steps in order and keeps a trace of each.
type CommissionAgreementEngine struct {
	Steps   []CommissionAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionAgreementEngine) Price(item *CommissionAgreement) float64 {
	current := item.NetLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionAgreementEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionAgreementEngine) EvaluateAll(items []*CommissionAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCommissionAgreementEngine(flagsValue *flags.Registry) *CommissionAgreementEngine {
	return &CommissionAgreementEngine{
		Steps: []CommissionAgreementStep{
			&CommissionAgreementUnitPriceOffsetAdjuster{Weight: 0.44},
			&CapCommissionAgreementAdjuster{Cap: 30653.0},
			&TieredCommissionAgreementAdjuster{
				Bounds: []float64{5256.0, 6500.0, 8877.0},
				Rates:  []float64{1.06, 1.01, 0.83},
			},
			&PercentCommissionAgreementAdjuster{Percent: -12.3},
			&FlaggedCommissionAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-agreement-default",
				Percent: 3.6,
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 31034.0,
	}
}

// CommissionAgreementView how screens and exports show a commission agreement.
type CommissionAgreementView struct {
	CodeText     string
	Title        string
	Priority     string
	ListPrice    string
	Phone        string
	Currency     string
	LeadTimeDays string
	StoreIDText  string
	UnitPrice    string
	SKUText      string
	StatusLabel  string
}

func ToCommissionAgreementView(item *CommissionAgreement) *CommissionAgreementView {
	return &CommissionAgreementView{
		CodeText:     item.Code,
		Title:        item.Title,
		Priority:     strconv.Itoa(item.Priority),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Phone:        item.Phone,
		Currency:     text.Truncate(item.Currency, 80),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StoreIDText:  item.StoreID,
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		SKUText:      text.Truncate(item.SKU, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionAgreementViews(items []*CommissionAgreement) []*CommissionAgreementView {
	views := []*CommissionAgreementView{}
	for _, item := range items {
		views = append(views, ToCommissionAgreementView(item))
	}
	return views
}

func SumCommissionAgreementView(view *CommissionAgreementView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedPriority) + parsedListPrice + float64(parsedLeadTimeDays), nil
}

// CommissionAgreementReport totals of commission agreements by title.
type CommissionAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionAgreementReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCommissionAgreementReport(title string, items []*CommissionAgreement, clockValue clock.Clock) *CommissionAgreementReport {
	groups := collections.GroupBy(items, func(entry *CommissionAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionAgreement) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CommissionAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func CommissionAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCommissionAgreement runs the default retry policy against a probe that succeeds late.
func ProbeCommissionAgreement() int {
	policy := retry.DefaultPolicy("commission-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// CommissionAgreementBudgetFit counts how many amounts fit in a budget of 17535.0, in order.
func CommissionAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17535.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
