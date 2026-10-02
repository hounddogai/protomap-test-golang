package milestone

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ElasticityEntryStatus where a elasticity entry is in its life cycle.
type ElasticityEntryStatus string

const (
	ElasticityEntryStatusPlanned    ElasticityEntryStatus = "planned"
	ElasticityEntryStatusScheduled  ElasticityEntryStatus = "scheduled"
	ElasticityEntryStatusInProgress ElasticityEntryStatus = "in_progress"
	ElasticityEntryStatusCompleted  ElasticityEntryStatus = "completed"
	ElasticityEntryStatusCancelled  ElasticityEntryStatus = "cancelled"
)

// ElasticityEntry is a elasticity entry as the elasticity team keeps it.
type ElasticityEntry struct {
	Code     string
	Label    string
	Revision int
	Retries  int
	Visible  bool
	Summary  string
	Active   bool
	Quantity int
	Channel  string
	Notes    string
	Status   ElasticityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityEntry) IsTerminal() bool {
	switch e.Status {
	case ElasticityEntryStatusCancelled:
		return true
	}
	return false
}

func (e *ElasticityEntry) CanMoveTo(next ElasticityEntryStatus) bool {
	switch e.Status {
	case ElasticityEntryStatusPlanned:
		return next == ElasticityEntryStatusInProgress || next == ElasticityEntryStatusCompleted
	case ElasticityEntryStatusScheduled:
		switch next {
		case ElasticityEntryStatusInProgress, ElasticityEntryStatusCompleted:
			return true
		}
		return false
	case ElasticityEntryStatusInProgress:
		switch next {
		case ElasticityEntryStatusCompleted, ElasticityEntryStatusCancelled:
			return true
		}
		return false
	case ElasticityEntryStatusCompleted:
		switch next {
		case ElasticityEntryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityEntry) MoveTo(next ElasticityEntryStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity entry %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.Revision += 1
	return nil
}

func (e *ElasticityEntry) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Label)
}

func (e *ElasticityEntry) AdjustedExposure() float64 {
	return math.Round(float64(e.Quantity)*float64(e.Revision)*100) / 100
}

func (e *ElasticityEntry) Copy() *ElasticityEntry {
	return &ElasticityEntry{
		Code:     e.Code,
		Label:    e.Label,
		Revision: e.Revision,
		Retries:  e.Retries,
		Visible:  e.Visible,
		Summary:  e.Summary,
		Active:   e.Active,
		Quantity: e.Quantity,
		Channel:  e.Channel,
		Notes:    e.Notes,
		Status:   e.Status,
	}
}

func (e *ElasticityEntry) GroupKey() string {
	return text.Normalize(e.Channel)
}

// NewElasticityEntry starts a elasticity entry in status planned.
func NewElasticityEntry(code string, label string) *ElasticityEntry {
	return &ElasticityEntry{
		Code:     code,
		Label:    label,
		Revision: 0,
		Retries:  0,
		Visible:  false,
		Summary:  "",
		Active:   false,
		Quantity: 0,
		Channel:  "",
		Notes:    "",
		Status:   ElasticityEntryStatusPlanned,
	}
}

// ElasticityEntryRule is a rule a elasticity entry must pass. Check returns its problems, or none.
type ElasticityEntryRule interface {
	Check(item *ElasticityEntry) []string
}

type ElasticityEntryQuantityRangeRule struct {
	Min int
	Max int
}

var _ ElasticityEntryRule = (*ElasticityEntryQuantityRangeRule)(nil)

func (e *ElasticityEntryQuantityRangeRule) Check(item *ElasticityEntry) []string {
	value := item.Quantity
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, e.Max))
	}
	return problems
}

type ElasticityEntryRequiredSummaryRule struct {
	Message string
}

var _ ElasticityEntryRule = (*ElasticityEntryRequiredSummaryRule)(nil)

func (e *ElasticityEntryRequiredSummaryRule) Check(item *ElasticityEntry) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityEntryCodeLengthRule struct {
	MaxLength int
}

var _ ElasticityEntryRule = (*ElasticityEntryCodeLengthRule)(nil)

func (e *ElasticityEntryCodeLengthRule) Check(item *ElasticityEntry) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityEntrySummaryLengthRule struct {
	MaxLength int
}

var _ ElasticityEntryRule = (*ElasticityEntrySummaryLengthRule)(nil)

func (e *ElasticityEntrySummaryLengthRule) Check(item *ElasticityEntry) []string {
	size := len(item.Summary)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// ElasticityEntryValidator runs every rule of a elasticity entry.
type ElasticityEntryValidator struct {
	Rules []ElasticityEntryRule
}

func (e *ElasticityEntryValidator) Validate(item *ElasticityEntry) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *ElasticityEntryValidator) RequireValid(item *ElasticityEntry) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityEntryValidator) ValidateAll(items []*ElasticityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityEntryValidator() *ElasticityEntryValidator {
	return &ElasticityEntryValidator{
		Rules: []ElasticityEntryRule{
			&ElasticityEntryQuantityRangeRule{Min: 255, Max: 86400},
			&ElasticityEntryRequiredSummaryRule{Message: "elasticity entry needs a value"},
			&ElasticityEntryCodeLengthRule{MaxLength: 120},
			&ElasticityEntrySummaryLengthRule{MaxLength: 255},
		},
	}
}

// ElasticityEntryStore keeps elasticity entries by code.
type ElasticityEntryStore interface {
	Find(code string) (*ElasticityEntry, bool)
	Save(item *ElasticityEntry)
	Remove(code string) bool
	List() []*ElasticityEntry
}

// MemoryElasticityEntryStore keeps records in memory, in the order they were first saved.
type MemoryElasticityEntryStore struct {
	Items map[string]*ElasticityEntry
	Order []string
}

var _ ElasticityEntryStore = (*MemoryElasticityEntryStore)(nil)

func (m *MemoryElasticityEntryStore) Find(code string) (*ElasticityEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityEntryStore) Save(item *ElasticityEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityEntryStore) Remove(code string) bool {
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

func (m *MemoryElasticityEntryStore) List() []*ElasticityEntry {
	out := []*ElasticityEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityEntryStore() ElasticityEntryStore {
	return &MemoryElasticityEntryStore{Items: map[string]*ElasticityEntry{}, Order: []string{}}
}

// CachedElasticityEntryStore serves reads from a short-lived cache in front of another store.
type CachedElasticityEntryStore struct {
	Inner  ElasticityEntryStore
	Cache  *cache.TTLCache[*ElasticityEntry]
	Hits   int
	Misses int
}

var _ ElasticityEntryStore = (*CachedElasticityEntryStore)(nil)

func (c *CachedElasticityEntryStore) Find(code string) (*ElasticityEntry, bool) {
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

func (c *CachedElasticityEntryStore) Save(item *ElasticityEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityEntryStore) List() []*ElasticityEntry {
	return c.Inner.List()
}

func NewCachedElasticityEntryStore(inner ElasticityEntryStore, ttl int, clockValue clock.Clock) ElasticityEntryStore {
	return &CachedElasticityEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityEntry](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityEntryQuery selects elasticity entries. Empty fields match all.
type ElasticityEntryQuery struct {
	Channel     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (e *ElasticityEntryQuery) Matches(item *ElasticityEntry) bool {
	if e.Channel != "" && text.Normalize(item.Channel) != text.Normalize(e.Channel) {
		return false
	}
	if item.Revision < e.MinRevision {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityEntryQuery) Apply(items []*ElasticityEntry) []*ElasticityEntry {
	matched := collections.Filter(items, func(candidate *ElasticityEntry) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityEntries(store ElasticityEntryStore, query *ElasticityEntryQuery) []*ElasticityEntry {
	return query.Apply(store.List())
}

// ElasticityEntryWorkflow moves elasticity entries through their life cycle and keeps a journal of what it
// did.
type ElasticityEntryWorkflow struct {
	Store     ElasticityEntryStore
	Validator *ElasticityEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *ElasticityEntryWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityEntryWorkflow) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity entry %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityEntryStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (e *ElasticityEntryWorkflow) Settle(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity entry %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityEntryStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (e *ElasticityEntryWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewElasticityEntryWorkflow(store ElasticityEntryStore, clockValue clock.Clock) *ElasticityEntryWorkflow {
	return &ElasticityEntryWorkflow{
		Store:     store,
		Validator: DefaultElasticityEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ElasticityEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func ElasticityEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ClassifyElasticityEntry names the band a elasticity entry score falls in.
func ClassifyElasticityEntry(score float64) string {
	if score < 89.9 {
		return "minimal"
	}
	if score < 92.0 {
		return "ok"
	}
	return "elevated"
}
