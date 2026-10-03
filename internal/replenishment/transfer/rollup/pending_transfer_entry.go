package rollup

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

// PendingTransferEntryStatus where a pending transfer entry is in its life cycle.
type PendingTransferEntryStatus string

const (
	PendingTransferEntryStatusNew     PendingTransferEntryStatus = "new"
	PendingTransferEntryStatusQueued  PendingTransferEntryStatus = "queued"
	PendingTransferEntryStatusRunning PendingTransferEntryStatus = "running"
	PendingTransferEntryStatusDone    PendingTransferEntryStatus = "done"
	PendingTransferEntryStatusFailed  PendingTransferEntryStatus = "failed"
)

// PendingTransferEntry is one pending transfer entry, with what the planners need to act on it.
type PendingTransferEntry struct {
	Code       string
	Title      string
	Version    int
	Attributes map[string]string
	Margin     float64
	Priority   int
	Name       string
	Status     PendingTransferEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingTransferEntry) IsTerminal() bool {
	switch p.Status {
	case PendingTransferEntryStatusFailed:
		return true
	}
	return false
}

func (p *PendingTransferEntry) CanMoveTo(next PendingTransferEntryStatus) bool {
	switch p.Status {
	case PendingTransferEntryStatusNew:
		return next == PendingTransferEntryStatusQueued || next == PendingTransferEntryStatusFailed
	case PendingTransferEntryStatusQueued:
		return next == PendingTransferEntryStatusDone
	case PendingTransferEntryStatusRunning:
		switch next {
		case PendingTransferEntryStatusDone, PendingTransferEntryStatusFailed:
			return true
		}
		return false
	case PendingTransferEntryStatusDone:
		switch next {
		case PendingTransferEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingTransferEntry) MoveTo(next PendingTransferEntryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending transfer entry %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PendingTransferEntry) Label() string {
	return fmt.Sprintf("%v %v", "pending transfer entry", p.Code)
}

func (p *PendingTransferEntry) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PendingTransferEntry) EffectiveExposure() float64 {
	return math.Round((p.Margin+float64(p.Priority))*100) / 100
}

func (p *PendingTransferEntry) Copy() *PendingTransferEntry {
	return &PendingTransferEntry{
		Code:       p.Code,
		Title:      p.Title,
		Version:    p.Version,
		Attributes: p.Attributes,
		Margin:     p.Margin,
		Priority:   p.Priority,
		Name:       p.Name,
		Status:     p.Status,
	}
}

func (p *PendingTransferEntry) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingTransferEntry starts a pending transfer entry in status new.
func NewPendingTransferEntry(code string, title string) *PendingTransferEntry {
	return &PendingTransferEntry{
		Code:       code,
		Title:      title,
		Version:    0,
		Attributes: map[string]string{},
		Margin:     0.0,
		Priority:   0,
		Name:       "",
		Status:     PendingTransferEntryStatusNew,
	}
}

// PendingTransferEntryRule is a rule a pending transfer entry must pass. Check returns its problems, or none.
type PendingTransferEntryRule interface {
	Check(item *PendingTransferEntry) []string
}

type PendingTransferEntryTitleLengthRule struct {
	MaxLength int
}

var _ PendingTransferEntryRule = (*PendingTransferEntryTitleLengthRule)(nil)

func (p *PendingTransferEntryTitleLengthRule) Check(item *PendingTransferEntry) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingTransferEntryCodePrefixRule struct {
	Prefix string
}

var _ PendingTransferEntryRule = (*PendingTransferEntryCodePrefixRule)(nil)

func (p *PendingTransferEntryCodePrefixRule) Check(item *PendingTransferEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingTransferEntryPriorityRangeRule struct {
	Min int
	Max int
}

var _ PendingTransferEntryRule = (*PendingTransferEntryPriorityRangeRule)(nil)

func (p *PendingTransferEntryPriorityRangeRule) Check(item *PendingTransferEntry) []string {
	value := item.Priority
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, p.Max))
	}
	return problems
}

type PendingTransferEntryVersionRangeRule struct {
	Min int
	Max int
}

var _ PendingTransferEntryRule = (*PendingTransferEntryVersionRangeRule)(nil)

func (p *PendingTransferEntryVersionRangeRule) Check(item *PendingTransferEntry) []string {
	value := item.Version
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingTransferEntryMarginRangeRule struct {
	Min float64
	Max float64
}

var _ PendingTransferEntryRule = (*PendingTransferEntryMarginRangeRule)(nil)

func (p *PendingTransferEntryMarginRangeRule) Check(item *PendingTransferEntry) []string {
	value := item.Margin
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingTransferEntryCodeLengthRule struct {
	MaxLength int
}

var _ PendingTransferEntryRule = (*PendingTransferEntryCodeLengthRule)(nil)

func (p *PendingTransferEntryCodeLengthRule) Check(item *PendingTransferEntry) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingTransferEntryValidator runs every rule of a pending transfer entry.
type PendingTransferEntryValidator struct {
	Rules []PendingTransferEntryRule
}

func (p *PendingTransferEntryValidator) Validate(item *PendingTransferEntry) []string {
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

func (p *PendingTransferEntryValidator) RequireValid(item *PendingTransferEntry) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingTransferEntryValidator) ValidateAll(items []*PendingTransferEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingTransferEntryValidator() *PendingTransferEntryValidator {
	return &PendingTransferEntryValidator{
		Rules: []PendingTransferEntryRule{
			&PendingTransferEntryTitleLengthRule{MaxLength: 3600},
			&PendingTransferEntryCodePrefixRule{Prefix: "OPS"},
			&PendingTransferEntryPriorityRangeRule{Min: 32, Max: 255},
			&PendingTransferEntryVersionRangeRule{Min: 64, Max: 86400},
			&PendingTransferEntryMarginRangeRule{Min: 2.1, Max: 2255.4},
			&PendingTransferEntryCodeLengthRule{MaxLength: 1000},
		},
	}
}

// PendingTransferEntryStore keeps pending transfer entries by code.
type PendingTransferEntryStore interface {
	Find(code string) (*PendingTransferEntry, bool)
	Save(item *PendingTransferEntry)
	Remove(code string) bool
	List() []*PendingTransferEntry
}

// MemoryPendingTransferEntryStore keeps records in memory, in the order they were first saved.
type MemoryPendingTransferEntryStore struct {
	Items map[string]*PendingTransferEntry
	Order []string
}

var _ PendingTransferEntryStore = (*MemoryPendingTransferEntryStore)(nil)

func (m *MemoryPendingTransferEntryStore) Find(code string) (*PendingTransferEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingTransferEntryStore) Save(item *PendingTransferEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingTransferEntryStore) Remove(code string) bool {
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

func (m *MemoryPendingTransferEntryStore) List() []*PendingTransferEntry {
	out := []*PendingTransferEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingTransferEntryStore() PendingTransferEntryStore {
	return &MemoryPendingTransferEntryStore{Items: map[string]*PendingTransferEntry{}, Order: []string{}}
}

// CachedPendingTransferEntryStore serves reads from a short-lived cache in front of another store.
type CachedPendingTransferEntryStore struct {
	Inner  PendingTransferEntryStore
	Cache  *cache.TTLCache[*PendingTransferEntry]
	Hits   int
	Misses int
}

var _ PendingTransferEntryStore = (*CachedPendingTransferEntryStore)(nil)

func (c *CachedPendingTransferEntryStore) Find(code string) (*PendingTransferEntry, bool) {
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

func (c *CachedPendingTransferEntryStore) Save(item *PendingTransferEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingTransferEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingTransferEntryStore) List() []*PendingTransferEntry {
	return c.Inner.List()
}

func NewCachedPendingTransferEntryStore(inner PendingTransferEntryStore, ttl int, clockValue clock.Clock) PendingTransferEntryStore {
	return &CachedPendingTransferEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingTransferEntry](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingTransferEntryQuery selects pending transfer entries. Empty fields match all.
type PendingTransferEntryQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (p *PendingTransferEntryQuery) Matches(item *PendingTransferEntry) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Priority < p.MinPriority {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingTransferEntryQuery) Apply(items []*PendingTransferEntry) []*PendingTransferEntry {
	matched := collections.Filter(items, func(candidate *PendingTransferEntry) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingTransferEntries(store PendingTransferEntryStore, query *PendingTransferEntryQuery) []*PendingTransferEntry {
	return query.Apply(store.List())
}

// PendingTransferEntryReport totals of pending transfer entries by title.
type PendingTransferEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingTransferEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingTransferEntryReport) Render() string {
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

func BuildPendingTransferEntryReport(title string, items []*PendingTransferEntry, clockValue clock.Clock) *PendingTransferEntryReport {
	groups := collections.GroupBy(items, func(entry *PendingTransferEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingTransferEntry) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingTransferEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingTransferEntryBudgetFit counts how many amounts fit in a budget of 41333.0, in order.
func PendingTransferEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41333.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePendingTransferEntryCode puts a pending transfer entry code in its canonical PTE- form.
func NormalizePendingTransferEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PTE-") {
		return clean
	}
	return fmt.Sprintf("PTE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PendingTransferEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergePendingTransferEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
