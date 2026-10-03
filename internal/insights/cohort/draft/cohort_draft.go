// Package draft holds the cohort draft records of insights's cohort work, and the rules, stores, and
// calculations around them.
package draft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortDraftStatus where a cohort draft is in its life cycle.
type CohortDraftStatus string

const (
	CohortDraftStatusRequested CohortDraftStatus = "requested"
	CohortDraftStatusGranted   CohortDraftStatus = "granted"
	CohortDraftStatusRevoked   CohortDraftStatus = "revoked"
	CohortDraftStatusExpired   CohortDraftStatus = "expired"
)

// CohortDraft is a cohort draft as the cohort team keeps it.
type CohortDraft struct {
	Code      string
	Label     string
	Limit     int
	Threshold float64
	Source    string
	ListPrice float64
	Archived  bool
	SKU       string
	VendorID  string
	Category  string
	Rate      float64
	Status    CohortDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortDraft) IsTerminal() bool {
	switch c.Status {
	case CohortDraftStatusExpired:
		return true
	}
	return false
}

func (c *CohortDraft) CanMoveTo(next CohortDraftStatus) bool {
	switch c.Status {
	case CohortDraftStatusRequested:
		return next == CohortDraftStatusGranted || next == CohortDraftStatusRevoked
	case CohortDraftStatusGranted:
		return next == CohortDraftStatusRevoked || next == CohortDraftStatusExpired
	case CohortDraftStatusRevoked:
		return next == CohortDraftStatusExpired
	}
	return false
}

func (c *CohortDraft) MoveTo(next CohortDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortDraft) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CohortDraft) EffectiveTotal() float64 {
	return math.Round(c.Threshold*float64(c.Limit)*100) / 100
}

func (c *CohortDraft) Copy() *CohortDraft {
	return &CohortDraft{
		Code:      c.Code,
		Label:     c.Label,
		Limit:     c.Limit,
		Threshold: c.Threshold,
		Source:    c.Source,
		ListPrice: c.ListPrice,
		Archived:  c.Archived,
		SKU:       c.SKU,
		VendorID:  c.VendorID,
		Category:  c.Category,
		Rate:      c.Rate,
		Status:    c.Status,
	}
}

func (c *CohortDraft) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCohortDraft starts a cohort draft in status requested.
func NewCohortDraft(code string, label string) *CohortDraft {
	return &CohortDraft{
		Code:      code,
		Label:     label,
		Limit:     0,
		Threshold: 0.0,
		Source:    "",
		ListPrice: 0.0,
		Archived:  false,
		SKU:       "",
		VendorID:  "",
		Category:  "",
		Rate:      0.0,
		Status:    CohortDraftStatusRequested,
	}
}

// CohortDraftRule is a rule a cohort draft must pass. Check returns its problems, or none.
type CohortDraftRule interface {
	Check(item *CohortDraft) []string
}

type CohortDraftArchivedGuardRule struct {
	Limit int
}

var _ CohortDraftRule = (*CohortDraftArchivedGuardRule)(nil)

func (c *CohortDraftArchivedGuardRule) Check(item *CohortDraft) []string {
	if item.Archived && item.Limit > c.Limit {
		return []string{fmt.Sprintf("limit %v exceeds %v while archived", item.Limit, c.Limit)}
	}
	return []string{}
}

type CohortDraftLimitRangeRule struct {
	Min int
	Max int
}

var _ CohortDraftRule = (*CohortDraftLimitRangeRule)(nil)

func (c *CohortDraftLimitRangeRule) Check(item *CohortDraft) []string {
	value := item.Limit
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, c.Max))
	}
	return problems
}

type CohortDraftRateRangeRule struct {
	Min float64
	Max float64
}

var _ CohortDraftRule = (*CohortDraftRateRangeRule)(nil)

func (c *CohortDraftRateRangeRule) Check(item *CohortDraft) []string {
	value := item.Rate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, c.Max))
	}
	return problems
}

type CohortDraftThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CohortDraftRule = (*CohortDraftThresholdRangeRule)(nil)

func (c *CohortDraftThresholdRangeRule) Check(item *CohortDraft) []string {
	value := item.Threshold
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, c.Max))
	}
	return problems
}

type CohortDraftLabelLengthRule struct {
	MaxLength int
}

var _ CohortDraftRule = (*CohortDraftLabelLengthRule)(nil)

func (c *CohortDraftLabelLengthRule) Check(item *CohortDraft) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CohortDraftValidator runs every rule of a cohort draft.
type CohortDraftValidator struct {
	Rules []CohortDraftRule
}

func (c *CohortDraftValidator) Validate(item *CohortDraft) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortDraftValidator) RequireValid(item *CohortDraft) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortDraftValidator) ValidateAll(items []*CohortDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortDraftValidator() *CohortDraftValidator {
	return &CohortDraftValidator{
		Rules: []CohortDraftRule{
			&CohortDraftArchivedGuardRule{Limit: 32},
			&CohortDraftLimitRangeRule{Min: 64, Max: 3600},
			&CohortDraftRateRangeRule{Min: 6.9, Max: 1828.8},
			&CohortDraftThresholdRangeRule{Min: 2.1, Max: 575.6},
			&CohortDraftLabelLengthRule{MaxLength: 80},
		},
	}
}

// CohortDraftStore keeps cohort drafts by code.
type CohortDraftStore interface {
	Find(code string) (*CohortDraft, bool)
	Save(item *CohortDraft)
	Remove(code string) bool
	List() []*CohortDraft
}

// MemoryCohortDraftStore keeps records in memory, in the order they were first saved.
type MemoryCohortDraftStore struct {
	Items map[string]*CohortDraft
	Order []string
}

var _ CohortDraftStore = (*MemoryCohortDraftStore)(nil)

func (m *MemoryCohortDraftStore) Find(code string) (*CohortDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortDraftStore) Save(item *CohortDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortDraftStore) Remove(code string) bool {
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

func (m *MemoryCohortDraftStore) List() []*CohortDraft {
	out := []*CohortDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortDraftStore() CohortDraftStore {
	return &MemoryCohortDraftStore{Items: map[string]*CohortDraft{}, Order: []string{}}
}

// CachedCohortDraftStore serves reads from a short-lived cache in front of another store.
type CachedCohortDraftStore struct {
	Inner  CohortDraftStore
	Cache  *cache.TTLCache[*CohortDraft]
	Hits   int
	Misses int
}

var _ CohortDraftStore = (*CachedCohortDraftStore)(nil)

func (c *CachedCohortDraftStore) Find(code string) (*CohortDraft, bool) {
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

func (c *CachedCohortDraftStore) Save(item *CohortDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortDraftStore) List() []*CohortDraft {
	return c.Inner.List()
}

func NewCachedCohortDraftStore(inner CohortDraftStore, ttl int, clockValue clock.Clock) CohortDraftStore {
	return &CachedCohortDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortDraftQuery selects cohort drafts. Empty fields match all.
type CohortDraftQuery struct {
	Source       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CohortDraftQuery) Matches(item *CohortDraft) bool {
	if c.Source != "" && text.Normalize(item.Source) != text.Normalize(c.Source) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortDraftQuery) Apply(items []*CohortDraft) []*CohortDraft {
	matched := collections.Filter(items, func(candidate *CohortDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortDrafts(store CohortDraftStore, query *CohortDraftQuery) []*CohortDraft {
	return query.Apply(store.List())
}

// CohortDraftReport totals of cohort drafts by source.
type CohortDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortDraftReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"source", "count", "total", "share"})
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

func BuildCohortDraftReport(title string, items []*CohortDraft, clockValue clock.Clock) *CohortDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &CohortDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortDraftCoordinator moves cohort drafts through their life cycle and keeps a journal of what it did.
type CohortDraftCoordinator struct {
	Store     CohortDraftStore
	Validator *CohortDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CohortDraftCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortDraftCoordinator) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort draft %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CohortDraftCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort draft %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CohortDraftCoordinator) Scan(cutoff int) int {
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

func NewCohortDraftCoordinator(store CohortDraftStore, clockValue clock.Clock) *CohortDraftCoordinator {
	return &CohortDraftCoordinator{
		Store:     store,
		Validator: DefaultCohortDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCohortDraft names the band a cohort draft score falls in.
func ClassifyCohortDraft(score float64) string {
	if score < 32.3 {
		return "ok"
	}
	if score < 56.7 {
		return "high"
	}
	return "medium"
}

func MergeCohortDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CohortDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeCohortDraft runs the default retry policy against a probe that succeeds late.
func ProbeCohortDraft() int {
	policy := retry.DefaultPolicy("cohort-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
