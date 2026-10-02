package summary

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

// PrimaryLookbookThresholdStatus where a primary lookbook threshold is in its life cycle.
type PrimaryLookbookThresholdStatus string

const (
	PrimaryLookbookThresholdStatusNew     PrimaryLookbookThresholdStatus = "new"
	PrimaryLookbookThresholdStatusQueued  PrimaryLookbookThresholdStatus = "queued"
	PrimaryLookbookThresholdStatusRunning PrimaryLookbookThresholdStatus = "running"
	PrimaryLookbookThresholdStatusDone    PrimaryLookbookThresholdStatus = "done"
	PrimaryLookbookThresholdStatusFailed  PrimaryLookbookThresholdStatus = "failed"
)

// PrimaryLookbookThreshold is the record of a primary lookbook threshold and its current status.
type PrimaryLookbookThreshold struct {
	Code      string
	Name      string
	StartsAt  int
	Pinned    bool
	ListPrice float64
	Status    PrimaryLookbookThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryLookbookThreshold) IsTerminal() bool {
	switch p.Status {
	case PrimaryLookbookThresholdStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryLookbookThreshold) CanMoveTo(next PrimaryLookbookThresholdStatus) bool {
	switch p.Status {
	case PrimaryLookbookThresholdStatusNew:
		switch next {
		case PrimaryLookbookThresholdStatusQueued, PrimaryLookbookThresholdStatusRunning:
			return true
		}
		return false
	case PrimaryLookbookThresholdStatusQueued:
		switch next {
		case PrimaryLookbookThresholdStatusDone:
			return true
		}
		return false
	case PrimaryLookbookThresholdStatusRunning:
		switch next {
		case PrimaryLookbookThresholdStatusDone, PrimaryLookbookThresholdStatusFailed:
			return true
		}
		return false
	case PrimaryLookbookThresholdStatusDone:
		return next == PrimaryLookbookThresholdStatusFailed
	}
	return false
}

func (p *PrimaryLookbookThreshold) MoveTo(next PrimaryLookbookThresholdStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary lookbook threshold %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryLookbookThreshold) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PrimaryLookbookThreshold) ProjectedLoad() float64 {
	return math.Round((p.ListPrice+float64(p.StartsAt))*100) / 100
}

func (p *PrimaryLookbookThreshold) Copy() *PrimaryLookbookThreshold {
	return &PrimaryLookbookThreshold{
		Code:      p.Code,
		Name:      p.Name,
		StartsAt:  p.StartsAt,
		Pinned:    p.Pinned,
		ListPrice: p.ListPrice,
		Status:    p.Status,
	}
}

func (p *PrimaryLookbookThreshold) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPrimaryLookbookThreshold starts a primary lookbook threshold in status new.
func NewPrimaryLookbookThreshold(code string, name string) *PrimaryLookbookThreshold {
	return &PrimaryLookbookThreshold{
		Code:      code,
		Name:      name,
		StartsAt:  0,
		Pinned:    false,
		ListPrice: 0.0,
		Status:    PrimaryLookbookThresholdStatusNew,
	}
}

// PrimaryLookbookThresholdRule is a rule a primary lookbook threshold must pass. Check returns its problems,
// or none.
type PrimaryLookbookThresholdRule interface {
	Check(item *PrimaryLookbookThreshold) []string
}

type PrimaryLookbookThresholdRequiredCodeRule struct {
	Message string
}

var _ PrimaryLookbookThresholdRule = (*PrimaryLookbookThresholdRequiredCodeRule)(nil)

func (p *PrimaryLookbookThresholdRequiredCodeRule) Check(item *PrimaryLookbookThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryLookbookThresholdStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryLookbookThresholdRule = (*PrimaryLookbookThresholdStartsAtRangeRule)(nil)

func (p *PrimaryLookbookThresholdStartsAtRangeRule) Check(item *PrimaryLookbookThreshold) []string {
	value := item.StartsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryLookbookThresholdPinnedGuardRule struct {
	Limit int
}

var _ PrimaryLookbookThresholdRule = (*PrimaryLookbookThresholdPinnedGuardRule)(nil)

func (p *PrimaryLookbookThresholdPinnedGuardRule) Check(item *PrimaryLookbookThreshold) []string {
	if item.Pinned && item.StartsAt > p.Limit {
		return []string{fmt.Sprintf("starts at %v exceeds %v while pinned", item.StartsAt, p.Limit)}
	}
	return []string{}
}

type PrimaryLookbookThresholdNameLengthRule struct {
	MaxLength int
}

var _ PrimaryLookbookThresholdRule = (*PrimaryLookbookThresholdNameLengthRule)(nil)

func (p *PrimaryLookbookThresholdNameLengthRule) Check(item *PrimaryLookbookThreshold) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryLookbookThresholdCodePrefixRule struct {
	Prefix string
}

var _ PrimaryLookbookThresholdRule = (*PrimaryLookbookThresholdCodePrefixRule)(nil)

func (p *PrimaryLookbookThresholdCodePrefixRule) Check(item *PrimaryLookbookThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PrimaryLookbookThresholdValidator runs every rule of a primary lookbook threshold.
type PrimaryLookbookThresholdValidator struct {
	Rules []PrimaryLookbookThresholdRule
}

func (p *PrimaryLookbookThresholdValidator) Validate(item *PrimaryLookbookThreshold) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryLookbookThresholdValidator) RequireValid(item *PrimaryLookbookThreshold) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryLookbookThresholdValidator) ValidateAll(items []*PrimaryLookbookThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryLookbookThresholdValidator() *PrimaryLookbookThresholdValidator {
	return &PrimaryLookbookThresholdValidator{
		Rules: []PrimaryLookbookThresholdRule{
			&PrimaryLookbookThresholdRequiredCodeRule{Message: "primary lookbook threshold needs this field"},
			&PrimaryLookbookThresholdStartsAtRangeRule{Min: 16, Max: 64},
			&PrimaryLookbookThresholdPinnedGuardRule{Limit: 80},
			&PrimaryLookbookThresholdNameLengthRule{MaxLength: 3600},
			&PrimaryLookbookThresholdCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// PrimaryLookbookThresholdStore keeps primary lookbook thresholds by code.
type PrimaryLookbookThresholdStore interface {
	Find(code string) (*PrimaryLookbookThreshold, bool)
	Save(item *PrimaryLookbookThreshold)
	Remove(code string) bool
	List() []*PrimaryLookbookThreshold
}

// MemoryPrimaryLookbookThresholdStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryLookbookThresholdStore struct {
	Items map[string]*PrimaryLookbookThreshold
	Order []string
}

var _ PrimaryLookbookThresholdStore = (*MemoryPrimaryLookbookThresholdStore)(nil)

func (m *MemoryPrimaryLookbookThresholdStore) Find(code string) (*PrimaryLookbookThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryLookbookThresholdStore) Save(item *PrimaryLookbookThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryLookbookThresholdStore) Remove(code string) bool {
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

func (m *MemoryPrimaryLookbookThresholdStore) List() []*PrimaryLookbookThreshold {
	out := []*PrimaryLookbookThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryLookbookThresholdStore() PrimaryLookbookThresholdStore {
	return &MemoryPrimaryLookbookThresholdStore{
		Items: map[string]*PrimaryLookbookThreshold{},
		Order: []string{},
	}
}

// CachedPrimaryLookbookThresholdStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryLookbookThresholdStore struct {
	Inner  PrimaryLookbookThresholdStore
	Cache  *cache.TTLCache[*PrimaryLookbookThreshold]
	Hits   int
	Misses int
}

var _ PrimaryLookbookThresholdStore = (*CachedPrimaryLookbookThresholdStore)(nil)

func (c *CachedPrimaryLookbookThresholdStore) Find(code string) (*PrimaryLookbookThreshold, bool) {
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

func (c *CachedPrimaryLookbookThresholdStore) Save(item *PrimaryLookbookThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryLookbookThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryLookbookThresholdStore) List() []*PrimaryLookbookThreshold {
	return c.Inner.List()
}

func NewCachedPrimaryLookbookThresholdStore(inner PrimaryLookbookThresholdStore, ttl int, clockValue clock.Clock) PrimaryLookbookThresholdStore {
	return &CachedPrimaryLookbookThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryLookbookThreshold](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryLookbookThresholdQuery selects primary lookbook thresholds. Empty fields match all.
type PrimaryLookbookThresholdQuery struct {
	Name         string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PrimaryLookbookThresholdQuery) Matches(item *PrimaryLookbookThreshold) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryLookbookThresholdQuery) Apply(items []*PrimaryLookbookThreshold) []*PrimaryLookbookThreshold {
	matched := collections.Filter(items, func(candidate *PrimaryLookbookThreshold) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryLookbookThresholds(store PrimaryLookbookThresholdStore, query *PrimaryLookbookThresholdQuery) []*PrimaryLookbookThreshold {
	return query.Apply(store.List())
}

// PrimaryLookbookThresholdReport totals of primary lookbook thresholds by name.
type PrimaryLookbookThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryLookbookThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryLookbookThresholdReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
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

func BuildPrimaryLookbookThresholdReport(title string, items []*PrimaryLookbookThreshold, clockValue clock.Clock) *PrimaryLookbookThresholdReport {
	groups := collections.GroupBy(items, func(entry *PrimaryLookbookThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryLookbookThreshold) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryLookbookThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryLookbookThresholdBudgetFit counts how many amounts fit in a budget of 29631.0, in order.
func PrimaryLookbookThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29631.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePrimaryLookbookThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryLookbookThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PrimaryLookbookThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
