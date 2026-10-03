package checkpoint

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

// CappedCashDrawerAgreementStatus where a capped cash drawer agreement is in its life cycle.
type CappedCashDrawerAgreementStatus string

const (
	CappedCashDrawerAgreementStatusPlanned    CappedCashDrawerAgreementStatus = "planned"
	CappedCashDrawerAgreementStatusScheduled  CappedCashDrawerAgreementStatus = "scheduled"
	CappedCashDrawerAgreementStatusInProgress CappedCashDrawerAgreementStatus = "in_progress"
	CappedCashDrawerAgreementStatusCompleted  CappedCashDrawerAgreementStatus = "completed"
	CappedCashDrawerAgreementStatusCancelled  CappedCashDrawerAgreementStatus = "cancelled"
)

// CappedCashDrawerAgreement is a capped cash drawer agreement. Its code is unique within a tenant.
type CappedCashDrawerAgreement struct {
	Code        string
	Label       string
	SKU         string
	ExternalRef string
	Currency    string
	UpdatedAt   int
	CreatedAt   int
	Tags        []string
	Status      CappedCashDrawerAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCashDrawerAgreement) IsTerminal() bool {
	switch c.Status {
	case CappedCashDrawerAgreementStatusCancelled:
		return true
	}
	return false
}

func (c *CappedCashDrawerAgreement) CanMoveTo(next CappedCashDrawerAgreementStatus) bool {
	switch c.Status {
	case CappedCashDrawerAgreementStatusPlanned:
		switch next {
		case CappedCashDrawerAgreementStatusScheduled, CappedCashDrawerAgreementStatusCancelled:
			return true
		}
		return false
	case CappedCashDrawerAgreementStatusScheduled:
		switch next {
		case CappedCashDrawerAgreementStatusInProgress:
			return true
		}
		return false
	case CappedCashDrawerAgreementStatusInProgress:
		return next == CappedCashDrawerAgreementStatusCompleted || next == CappedCashDrawerAgreementStatusCancelled
	case CappedCashDrawerAgreementStatusCompleted:
		switch next {
		case CappedCashDrawerAgreementStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CappedCashDrawerAgreement) MoveTo(next CappedCashDrawerAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped cash drawer agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CappedCashDrawerAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CappedCashDrawerAgreement) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CappedCashDrawerAgreement) WeightedTotal() float64 {
	return math.Round((float64(c.UpdatedAt)+float64(c.CreatedAt))*100) / 100
}

func (c *CappedCashDrawerAgreement) Copy() *CappedCashDrawerAgreement {
	return &CappedCashDrawerAgreement{
		Code:        c.Code,
		Label:       c.Label,
		SKU:         c.SKU,
		ExternalRef: c.ExternalRef,
		Currency:    c.Currency,
		UpdatedAt:   c.UpdatedAt,
		CreatedAt:   c.CreatedAt,
		Tags:        c.Tags,
		Status:      c.Status,
	}
}

func (c *CappedCashDrawerAgreement) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedCashDrawerAgreement starts a capped cash drawer agreement in status planned.
func NewCappedCashDrawerAgreement(code string, label string) *CappedCashDrawerAgreement {
	return &CappedCashDrawerAgreement{
		Code:        code,
		Label:       label,
		SKU:         "",
		ExternalRef: "",
		Currency:    "",
		UpdatedAt:   0,
		CreatedAt:   0,
		Tags:        []string{},
		Status:      CappedCashDrawerAgreementStatusPlanned,
	}
}

// CappedCashDrawerAgreementRule is a rule a capped cash drawer agreement must pass. Check returns its
// problems, or none.
type CappedCashDrawerAgreementRule interface {
	Check(item *CappedCashDrawerAgreement) []string
}

type CappedCashDrawerAgreementCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ CappedCashDrawerAgreementRule = (*CappedCashDrawerAgreementCreatedAtRangeRule)(nil)

func (c *CappedCashDrawerAgreementCreatedAtRangeRule) Check(item *CappedCashDrawerAgreement) []string {
	value := item.CreatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedCashDrawerAgreementUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ CappedCashDrawerAgreementRule = (*CappedCashDrawerAgreementUpdatedAtRangeRule)(nil)

func (c *CappedCashDrawerAgreementUpdatedAtRangeRule) Check(item *CappedCashDrawerAgreement) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, c.Max))
	}
	return problems
}

type CappedCashDrawerAgreementRequiredSKURule struct {
	Message string
}

var _ CappedCashDrawerAgreementRule = (*CappedCashDrawerAgreementRequiredSKURule)(nil)

func (c *CappedCashDrawerAgreementRequiredSKURule) Check(item *CappedCashDrawerAgreement) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedCashDrawerAgreementCodePrefixRule struct {
	Prefix string
}

var _ CappedCashDrawerAgreementRule = (*CappedCashDrawerAgreementCodePrefixRule)(nil)

func (c *CappedCashDrawerAgreementCodePrefixRule) Check(item *CappedCashDrawerAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedCashDrawerAgreementLabelLengthRule struct {
	MaxLength int
}

var _ CappedCashDrawerAgreementRule = (*CappedCashDrawerAgreementLabelLengthRule)(nil)

func (c *CappedCashDrawerAgreementLabelLengthRule) Check(item *CappedCashDrawerAgreement) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedCashDrawerAgreementValidator runs every rule of a capped cash drawer agreement.
type CappedCashDrawerAgreementValidator struct {
	Rules []CappedCashDrawerAgreementRule
}

func (c *CappedCashDrawerAgreementValidator) Validate(item *CappedCashDrawerAgreement) []string {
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

func (c *CappedCashDrawerAgreementValidator) RequireValid(item *CappedCashDrawerAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCashDrawerAgreementValidator) ValidateAll(items []*CappedCashDrawerAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCashDrawerAgreementValidator() *CappedCashDrawerAgreementValidator {
	return &CappedCashDrawerAgreementValidator{
		Rules: []CappedCashDrawerAgreementRule{
			&CappedCashDrawerAgreementCreatedAtRangeRule{Min: 80, Max: 3600},
			&CappedCashDrawerAgreementUpdatedAtRangeRule{Min: 80, Max: 1000},
			&CappedCashDrawerAgreementRequiredSKURule{Message: "capped cash drawer agreement needs a value"},
			&CappedCashDrawerAgreementCodePrefixRule{Prefix: "X"},
			&CappedCashDrawerAgreementLabelLengthRule{MaxLength: 120},
		},
	}
}

// CappedCashDrawerAgreementStore keeps capped cash drawer agreements by code.
type CappedCashDrawerAgreementStore interface {
	Find(code string) (*CappedCashDrawerAgreement, bool)
	Save(item *CappedCashDrawerAgreement)
	Remove(code string) bool
	List() []*CappedCashDrawerAgreement
}

// MemoryCappedCashDrawerAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCappedCashDrawerAgreementStore struct {
	Items map[string]*CappedCashDrawerAgreement
	Order []string
}

var _ CappedCashDrawerAgreementStore = (*MemoryCappedCashDrawerAgreementStore)(nil)

func (m *MemoryCappedCashDrawerAgreementStore) Find(code string) (*CappedCashDrawerAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedCashDrawerAgreementStore) Save(item *CappedCashDrawerAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedCashDrawerAgreementStore) Remove(code string) bool {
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

func (m *MemoryCappedCashDrawerAgreementStore) List() []*CappedCashDrawerAgreement {
	out := []*CappedCashDrawerAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedCashDrawerAgreementStore() CappedCashDrawerAgreementStore {
	return &MemoryCappedCashDrawerAgreementStore{
		Items: map[string]*CappedCashDrawerAgreement{},
		Order: []string{},
	}
}

// CachedCappedCashDrawerAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCappedCashDrawerAgreementStore struct {
	Inner  CappedCashDrawerAgreementStore
	Cache  *cache.TTLCache[*CappedCashDrawerAgreement]
	Hits   int
	Misses int
}

var _ CappedCashDrawerAgreementStore = (*CachedCappedCashDrawerAgreementStore)(nil)

func (c *CachedCappedCashDrawerAgreementStore) Find(code string) (*CappedCashDrawerAgreement, bool) {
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

func (c *CachedCappedCashDrawerAgreementStore) Save(item *CappedCashDrawerAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedCashDrawerAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedCashDrawerAgreementStore) List() []*CappedCashDrawerAgreement {
	return c.Inner.List()
}

func NewCachedCappedCashDrawerAgreementStore(inner CappedCashDrawerAgreementStore, ttl int, clockValue clock.Clock) CappedCashDrawerAgreementStore {
	return &CachedCappedCashDrawerAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedCashDrawerAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedCashDrawerAgreementQuery selects capped cash drawer agreements. Empty fields match all.
type CappedCashDrawerAgreementQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CappedCashDrawerAgreementQuery) Matches(item *CappedCashDrawerAgreement) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedCashDrawerAgreementQuery) Apply(items []*CappedCashDrawerAgreement) []*CappedCashDrawerAgreement {
	matched := collections.Filter(items, func(candidate *CappedCashDrawerAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedCashDrawerAgreements(store CappedCashDrawerAgreementStore, query *CappedCashDrawerAgreementQuery) []*CappedCashDrawerAgreement {
	return query.Apply(store.List())
}

// CappedCashDrawerAgreementReport totals of capped cash drawer agreements by label.
type CappedCashDrawerAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedCashDrawerAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedCashDrawerAgreementReport) Render() string {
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

func BuildCappedCashDrawerAgreementReport(title string, items []*CappedCashDrawerAgreement, clockValue clock.Clock) *CappedCashDrawerAgreementReport {
	groups := collections.GroupBy(items, func(entry *CappedCashDrawerAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedCashDrawerAgreement) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedCashDrawerAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedCashDrawerAgreementBudgetFit counts how many amounts fit in a budget of 19277.0, in order.
func CappedCashDrawerAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19277.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedCashDrawerAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func CappedCashDrawerAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedCashDrawerAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
