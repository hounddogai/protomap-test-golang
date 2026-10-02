package disputesummary

import (
	"fmt"
	"maps"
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

// DisputeMilestoneStatus where a dispute milestone is in its life cycle.
type DisputeMilestoneStatus string

const (
	DisputeMilestoneStatusOpen     DisputeMilestoneStatus = "open"
	DisputeMilestoneStatusInReview DisputeMilestoneStatus = "in_review"
	DisputeMilestoneStatusResolved DisputeMilestoneStatus = "resolved"
	DisputeMilestoneStatusReopened DisputeMilestoneStatus = "reopened"
	DisputeMilestoneStatusArchived DisputeMilestoneStatus = "archived"
)

// DisputeMilestone is a dispute milestone as the dispute team keeps it.
type DisputeMilestone struct {
	Code       string
	Label      string
	Attributes map[string]string
	Visible    bool
	Category   string
	UpdatedAt  int
	Timezone   string
	Status     DisputeMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeMilestone) IsTerminal() bool {
	switch d.Status {
	case DisputeMilestoneStatusArchived:
		return true
	}
	return false
}

func (d *DisputeMilestone) CanMoveTo(next DisputeMilestoneStatus) bool {
	switch d.Status {
	case DisputeMilestoneStatusOpen:
		switch next {
		case DisputeMilestoneStatusInReview, DisputeMilestoneStatusResolved:
			return true
		}
		return false
	case DisputeMilestoneStatusInReview:
		return next == DisputeMilestoneStatusResolved
	case DisputeMilestoneStatusResolved:
		switch next {
		case DisputeMilestoneStatusReopened, DisputeMilestoneStatusArchived:
			return true
		}
		return false
	case DisputeMilestoneStatusReopened:
		switch next {
		case DisputeMilestoneStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeMilestone) MoveTo(next DisputeMilestoneStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute milestone %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DisputeMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "dispute milestone", d.Code)
}

func (d *DisputeMilestone) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DisputeMilestone) MeasuredValue() float64 {
	return float64(d.UpdatedAt)
}

func (d *DisputeMilestone) Copy() *DisputeMilestone {
	return &DisputeMilestone{
		Code:       d.Code,
		Label:      d.Label,
		Attributes: d.Attributes,
		Visible:    d.Visible,
		Category:   d.Category,
		UpdatedAt:  d.UpdatedAt,
		Timezone:   d.Timezone,
		Status:     d.Status,
	}
}

func (d *DisputeMilestone) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDisputeMilestone starts a dispute milestone in status open.
func NewDisputeMilestone(code string, label string) *DisputeMilestone {
	return &DisputeMilestone{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		Visible:    false,
		Category:   "",
		UpdatedAt:  0,
		Timezone:   "",
		Status:     DisputeMilestoneStatusOpen,
	}
}

// DisputeMilestoneRule is a rule a dispute milestone must pass. Check returns its problems, or none.
type DisputeMilestoneRule interface {
	Check(item *DisputeMilestone) []string
}

type DisputeMilestoneRequiredLabelRule struct {
	Message string
}

var _ DisputeMilestoneRule = (*DisputeMilestoneRequiredLabelRule)(nil)

func (d *DisputeMilestoneRequiredLabelRule) Check(item *DisputeMilestone) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeMilestoneUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ DisputeMilestoneRule = (*DisputeMilestoneUpdatedAtRangeRule)(nil)

func (d *DisputeMilestoneUpdatedAtRangeRule) Check(item *DisputeMilestone) []string {
	value := item.UpdatedAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DisputeMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ DisputeMilestoneRule = (*DisputeMilestoneCodeLengthRule)(nil)

func (d *DisputeMilestoneCodeLengthRule) Check(item *DisputeMilestone) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeMilestoneRequiredCategoryRule struct {
	Message string
}

var _ DisputeMilestoneRule = (*DisputeMilestoneRequiredCategoryRule)(nil)

func (d *DisputeMilestoneRequiredCategoryRule) Check(item *DisputeMilestone) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeMilestoneValidator runs every rule of a dispute milestone.
type DisputeMilestoneValidator struct {
	Rules []DisputeMilestoneRule
}

func (d *DisputeMilestoneValidator) Validate(item *DisputeMilestone) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DisputeMilestoneValidator) RequireValid(item *DisputeMilestone) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeMilestoneValidator) ValidateAll(items []*DisputeMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeMilestoneValidator() *DisputeMilestoneValidator {
	return &DisputeMilestoneValidator{
		Rules: []DisputeMilestoneRule{
			&DisputeMilestoneRequiredLabelRule{Message: "dispute milestone needs this field"},
			&DisputeMilestoneUpdatedAtRangeRule{Min: 80, Max: 3600},
			&DisputeMilestoneCodeLengthRule{MaxLength: 16},
			&DisputeMilestoneRequiredCategoryRule{Message: "dispute milestone needs a value"},
		},
	}
}

// DisputeMilestoneStore keeps dispute milestones by code.
type DisputeMilestoneStore interface {
	Find(code string) (*DisputeMilestone, bool)
	Save(item *DisputeMilestone)
	Remove(code string) bool
	List() []*DisputeMilestone
}

// MemoryDisputeMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryDisputeMilestoneStore struct {
	Items map[string]*DisputeMilestone
	Order []string
}

var _ DisputeMilestoneStore = (*MemoryDisputeMilestoneStore)(nil)

func (m *MemoryDisputeMilestoneStore) Find(code string) (*DisputeMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeMilestoneStore) Save(item *DisputeMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeMilestoneStore) Remove(code string) bool {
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

func (m *MemoryDisputeMilestoneStore) List() []*DisputeMilestone {
	out := []*DisputeMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeMilestoneStore() DisputeMilestoneStore {
	return &MemoryDisputeMilestoneStore{Items: map[string]*DisputeMilestone{}, Order: []string{}}
}

// CachedDisputeMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedDisputeMilestoneStore struct {
	Inner  DisputeMilestoneStore
	Cache  *cache.TTLCache[*DisputeMilestone]
	Hits   int
	Misses int
}

var _ DisputeMilestoneStore = (*CachedDisputeMilestoneStore)(nil)

func (c *CachedDisputeMilestoneStore) Find(code string) (*DisputeMilestone, bool) {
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

func (c *CachedDisputeMilestoneStore) Save(item *DisputeMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeMilestoneStore) List() []*DisputeMilestone {
	return c.Inner.List()
}

func NewCachedDisputeMilestoneStore(inner DisputeMilestoneStore, ttl int, clockValue clock.Clock) DisputeMilestoneStore {
	return &CachedDisputeMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeMilestoneQuery selects dispute milestones. Empty fields match all.
type DisputeMilestoneQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (d *DisputeMilestoneQuery) Matches(item *DisputeMilestone) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.UpdatedAt < d.MinUpdatedAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeMilestoneQuery) Apply(items []*DisputeMilestone) []*DisputeMilestone {
	matched := collections.Filter(items, func(candidate *DisputeMilestone) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeMilestones(store DisputeMilestoneStore, query *DisputeMilestoneQuery) []*DisputeMilestone {
	return query.Apply(store.List())
}

// DisputeMilestoneReport totals of dispute milestones by category.
type DisputeMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeMilestoneReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeMilestoneReport(title string, items []*DisputeMilestone, clockValue clock.Clock) *DisputeMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &DisputeMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeDisputeMilestoneCode puts a dispute milestone code in its canonical DM- form.
func NormalizeDisputeMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DM-") {
		return clean
	}
	return fmt.Sprintf("DM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// DisputeMilestoneBudgetFit counts how many amounts fit in a budget of 29349.0, in order.
func DisputeMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29349.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DisputeMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
