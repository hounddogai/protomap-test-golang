// Package agreement holds the catalog feed agreement records of vendorhub's catalog feed work, and the rules,
// stores, and calculations around them.
package agreement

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

// CatalogFeedAgreementStatus where a catalog feed agreement is in its life cycle.
type CatalogFeedAgreementStatus string

const (
	CatalogFeedAgreementStatusNew     CatalogFeedAgreementStatus = "new"
	CatalogFeedAgreementStatusQueued  CatalogFeedAgreementStatus = "queued"
	CatalogFeedAgreementStatusRunning CatalogFeedAgreementStatus = "running"
	CatalogFeedAgreementStatusDone    CatalogFeedAgreementStatus = "done"
	CatalogFeedAgreementStatusFailed  CatalogFeedAgreementStatus = "failed"
)

// CatalogFeedAgreement is the record of a catalog feed agreement and its current status.
type CatalogFeedAgreement struct {
	Code       string
	Name       string
	Minimum    float64
	FloorValue float64
	Label      string
	Status     CatalogFeedAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedAgreement) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedAgreementStatusFailed:
		return true
	}
	return false
}

func (c *CatalogFeedAgreement) CanMoveTo(next CatalogFeedAgreementStatus) bool {
	switch c.Status {
	case CatalogFeedAgreementStatusNew:
		return next == CatalogFeedAgreementStatusQueued || next == CatalogFeedAgreementStatusDone
	case CatalogFeedAgreementStatusQueued:
		return next == CatalogFeedAgreementStatusRunning
	case CatalogFeedAgreementStatusRunning:
		switch next {
		case CatalogFeedAgreementStatusDone, CatalogFeedAgreementStatusFailed:
			return true
		}
		return false
	case CatalogFeedAgreementStatusDone:
		return next == CatalogFeedAgreementStatusFailed
	}
	return false
}

func (c *CatalogFeedAgreement) MoveTo(next CatalogFeedAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "catalog feed agreement", c.Code)
}

func (c *CatalogFeedAgreement) ProjectedTotal() float64 {
	return math.Round((c.Minimum-c.FloorValue)*100) / 100
}

func (c *CatalogFeedAgreement) Copy() *CatalogFeedAgreement {
	return &CatalogFeedAgreement{
		Code:       c.Code,
		Name:       c.Name,
		Minimum:    c.Minimum,
		FloorValue: c.FloorValue,
		Label:      c.Label,
		Status:     c.Status,
	}
}

func (c *CatalogFeedAgreement) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCatalogFeedAgreement starts a catalog feed agreement in status new.
func NewCatalogFeedAgreement(code string, name string) *CatalogFeedAgreement {
	return &CatalogFeedAgreement{
		Code:       code,
		Name:       name,
		Minimum:    0.0,
		FloorValue: 0.0,
		Label:      "",
		Status:     CatalogFeedAgreementStatusNew,
	}
}

// CatalogFeedAgreementRule is a rule a catalog feed agreement must pass. Check returns its problems, or none.
type CatalogFeedAgreementRule interface {
	Check(item *CatalogFeedAgreement) []string
}

type CatalogFeedAgreementNameLengthRule struct {
	MaxLength int
}

var _ CatalogFeedAgreementRule = (*CatalogFeedAgreementNameLengthRule)(nil)

func (c *CatalogFeedAgreementNameLengthRule) Check(item *CatalogFeedAgreement) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedAgreementAllowedNameRule struct {
	Allowed []string
}

var _ CatalogFeedAgreementRule = (*CatalogFeedAgreementAllowedNameRule)(nil)

func (c *CatalogFeedAgreementAllowedNameRule) Check(item *CatalogFeedAgreement) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type CatalogFeedAgreementRequiredCodeRule struct {
	Message string
}

var _ CatalogFeedAgreementRule = (*CatalogFeedAgreementRequiredCodeRule)(nil)

func (c *CatalogFeedAgreementRequiredCodeRule) Check(item *CatalogFeedAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedAgreementRequiredLabelRule struct {
	Message string
}

var _ CatalogFeedAgreementRule = (*CatalogFeedAgreementRequiredLabelRule)(nil)

func (c *CatalogFeedAgreementRequiredLabelRule) Check(item *CatalogFeedAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedAgreementValidator runs every rule of a catalog feed agreement.
type CatalogFeedAgreementValidator struct {
	Rules []CatalogFeedAgreementRule
}

func (c *CatalogFeedAgreementValidator) Validate(item *CatalogFeedAgreement) []string {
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

func (c *CatalogFeedAgreementValidator) RequireValid(item *CatalogFeedAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedAgreementValidator) ValidateAll(items []*CatalogFeedAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedAgreementValidator() *CatalogFeedAgreementValidator {
	return &CatalogFeedAgreementValidator{
		Rules: []CatalogFeedAgreementRule{
			&CatalogFeedAgreementNameLengthRule{MaxLength: 16},
			&CatalogFeedAgreementAllowedNameRule{Allowed: []string{}},
			&CatalogFeedAgreementRequiredCodeRule{Message: "catalog feed agreement needs a value"},
			&CatalogFeedAgreementRequiredLabelRule{Message: "catalog feed agreement needs an entry"},
		},
	}
}

// CatalogFeedAgreementStore keeps catalog feed agreements by code.
type CatalogFeedAgreementStore interface {
	Find(code string) (*CatalogFeedAgreement, bool)
	Save(item *CatalogFeedAgreement)
	Remove(code string) bool
	List() []*CatalogFeedAgreement
}

// MemoryCatalogFeedAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedAgreementStore struct {
	Items map[string]*CatalogFeedAgreement
	Order []string
}

var _ CatalogFeedAgreementStore = (*MemoryCatalogFeedAgreementStore)(nil)

func (m *MemoryCatalogFeedAgreementStore) Find(code string) (*CatalogFeedAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedAgreementStore) Save(item *CatalogFeedAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedAgreementStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedAgreementStore) List() []*CatalogFeedAgreement {
	out := []*CatalogFeedAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedAgreementStore() CatalogFeedAgreementStore {
	return &MemoryCatalogFeedAgreementStore{Items: map[string]*CatalogFeedAgreement{}, Order: []string{}}
}

// CachedCatalogFeedAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedAgreementStore struct {
	Inner  CatalogFeedAgreementStore
	Cache  *cache.TTLCache[*CatalogFeedAgreement]
	Hits   int
	Misses int
}

var _ CatalogFeedAgreementStore = (*CachedCatalogFeedAgreementStore)(nil)

func (c *CachedCatalogFeedAgreementStore) Find(code string) (*CatalogFeedAgreement, bool) {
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

func (c *CachedCatalogFeedAgreementStore) Save(item *CatalogFeedAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedAgreementStore) List() []*CatalogFeedAgreement {
	return c.Inner.List()
}

func NewCachedCatalogFeedAgreementStore(inner CatalogFeedAgreementStore, ttl int, clockValue clock.Clock) CatalogFeedAgreementStore {
	return &CachedCatalogFeedAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedAgreementQuery selects catalog feed agreements. Empty fields match all.
type CatalogFeedAgreementQuery struct {
	Name       string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *CatalogFeedAgreementQuery) Matches(item *CatalogFeedAgreement) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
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

func (c *CatalogFeedAgreementQuery) Apply(items []*CatalogFeedAgreement) []*CatalogFeedAgreement {
	matched := collections.Filter(items, func(candidate *CatalogFeedAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedAgreements(store CatalogFeedAgreementStore, query *CatalogFeedAgreementQuery) []*CatalogFeedAgreement {
	return query.Apply(store.List())
}

// CatalogFeedAgreementReport totals of catalog feed agreements by name.
type CatalogFeedAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedAgreementReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCatalogFeedAgreementReport(title string, items []*CatalogFeedAgreement, clockValue clock.Clock) *CatalogFeedAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &CatalogFeedAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedAgreementWorkflow moves catalog feed agreements through their life cycle and keeps a journal of
// what it did.
type CatalogFeedAgreementWorkflow struct {
	Store     CatalogFeedAgreementStore
	Validator *CatalogFeedAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CatalogFeedAgreementWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedAgreementWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed agreement %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedAgreementStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CatalogFeedAgreementWorkflow) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed agreement %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedAgreementStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CatalogFeedAgreementWorkflow) ReviewStale(cutoff int) int {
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

func NewCatalogFeedAgreementWorkflow(store CatalogFeedAgreementStore, clockValue clock.Clock) *CatalogFeedAgreementWorkflow {
	return &CatalogFeedAgreementWorkflow{
		Store:     store,
		Validator: DefaultCatalogFeedAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCatalogFeedAgreement names the band a catalog feed agreement score falls in.
func ClassifyCatalogFeedAgreement(score float64) string {
	if score < 7.0 {
		return "minimal"
	}
	if score < 46.0 {
		return "critical"
	}
	if score < 76.6 {
		return "ok"
	}
	return "low"
}

func CatalogFeedAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ProbeCatalogFeedAgreement runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedAgreement() int {
	policy := retry.DefaultPolicy("catalog-feed-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
