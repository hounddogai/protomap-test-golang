package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteProposalStatus where a competitor quote proposal is in its life cycle.
type CompetitorQuoteProposalStatus string

const (
	CompetitorQuoteProposalStatusPlanned    CompetitorQuoteProposalStatus = "planned"
	CompetitorQuoteProposalStatusScheduled  CompetitorQuoteProposalStatus = "scheduled"
	CompetitorQuoteProposalStatusInProgress CompetitorQuoteProposalStatus = "in_progress"
	CompetitorQuoteProposalStatusCompleted  CompetitorQuoteProposalStatus = "completed"
	CompetitorQuoteProposalStatusCancelled  CompetitorQuoteProposalStatus = "cancelled"
)

// CompetitorQuoteProposal is the record of a competitor quote proposal and its current status.
type CompetitorQuoteProposal struct {
	Code        string
	Title       string
	TaxCode     string
	Minimum     float64
	ExternalRef string
	Maximum     float64
	Ceiling     float64
	PackSize    int
	Segment     string
	WindowDays  int
	Revision    int
	Status      CompetitorQuoteProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteProposal) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteProposalStatusCancelled:
		return true
	}
	return false
}

func (c *CompetitorQuoteProposal) CanMoveTo(next CompetitorQuoteProposalStatus) bool {
	switch c.Status {
	case CompetitorQuoteProposalStatusPlanned:
		return next == CompetitorQuoteProposalStatusScheduled || next == CompetitorQuoteProposalStatusCancelled
	case CompetitorQuoteProposalStatusScheduled:
		return next == CompetitorQuoteProposalStatusCancelled
	case CompetitorQuoteProposalStatusInProgress:
		switch next {
		case CompetitorQuoteProposalStatusCompleted, CompetitorQuoteProposalStatusCancelled:
			return true
		}
		return false
	case CompetitorQuoteProposalStatusCompleted:
		return next == CompetitorQuoteProposalStatusCancelled
	}
	return false
}

func (c *CompetitorQuoteProposal) MoveTo(next CompetitorQuoteProposalStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote proposal %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CompetitorQuoteProposal) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote proposal", c.Code)
}

func (c *CompetitorQuoteProposal) NetVolume() float64 {
	return math.Round(float64(c.Revision)*float64(c.WindowDays)*100) / 100
}

func (c *CompetitorQuoteProposal) Copy() *CompetitorQuoteProposal {
	return &CompetitorQuoteProposal{
		Code:        c.Code,
		Title:       c.Title,
		TaxCode:     c.TaxCode,
		Minimum:     c.Minimum,
		ExternalRef: c.ExternalRef,
		Maximum:     c.Maximum,
		Ceiling:     c.Ceiling,
		PackSize:    c.PackSize,
		Segment:     c.Segment,
		WindowDays:  c.WindowDays,
		Revision:    c.Revision,
		Status:      c.Status,
	}
}

func (c *CompetitorQuoteProposal) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCompetitorQuoteProposal starts a competitor quote proposal in status planned.
func NewCompetitorQuoteProposal(code string, title string) *CompetitorQuoteProposal {
	return &CompetitorQuoteProposal{
		Code:        code,
		Title:       title,
		TaxCode:     "",
		Minimum:     0.0,
		ExternalRef: "",
		Maximum:     0.0,
		Ceiling:     0.0,
		PackSize:    0,
		Segment:     "",
		WindowDays:  0,
		Revision:    0,
		Status:      CompetitorQuoteProposalStatusPlanned,
	}
}

// CompetitorQuoteProposalRule is a rule a competitor quote proposal must pass. Check returns its problems, or
// none.
type CompetitorQuoteProposalRule interface {
	Check(item *CompetitorQuoteProposal) []string
}

type CompetitorQuoteProposalCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteProposalRule = (*CompetitorQuoteProposalCodePrefixRule)(nil)

func (c *CompetitorQuoteProposalCodePrefixRule) Check(item *CompetitorQuoteProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteProposalRequiredExternalRefRule struct {
	Message string
}

var _ CompetitorQuoteProposalRule = (*CompetitorQuoteProposalRequiredExternalRefRule)(nil)

func (c *CompetitorQuoteProposalRequiredExternalRefRule) Check(item *CompetitorQuoteProposal) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteProposalCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteProposalRule = (*CompetitorQuoteProposalCeilingRangeRule)(nil)

func (c *CompetitorQuoteProposalCeilingRangeRule) Check(item *CompetitorQuoteProposal) []string {
	value := item.Ceiling
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteProposalAllowedTitleRule struct {
	Allowed []string
}

var _ CompetitorQuoteProposalRule = (*CompetitorQuoteProposalAllowedTitleRule)(nil)

func (c *CompetitorQuoteProposalAllowedTitleRule) Check(item *CompetitorQuoteProposal) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is duplicated", item.Title)}
	}
	return []string{}
}

// CompetitorQuoteProposalValidator runs every rule of a competitor quote proposal.
type CompetitorQuoteProposalValidator struct {
	Rules []CompetitorQuoteProposalRule
}

func (c *CompetitorQuoteProposalValidator) Validate(item *CompetitorQuoteProposal) []string {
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

func (c *CompetitorQuoteProposalValidator) RequireValid(item *CompetitorQuoteProposal) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteProposalValidator) ValidateAll(items []*CompetitorQuoteProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteProposalValidator() *CompetitorQuoteProposalValidator {
	return &CompetitorQuoteProposalValidator{
		Rules: []CompetitorQuoteProposalRule{
			&CompetitorQuoteProposalCodePrefixRule{Prefix: "X"},
			&CompetitorQuoteProposalRequiredExternalRefRule{Message: "competitor quote proposal needs an entry"},
			&CompetitorQuoteProposalCeilingRangeRule{Min: 6.4, Max: 2300.7},
			&CompetitorQuoteProposalAllowedTitleRule{Allowed: []string{"default", "seasonal", "adaptive"}},
		},
	}
}

// CompetitorQuoteProposalStore keeps competitor quote proposals by code.
type CompetitorQuoteProposalStore interface {
	Find(code string) (*CompetitorQuoteProposal, bool)
	Save(item *CompetitorQuoteProposal)
	Remove(code string) bool
	List() []*CompetitorQuoteProposal
}

// MemoryCompetitorQuoteProposalStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteProposalStore struct {
	Items map[string]*CompetitorQuoteProposal
	Order []string
}

var _ CompetitorQuoteProposalStore = (*MemoryCompetitorQuoteProposalStore)(nil)

func (m *MemoryCompetitorQuoteProposalStore) Find(code string) (*CompetitorQuoteProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteProposalStore) Save(item *CompetitorQuoteProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteProposalStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteProposalStore) List() []*CompetitorQuoteProposal {
	out := []*CompetitorQuoteProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteProposalStore() CompetitorQuoteProposalStore {
	return &MemoryCompetitorQuoteProposalStore{Items: map[string]*CompetitorQuoteProposal{}, Order: []string{}}
}

// CachedCompetitorQuoteProposalStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteProposalStore struct {
	Inner  CompetitorQuoteProposalStore
	Cache  *cache.TTLCache[*CompetitorQuoteProposal]
	Hits   int
	Misses int
}

var _ CompetitorQuoteProposalStore = (*CachedCompetitorQuoteProposalStore)(nil)

func (c *CachedCompetitorQuoteProposalStore) Find(code string) (*CompetitorQuoteProposal, bool) {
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

func (c *CachedCompetitorQuoteProposalStore) Save(item *CompetitorQuoteProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteProposalStore) List() []*CompetitorQuoteProposal {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteProposalStore(inner CompetitorQuoteProposalStore, ttl int, clockValue clock.Clock) CompetitorQuoteProposalStore {
	return &CachedCompetitorQuoteProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteProposalQuery selects competitor quote proposals. Empty fields match all.
type CompetitorQuoteProposalQuery struct {
	Segment    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CompetitorQuoteProposalQuery) Matches(item *CompetitorQuoteProposal) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteProposalQuery) Apply(items []*CompetitorQuoteProposal) []*CompetitorQuoteProposal {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteProposal) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteProposals(store CompetitorQuoteProposalStore, query *CompetitorQuoteProposalQuery) []*CompetitorQuoteProposal {
	return query.Apply(store.List())
}

// CompetitorQuoteProposalReport totals of competitor quote proposals by segment.
type CompetitorQuoteProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteProposalReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"segment", "count", "total", "share"})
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

func BuildCompetitorQuoteProposalReport(title string, items []*CompetitorQuoteProposal, clockValue clock.Clock) *CompetitorQuoteProposalReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteProposal) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CompetitorQuoteProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeCompetitorQuoteProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
