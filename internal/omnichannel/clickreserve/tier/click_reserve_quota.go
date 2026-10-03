package tier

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

// ClickReserveQuotaStatus where a click reserve quota is in its life cycle.
type ClickReserveQuotaStatus string

const (
	ClickReserveQuotaStatusNew     ClickReserveQuotaStatus = "new"
	ClickReserveQuotaStatusQueued  ClickReserveQuotaStatus = "queued"
	ClickReserveQuotaStatusRunning ClickReserveQuotaStatus = "running"
	ClickReserveQuotaStatusDone    ClickReserveQuotaStatus = "done"
	ClickReserveQuotaStatusFailed  ClickReserveQuotaStatus = "failed"
)

// ClickReserveQuota is a click reserve quota as the click reserve team keeps it.
type ClickReserveQuota struct {
	Code      string
	Label     string
	ShelfCode string
	Revision  int
	Notes     string
	ListPrice float64
	Status    ClickReserveQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveQuota) IsTerminal() bool {
	switch c.Status {
	case ClickReserveQuotaStatusFailed:
		return true
	}
	return false
}

func (c *ClickReserveQuota) CanMoveTo(next ClickReserveQuotaStatus) bool {
	switch c.Status {
	case ClickReserveQuotaStatusNew:
		switch next {
		case ClickReserveQuotaStatusRunning, ClickReserveQuotaStatusDone:
			return true
		}
		return false
	case ClickReserveQuotaStatusQueued:
		switch next {
		case ClickReserveQuotaStatusRunning, ClickReserveQuotaStatusDone:
			return true
		}
		return false
	case ClickReserveQuotaStatusRunning:
		switch next {
		case ClickReserveQuotaStatusDone, ClickReserveQuotaStatusFailed:
			return true
		}
		return false
	case ClickReserveQuotaStatusDone:
		return next == ClickReserveQuotaStatusFailed
	}
	return false
}

func (c *ClickReserveQuota) MoveTo(next ClickReserveQuotaStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve quota %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *ClickReserveQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ClickReserveQuota) NetTotal() float64 {
	return math.Round(float64(c.Revision)*c.ListPrice*100) / 100
}

func (c *ClickReserveQuota) Copy() *ClickReserveQuota {
	return &ClickReserveQuota{
		Code:      c.Code,
		Label:     c.Label,
		ShelfCode: c.ShelfCode,
		Revision:  c.Revision,
		Notes:     c.Notes,
		ListPrice: c.ListPrice,
		Status:    c.Status,
	}
}

func (c *ClickReserveQuota) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveQuota starts a click reserve quota in status new.
func NewClickReserveQuota(code string, label string) *ClickReserveQuota {
	return &ClickReserveQuota{
		Code:      code,
		Label:     label,
		ShelfCode: "",
		Revision:  0,
		Notes:     "",
		ListPrice: 0.0,
		Status:    ClickReserveQuotaStatusNew,
	}
}

// ClickReserveQuotaRule is a rule a click reserve quota must pass. Check returns its problems, or none.
type ClickReserveQuotaRule interface {
	Check(item *ClickReserveQuota) []string
}

type ClickReserveQuotaCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveQuotaRule = (*ClickReserveQuotaCodePrefixRule)(nil)

func (c *ClickReserveQuotaCodePrefixRule) Check(item *ClickReserveQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveQuotaRevisionRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveQuotaRule = (*ClickReserveQuotaRevisionRangeRule)(nil)

func (c *ClickReserveQuotaRevisionRangeRule) Check(item *ClickReserveQuota) []string {
	value := item.Revision
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveQuotaRequiredCodeRule struct {
	Message string
}

var _ ClickReserveQuotaRule = (*ClickReserveQuotaRequiredCodeRule)(nil)

func (c *ClickReserveQuotaRequiredCodeRule) Check(item *ClickReserveQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveQuotaRequiredShelfCodeRule struct {
	Message string
}

var _ ClickReserveQuotaRule = (*ClickReserveQuotaRequiredShelfCodeRule)(nil)

func (c *ClickReserveQuotaRequiredShelfCodeRule) Check(item *ClickReserveQuota) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveQuotaCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveQuotaRule = (*ClickReserveQuotaCodeLengthRule)(nil)

func (c *ClickReserveQuotaCodeLengthRule) Check(item *ClickReserveQuota) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClickReserveQuotaValidator runs every rule of a click reserve quota.
type ClickReserveQuotaValidator struct {
	Rules []ClickReserveQuotaRule
}

func (c *ClickReserveQuotaValidator) Validate(item *ClickReserveQuota) []string {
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

func (c *ClickReserveQuotaValidator) RequireValid(item *ClickReserveQuota) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveQuotaValidator) ValidateAll(items []*ClickReserveQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveQuotaValidator() *ClickReserveQuotaValidator {
	return &ClickReserveQuotaValidator{
		Rules: []ClickReserveQuotaRule{
			&ClickReserveQuotaCodePrefixRule{Prefix: "Q"},
			&ClickReserveQuotaRevisionRangeRule{Min: 80, Max: 3600},
			&ClickReserveQuotaRequiredCodeRule{Message: "click reserve quota needs this field"},
			&ClickReserveQuotaRequiredShelfCodeRule{Message: "click reserve quota needs an entry"},
			&ClickReserveQuotaCodeLengthRule{MaxLength: 80},
		},
	}
}

// ClickReserveQuotaStore keeps click reserve quotas by code.
type ClickReserveQuotaStore interface {
	Find(code string) (*ClickReserveQuota, bool)
	Save(item *ClickReserveQuota)
	Remove(code string) bool
	List() []*ClickReserveQuota
}

// MemoryClickReserveQuotaStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveQuotaStore struct {
	Items map[string]*ClickReserveQuota
	Order []string
}

var _ ClickReserveQuotaStore = (*MemoryClickReserveQuotaStore)(nil)

func (m *MemoryClickReserveQuotaStore) Find(code string) (*ClickReserveQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveQuotaStore) Save(item *ClickReserveQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveQuotaStore) Remove(code string) bool {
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

func (m *MemoryClickReserveQuotaStore) List() []*ClickReserveQuota {
	out := []*ClickReserveQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveQuotaStore() ClickReserveQuotaStore {
	return &MemoryClickReserveQuotaStore{Items: map[string]*ClickReserveQuota{}, Order: []string{}}
}

// CachedClickReserveQuotaStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveQuotaStore struct {
	Inner  ClickReserveQuotaStore
	Cache  *cache.TTLCache[*ClickReserveQuota]
	Hits   int
	Misses int
}

var _ ClickReserveQuotaStore = (*CachedClickReserveQuotaStore)(nil)

func (c *CachedClickReserveQuotaStore) Find(code string) (*ClickReserveQuota, bool) {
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

func (c *CachedClickReserveQuotaStore) Save(item *ClickReserveQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveQuotaStore) List() []*ClickReserveQuota {
	return c.Inner.List()
}

func NewCachedClickReserveQuotaStore(inner ClickReserveQuotaStore, ttl int, clockValue clock.Clock) ClickReserveQuotaStore {
	return &CachedClickReserveQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveQuotaQuery selects click reserve quotas. Empty fields match all.
type ClickReserveQuotaQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *ClickReserveQuotaQuery) Matches(item *ClickReserveQuota) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveQuotaQuery) Apply(items []*ClickReserveQuota) []*ClickReserveQuota {
	matched := collections.Filter(items, func(candidate *ClickReserveQuota) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveQuotas(store ClickReserveQuotaStore, query *ClickReserveQuotaQuery) []*ClickReserveQuota {
	return query.Apply(store.List())
}

// ClickReserveQuotaReport totals of click reserve quotas by label.
type ClickReserveQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveQuotaReport) Render() string {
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

func BuildClickReserveQuotaReport(title string, items []*ClickReserveQuota, clockValue clock.Clock) *ClickReserveQuotaReport {
	groups := collections.GroupBy(items, func(entry *ClickReserveQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClickReserveQuota) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ClickReserveQuotaReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveQuotaManager moves click reserve quotas through their life cycle and keeps a journal of what it
// did.
type ClickReserveQuotaManager struct {
	Store     ClickReserveQuotaStore
	Validator *ClickReserveQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveQuotaManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveQuotaManager) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve quota %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveQuotaStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ClickReserveQuotaManager) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve quota %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveQuotaStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ClickReserveQuotaManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClickReserveQuotaManager(store ClickReserveQuotaStore, clockValue clock.Clock) *ClickReserveQuotaManager {
	return &ClickReserveQuotaManager{
		Store:     store,
		Validator: DefaultClickReserveQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClickReserveQuotaBudgetFit counts how many amounts fit in a budget of 84920.0, in order.
func ClickReserveQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84920.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeClickReserveQuotaCode puts a click reserve quota code in its canonical CRQ- form.
func NormalizeClickReserveQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRQ-") {
		return clean
	}
	return fmt.Sprintf("CRQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyClickReserveQuota names the band a click reserve quota score falls in.
func ClassifyClickReserveQuota(score float64) string {
	if score < 41.0 {
		return "watch"
	}
	if score < 52.5 {
		return "elevated"
	}
	if score < 81.4 {
		return "minimal"
	}
	if score < 94.7 {
		return "high"
	}
	return "critical"
}
