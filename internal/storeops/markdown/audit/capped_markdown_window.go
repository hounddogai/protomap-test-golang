package audit

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedMarkdownWindowStatus where a capped markdown window is in its life cycle.
type CappedMarkdownWindowStatus string

const (
	CappedMarkdownWindowStatusIdle     CappedMarkdownWindowStatus = "idle"
	CappedMarkdownWindowStatusWarming  CappedMarkdownWindowStatus = "warming"
	CappedMarkdownWindowStatusReady    CappedMarkdownWindowStatus = "ready"
	CappedMarkdownWindowStatusDraining CappedMarkdownWindowStatus = "draining"
	CappedMarkdownWindowStatusStopped  CappedMarkdownWindowStatus = "stopped"
)

// CappedMarkdownWindow is the record of a capped markdown window and its current status.
type CappedMarkdownWindow struct {
	Code         string
	Label        string
	Unit         string
	Approved     bool
	GraceDays    int
	Timezone     string
	ContactEmail string
	Summary      string
	Status       CappedMarkdownWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedMarkdownWindow) IsTerminal() bool {
	switch c.Status {
	case CappedMarkdownWindowStatusStopped:
		return true
	}
	return false
}

func (c *CappedMarkdownWindow) CanMoveTo(next CappedMarkdownWindowStatus) bool {
	switch c.Status {
	case CappedMarkdownWindowStatusIdle:
		switch next {
		case CappedMarkdownWindowStatusDraining:
			return true
		}
		return false
	case CappedMarkdownWindowStatusWarming:
		switch next {
		case CappedMarkdownWindowStatusDraining:
			return true
		}
		return false
	case CappedMarkdownWindowStatusReady:
		return next == CappedMarkdownWindowStatusStopped
	case CappedMarkdownWindowStatusDraining:
		return next == CappedMarkdownWindowStatusStopped
	}
	return false
}

func (c *CappedMarkdownWindow) MoveTo(next CappedMarkdownWindowStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped markdown window %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedMarkdownWindow) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped markdown window", c.Code)
}

func (c *CappedMarkdownWindow) MeasuredValue() float64 {
	return float64(c.GraceDays)
}

func (c *CappedMarkdownWindow) Copy() *CappedMarkdownWindow {
	return &CappedMarkdownWindow{
		Code:         c.Code,
		Label:        c.Label,
		Unit:         c.Unit,
		Approved:     c.Approved,
		GraceDays:    c.GraceDays,
		Timezone:     c.Timezone,
		ContactEmail: c.ContactEmail,
		Summary:      c.Summary,
		Status:       c.Status,
	}
}

func (c *CappedMarkdownWindow) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedMarkdownWindow starts a capped markdown window in status idle.
func NewCappedMarkdownWindow(code string, label string) *CappedMarkdownWindow {
	return &CappedMarkdownWindow{
		Code:         code,
		Label:        label,
		Unit:         "",
		Approved:     false,
		GraceDays:    0,
		Timezone:     "",
		ContactEmail: "",
		Summary:      "",
		Status:       CappedMarkdownWindowStatusIdle,
	}
}

// CappedMarkdownWindowRule is a rule a capped markdown window must pass. Check returns its problems, or none.
type CappedMarkdownWindowRule interface {
	Check(item *CappedMarkdownWindow) []string
}

type CappedMarkdownWindowLabelLengthRule struct {
	MaxLength int
}

var _ CappedMarkdownWindowRule = (*CappedMarkdownWindowLabelLengthRule)(nil)

func (c *CappedMarkdownWindowLabelLengthRule) Check(item *CappedMarkdownWindow) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedMarkdownWindowRequiredCodeRule struct {
	Message string
}

var _ CappedMarkdownWindowRule = (*CappedMarkdownWindowRequiredCodeRule)(nil)

func (c *CappedMarkdownWindowRequiredCodeRule) Check(item *CappedMarkdownWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedMarkdownWindowCodePrefixRule struct {
	Prefix string
}

var _ CappedMarkdownWindowRule = (*CappedMarkdownWindowCodePrefixRule)(nil)

func (c *CappedMarkdownWindowCodePrefixRule) Check(item *CappedMarkdownWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedMarkdownWindowAllowedTimezoneRule struct {
	Allowed []string
}

var _ CappedMarkdownWindowRule = (*CappedMarkdownWindowAllowedTimezoneRule)(nil)

func (c *CappedMarkdownWindowAllowedTimezoneRule) Check(item *CappedMarkdownWindow) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is stale", item.Timezone)}
	}
	return []string{}
}

type CappedMarkdownWindowRequiredLabelRule struct {
	Message string
}

var _ CappedMarkdownWindowRule = (*CappedMarkdownWindowRequiredLabelRule)(nil)

func (c *CappedMarkdownWindowRequiredLabelRule) Check(item *CappedMarkdownWindow) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedMarkdownWindowCodeLengthRule struct {
	MaxLength int
}

var _ CappedMarkdownWindowRule = (*CappedMarkdownWindowCodeLengthRule)(nil)

func (c *CappedMarkdownWindowCodeLengthRule) Check(item *CappedMarkdownWindow) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedMarkdownWindowValidator runs every rule of a capped markdown window.
type CappedMarkdownWindowValidator struct {
	Rules []CappedMarkdownWindowRule
}

func (c *CappedMarkdownWindowValidator) Validate(item *CappedMarkdownWindow) []string {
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

func (c *CappedMarkdownWindowValidator) RequireValid(item *CappedMarkdownWindow) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedMarkdownWindowValidator) ValidateAll(items []*CappedMarkdownWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedMarkdownWindowValidator() *CappedMarkdownWindowValidator {
	return &CappedMarkdownWindowValidator{
		Rules: []CappedMarkdownWindowRule{
			&CappedMarkdownWindowLabelLengthRule{MaxLength: 16},
			&CappedMarkdownWindowRequiredCodeRule{Message: "capped markdown window needs this field"},
			&CappedMarkdownWindowCodePrefixRule{Prefix: "ACM"},
			&CappedMarkdownWindowAllowedTimezoneRule{Allowed: []string{"fallback", "global"}},
			&CappedMarkdownWindowRequiredLabelRule{Message: "capped markdown window needs a value"},
			&CappedMarkdownWindowCodeLengthRule{MaxLength: 1000},
		},
	}
}

// CappedMarkdownWindowStore keeps capped markdown windows by code.
type CappedMarkdownWindowStore interface {
	Find(code string) (*CappedMarkdownWindow, bool)
	Save(item *CappedMarkdownWindow)
	Remove(code string) bool
	List() []*CappedMarkdownWindow
}

// MemoryCappedMarkdownWindowStore keeps records in memory, in the order they were first saved.
type MemoryCappedMarkdownWindowStore struct {
	Items map[string]*CappedMarkdownWindow
	Order []string
}

var _ CappedMarkdownWindowStore = (*MemoryCappedMarkdownWindowStore)(nil)

func (m *MemoryCappedMarkdownWindowStore) Find(code string) (*CappedMarkdownWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedMarkdownWindowStore) Save(item *CappedMarkdownWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedMarkdownWindowStore) Remove(code string) bool {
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

func (m *MemoryCappedMarkdownWindowStore) List() []*CappedMarkdownWindow {
	out := []*CappedMarkdownWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedMarkdownWindowStore() CappedMarkdownWindowStore {
	return &MemoryCappedMarkdownWindowStore{Items: map[string]*CappedMarkdownWindow{}, Order: []string{}}
}

// CachedCappedMarkdownWindowStore serves reads from a short-lived cache in front of another store.
type CachedCappedMarkdownWindowStore struct {
	Inner  CappedMarkdownWindowStore
	Cache  *cache.TTLCache[*CappedMarkdownWindow]
	Hits   int
	Misses int
}

var _ CappedMarkdownWindowStore = (*CachedCappedMarkdownWindowStore)(nil)

func (c *CachedCappedMarkdownWindowStore) Find(code string) (*CappedMarkdownWindow, bool) {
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

func (c *CachedCappedMarkdownWindowStore) Save(item *CappedMarkdownWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedMarkdownWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedMarkdownWindowStore) List() []*CappedMarkdownWindow {
	return c.Inner.List()
}

func NewCachedCappedMarkdownWindowStore(inner CappedMarkdownWindowStore, ttl int, clockValue clock.Clock) CappedMarkdownWindowStore {
	return &CachedCappedMarkdownWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedMarkdownWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedMarkdownWindowQuery selects capped markdown windows. Empty fields match all.
type CappedMarkdownWindowQuery struct {
	Unit         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *CappedMarkdownWindowQuery) Matches(item *CappedMarkdownWindow) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedMarkdownWindowQuery) Apply(items []*CappedMarkdownWindow) []*CappedMarkdownWindow {
	matched := collections.Filter(items, func(candidate *CappedMarkdownWindow) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedMarkdownWindows(store CappedMarkdownWindowStore, query *CappedMarkdownWindowQuery) []*CappedMarkdownWindow {
	return query.Apply(store.List())
}

// CappedMarkdownWindowReport totals of capped markdown windows by unit.
type CappedMarkdownWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedMarkdownWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedMarkdownWindowReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildCappedMarkdownWindowReport(title string, items []*CappedMarkdownWindow, clockValue clock.Clock) *CappedMarkdownWindowReport {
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
	return &CappedMarkdownWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyCappedMarkdownWindow names the band a capped markdown window score falls in.
func ClassifyCappedMarkdownWindow(score float64) string {
	if score < 43.6 {
		return "low"
	}
	if score < 64.8 {
		return "medium"
	}
	return "elevated"
}

// ProbeCappedMarkdownWindow runs the default retry policy against a probe that succeeds late.
func ProbeCappedMarkdownWindow() int {
	policy := retry.DefaultPolicy("capped-markdown-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
