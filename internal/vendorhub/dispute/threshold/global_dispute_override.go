package threshold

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

// GlobalDisputeOverrideStatus where a global dispute override is in its life cycle.
type GlobalDisputeOverrideStatus string

const (
	GlobalDisputeOverrideStatusPlanned    GlobalDisputeOverrideStatus = "planned"
	GlobalDisputeOverrideStatusScheduled  GlobalDisputeOverrideStatus = "scheduled"
	GlobalDisputeOverrideStatusInProgress GlobalDisputeOverrideStatus = "in_progress"
	GlobalDisputeOverrideStatusCompleted  GlobalDisputeOverrideStatus = "completed"
	GlobalDisputeOverrideStatusCancelled  GlobalDisputeOverrideStatus = "cancelled"
)

// GlobalDisputeOverride is one global dispute override, with what the planners need to act on it.
type GlobalDisputeOverride struct {
	Code        string
	Label       string
	Title       string
	Region      string
	Segment     string
	Maximum     float64
	Timezone    string
	ExternalRef string
	Margin      float64
	Country     string
	Sequence    int
	Status      GlobalDisputeOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalDisputeOverride) IsTerminal() bool {
	switch g.Status {
	case GlobalDisputeOverrideStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalDisputeOverride) CanMoveTo(next GlobalDisputeOverrideStatus) bool {
	switch g.Status {
	case GlobalDisputeOverrideStatusPlanned:
		return next == GlobalDisputeOverrideStatusScheduled || next == GlobalDisputeOverrideStatusCompleted
	case GlobalDisputeOverrideStatusScheduled:
		switch next {
		case GlobalDisputeOverrideStatusCompleted, GlobalDisputeOverrideStatusCancelled:
			return true
		}
		return false
	case GlobalDisputeOverrideStatusInProgress:
		switch next {
		case GlobalDisputeOverrideStatusCompleted:
			return true
		}
		return false
	case GlobalDisputeOverrideStatusCompleted:
		switch next {
		case GlobalDisputeOverrideStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalDisputeOverride) MoveTo(next GlobalDisputeOverrideStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global dispute override %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalDisputeOverride) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Label)
}

func (g *GlobalDisputeOverride) NetVolume() float64 {
	return math.Round((g.Maximum+float64(g.Sequence))*100) / 100
}

func (g *GlobalDisputeOverride) Copy() *GlobalDisputeOverride {
	return &GlobalDisputeOverride{
		Code:        g.Code,
		Label:       g.Label,
		Title:       g.Title,
		Region:      g.Region,
		Segment:     g.Segment,
		Maximum:     g.Maximum,
		Timezone:    g.Timezone,
		ExternalRef: g.ExternalRef,
		Margin:      g.Margin,
		Country:     g.Country,
		Sequence:    g.Sequence,
		Status:      g.Status,
	}
}

func (g *GlobalDisputeOverride) GroupKey() string {
	return text.Normalize(g.Region)
}

// NewGlobalDisputeOverride starts a global dispute override in status planned.
func NewGlobalDisputeOverride(code string, label string) *GlobalDisputeOverride {
	return &GlobalDisputeOverride{
		Code:        code,
		Label:       label,
		Title:       "",
		Region:      "",
		Segment:     "",
		Maximum:     0.0,
		Timezone:    "",
		ExternalRef: "",
		Margin:      0.0,
		Country:     "",
		Sequence:    0,
		Status:      GlobalDisputeOverrideStatusPlanned,
	}
}

// GlobalDisputeOverrideRule is a rule a global dispute override must pass. Check returns its problems, or
// none.
type GlobalDisputeOverrideRule interface {
	Check(item *GlobalDisputeOverride) []string
}

type GlobalDisputeOverrideMarginRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalDisputeOverrideRule = (*GlobalDisputeOverrideMarginRangeRule)(nil)

func (g *GlobalDisputeOverrideMarginRangeRule) Check(item *GlobalDisputeOverride) []string {
	value := item.Margin
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalDisputeOverrideLabelLengthRule struct {
	MaxLength int
}

var _ GlobalDisputeOverrideRule = (*GlobalDisputeOverrideLabelLengthRule)(nil)

func (g *GlobalDisputeOverrideLabelLengthRule) Check(item *GlobalDisputeOverride) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDisputeOverrideRequiredLabelRule struct {
	Message string
}

var _ GlobalDisputeOverrideRule = (*GlobalDisputeOverrideRequiredLabelRule)(nil)

func (g *GlobalDisputeOverrideRequiredLabelRule) Check(item *GlobalDisputeOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDisputeOverrideRegionLengthRule struct {
	MaxLength int
}

var _ GlobalDisputeOverrideRule = (*GlobalDisputeOverrideRegionLengthRule)(nil)

func (g *GlobalDisputeOverrideRegionLengthRule) Check(item *GlobalDisputeOverride) []string {
	size := len(item.Region)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDisputeOverrideSequenceRangeRule struct {
	Min int
	Max int
}

var _ GlobalDisputeOverrideRule = (*GlobalDisputeOverrideSequenceRangeRule)(nil)

func (g *GlobalDisputeOverrideSequenceRangeRule) Check(item *GlobalDisputeOverride) []string {
	value := item.Sequence
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalDisputeOverrideValidator runs every rule of a global dispute override.
type GlobalDisputeOverrideValidator struct {
	Rules []GlobalDisputeOverrideRule
}

func (g *GlobalDisputeOverrideValidator) Validate(item *GlobalDisputeOverride) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalDisputeOverrideValidator) RequireValid(item *GlobalDisputeOverride) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalDisputeOverrideValidator) ValidateAll(items []*GlobalDisputeOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalDisputeOverrideValidator() *GlobalDisputeOverrideValidator {
	return &GlobalDisputeOverrideValidator{
		Rules: []GlobalDisputeOverrideRule{
			&GlobalDisputeOverrideMarginRangeRule{Min: 9.6, Max: 2126.7},
			&GlobalDisputeOverrideLabelLengthRule{MaxLength: 255},
			&GlobalDisputeOverrideRequiredLabelRule{Message: "global dispute override needs a value"},
			&GlobalDisputeOverrideRegionLengthRule{MaxLength: 120},
			&GlobalDisputeOverrideSequenceRangeRule{Min: 80, Max: 86400},
		},
	}
}

// GlobalDisputeOverrideStore keeps global dispute overrides by code.
type GlobalDisputeOverrideStore interface {
	Find(code string) (*GlobalDisputeOverride, bool)
	Save(item *GlobalDisputeOverride)
	Remove(code string) bool
	List() []*GlobalDisputeOverride
}

// MemoryGlobalDisputeOverrideStore keeps records in memory, in the order they were first saved.
type MemoryGlobalDisputeOverrideStore struct {
	Items map[string]*GlobalDisputeOverride
	Order []string
}

var _ GlobalDisputeOverrideStore = (*MemoryGlobalDisputeOverrideStore)(nil)

func (m *MemoryGlobalDisputeOverrideStore) Find(code string) (*GlobalDisputeOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalDisputeOverrideStore) Save(item *GlobalDisputeOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalDisputeOverrideStore) Remove(code string) bool {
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

func (m *MemoryGlobalDisputeOverrideStore) List() []*GlobalDisputeOverride {
	out := []*GlobalDisputeOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalDisputeOverrideStore() GlobalDisputeOverrideStore {
	return &MemoryGlobalDisputeOverrideStore{Items: map[string]*GlobalDisputeOverride{}, Order: []string{}}
}

// CachedGlobalDisputeOverrideStore serves reads from a short-lived cache in front of another store.
type CachedGlobalDisputeOverrideStore struct {
	Inner  GlobalDisputeOverrideStore
	Cache  *cache.TTLCache[*GlobalDisputeOverride]
	Hits   int
	Misses int
}

var _ GlobalDisputeOverrideStore = (*CachedGlobalDisputeOverrideStore)(nil)

func (c *CachedGlobalDisputeOverrideStore) Find(code string) (*GlobalDisputeOverride, bool) {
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

func (c *CachedGlobalDisputeOverrideStore) Save(item *GlobalDisputeOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalDisputeOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalDisputeOverrideStore) List() []*GlobalDisputeOverride {
	return c.Inner.List()
}

func NewCachedGlobalDisputeOverrideStore(inner GlobalDisputeOverrideStore, ttl int, clockValue clock.Clock) GlobalDisputeOverrideStore {
	return &CachedGlobalDisputeOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalDisputeOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalDisputeOverrideQuery selects global dispute overrides. Empty fields match all.
type GlobalDisputeOverrideQuery struct {
	Region    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (g *GlobalDisputeOverrideQuery) Matches(item *GlobalDisputeOverride) bool {
	if g.Region != "" && text.Normalize(item.Region) != text.Normalize(g.Region) {
		return false
	}
	if item.Margin < g.MinMargin {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalDisputeOverrideQuery) Apply(items []*GlobalDisputeOverride) []*GlobalDisputeOverride {
	matched := collections.Filter(items, func(candidate *GlobalDisputeOverride) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalDisputeOverrides(store GlobalDisputeOverrideStore, query *GlobalDisputeOverrideQuery) []*GlobalDisputeOverride {
	return query.Apply(store.List())
}

// GlobalDisputeOverrideReport totals of global dispute overrides by region.
type GlobalDisputeOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalDisputeOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalDisputeOverrideReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalDisputeOverrideReport(title string, items []*GlobalDisputeOverride, clockValue clock.Clock) *GlobalDisputeOverrideReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &GlobalDisputeOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalDisputeOverrideCoordinator moves global dispute overrides through their life cycle and keeps a
// journal of what it did.
type GlobalDisputeOverrideCoordinator struct {
	Store     GlobalDisputeOverrideStore
	Validator *GlobalDisputeOverrideValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalDisputeOverrideCoordinator) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalDisputeOverrideCoordinator) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global dispute override %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalDisputeOverrideStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (g *GlobalDisputeOverrideCoordinator) Settle(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global dispute override %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalDisputeOverrideStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (g *GlobalDisputeOverrideCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalDisputeOverrideCoordinator(store GlobalDisputeOverrideStore, clockValue clock.Clock) *GlobalDisputeOverrideCoordinator {
	return &GlobalDisputeOverrideCoordinator{
		Store:     store,
		Validator: DefaultGlobalDisputeOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func GlobalDisputeOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeGlobalDisputeOverrideCode puts a global dispute override code in its canonical GDO- form.
func NormalizeGlobalDisputeOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GDO-") {
		return clean
	}
	return fmt.Sprintf("GDO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalDisputeOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
