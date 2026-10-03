package feedprofile

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedCatalogFeedMilestoneStatus where a capped catalog feed milestone is in its life cycle.
type CappedCatalogFeedMilestoneStatus string

const (
	CappedCatalogFeedMilestoneStatusNew     CappedCatalogFeedMilestoneStatus = "new"
	CappedCatalogFeedMilestoneStatusQueued  CappedCatalogFeedMilestoneStatus = "queued"
	CappedCatalogFeedMilestoneStatusRunning CappedCatalogFeedMilestoneStatus = "running"
	CappedCatalogFeedMilestoneStatusDone    CappedCatalogFeedMilestoneStatus = "done"
	CappedCatalogFeedMilestoneStatusFailed  CappedCatalogFeedMilestoneStatus = "failed"
)

// CappedCatalogFeedMilestone is one capped catalog feed milestone, with what the planners need to act on it.
type CappedCatalogFeedMilestone struct {
	Code      string
	Title     string
	Locale    string
	BatchSize int
	Source    string
	Status    CappedCatalogFeedMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCatalogFeedMilestone) IsTerminal() bool {
	switch c.Status {
	case CappedCatalogFeedMilestoneStatusFailed:
		return true
	}
	return false
}

func (c *CappedCatalogFeedMilestone) CanMoveTo(next CappedCatalogFeedMilestoneStatus) bool {
	switch c.Status {
	case CappedCatalogFeedMilestoneStatusNew:
		return next == CappedCatalogFeedMilestoneStatusRunning
	case CappedCatalogFeedMilestoneStatusQueued:
		return next == CappedCatalogFeedMilestoneStatusDone
	case CappedCatalogFeedMilestoneStatusRunning:
		return next == CappedCatalogFeedMilestoneStatusDone
	case CappedCatalogFeedMilestoneStatusDone:
		switch next {
		case CappedCatalogFeedMilestoneStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedCatalogFeedMilestone) MoveTo(next CappedCatalogFeedMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped catalog feed milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedCatalogFeedMilestone) Label() string {
	return fmt.Sprintf("%v %v", "capped catalog feed milestone", c.Code)
}

func (c *CappedCatalogFeedMilestone) MeasuredValue() float64 {
	return float64(c.BatchSize)
}

func (c *CappedCatalogFeedMilestone) Copy() *CappedCatalogFeedMilestone {
	return &CappedCatalogFeedMilestone{
		Code:      c.Code,
		Title:     c.Title,
		Locale:    c.Locale,
		BatchSize: c.BatchSize,
		Source:    c.Source,
		Status:    c.Status,
	}
}

func (c *CappedCatalogFeedMilestone) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCappedCatalogFeedMilestone starts a capped catalog feed milestone in status new.
func NewCappedCatalogFeedMilestone(code string, title string) *CappedCatalogFeedMilestone {
	return &CappedCatalogFeedMilestone{
		Code:      code,
		Title:     title,
		Locale:    "",
		BatchSize: 0,
		Source:    "",
		Status:    CappedCatalogFeedMilestoneStatusNew,
	}
}

// CappedCatalogFeedMilestoneRule is a rule a capped catalog feed milestone must pass. Check returns its
// problems, or none.
type CappedCatalogFeedMilestoneRule interface {
	Check(item *CappedCatalogFeedMilestone) []string
}

type CappedCatalogFeedMilestoneRequiredLocaleRule struct {
	Message string
}

var _ CappedCatalogFeedMilestoneRule = (*CappedCatalogFeedMilestoneRequiredLocaleRule)(nil)

func (c *CappedCatalogFeedMilestoneRequiredLocaleRule) Check(item *CappedCatalogFeedMilestone) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedCatalogFeedMilestoneRequiredSourceRule struct {
	Message string
}

var _ CappedCatalogFeedMilestoneRule = (*CappedCatalogFeedMilestoneRequiredSourceRule)(nil)

func (c *CappedCatalogFeedMilestoneRequiredSourceRule) Check(item *CappedCatalogFeedMilestone) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedCatalogFeedMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ CappedCatalogFeedMilestoneRule = (*CappedCatalogFeedMilestoneCodeLengthRule)(nil)

func (c *CappedCatalogFeedMilestoneCodeLengthRule) Check(item *CappedCatalogFeedMilestone) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedCatalogFeedMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ CappedCatalogFeedMilestoneRule = (*CappedCatalogFeedMilestoneTitleLengthRule)(nil)

func (c *CappedCatalogFeedMilestoneTitleLengthRule) Check(item *CappedCatalogFeedMilestone) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedCatalogFeedMilestoneValidator runs every rule of a capped catalog feed milestone.
type CappedCatalogFeedMilestoneValidator struct {
	Rules []CappedCatalogFeedMilestoneRule
}

func (c *CappedCatalogFeedMilestoneValidator) Validate(item *CappedCatalogFeedMilestone) []string {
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

func (c *CappedCatalogFeedMilestoneValidator) RequireValid(item *CappedCatalogFeedMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCatalogFeedMilestoneValidator) ValidateAll(items []*CappedCatalogFeedMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCatalogFeedMilestoneValidator() *CappedCatalogFeedMilestoneValidator {
	return &CappedCatalogFeedMilestoneValidator{
		Rules: []CappedCatalogFeedMilestoneRule{
			&CappedCatalogFeedMilestoneRequiredLocaleRule{
				Message: "capped catalog feed milestone needs an entry",
			},
			&CappedCatalogFeedMilestoneRequiredSourceRule{
				Message: "capped catalog feed milestone needs an entry",
			},
			&CappedCatalogFeedMilestoneCodeLengthRule{MaxLength: 86400},
			&CappedCatalogFeedMilestoneTitleLengthRule{MaxLength: 120},
		},
	}
}

// CappedCatalogFeedMilestoneStore keeps capped catalog feed milestones by code.
type CappedCatalogFeedMilestoneStore interface {
	Find(code string) (*CappedCatalogFeedMilestone, bool)
	Save(item *CappedCatalogFeedMilestone)
	Remove(code string) bool
	List() []*CappedCatalogFeedMilestone
}

// MemoryCappedCatalogFeedMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryCappedCatalogFeedMilestoneStore struct {
	Items map[string]*CappedCatalogFeedMilestone
	Order []string
}

var _ CappedCatalogFeedMilestoneStore = (*MemoryCappedCatalogFeedMilestoneStore)(nil)

func (m *MemoryCappedCatalogFeedMilestoneStore) Find(code string) (*CappedCatalogFeedMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedCatalogFeedMilestoneStore) Save(item *CappedCatalogFeedMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedCatalogFeedMilestoneStore) Remove(code string) bool {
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

func (m *MemoryCappedCatalogFeedMilestoneStore) List() []*CappedCatalogFeedMilestone {
	out := []*CappedCatalogFeedMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedCatalogFeedMilestoneStore() CappedCatalogFeedMilestoneStore {
	return &MemoryCappedCatalogFeedMilestoneStore{
		Items: map[string]*CappedCatalogFeedMilestone{},
		Order: []string{},
	}
}

// CachedCappedCatalogFeedMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedCappedCatalogFeedMilestoneStore struct {
	Inner  CappedCatalogFeedMilestoneStore
	Cache  *cache.TTLCache[*CappedCatalogFeedMilestone]
	Hits   int
	Misses int
}

var _ CappedCatalogFeedMilestoneStore = (*CachedCappedCatalogFeedMilestoneStore)(nil)

func (c *CachedCappedCatalogFeedMilestoneStore) Find(code string) (*CappedCatalogFeedMilestone, bool) {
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

func (c *CachedCappedCatalogFeedMilestoneStore) Save(item *CappedCatalogFeedMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedCatalogFeedMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedCatalogFeedMilestoneStore) List() []*CappedCatalogFeedMilestone {
	return c.Inner.List()
}

func NewCachedCappedCatalogFeedMilestoneStore(inner CappedCatalogFeedMilestoneStore, ttl int, clockValue clock.Clock) CappedCatalogFeedMilestoneStore {
	return &CachedCappedCatalogFeedMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedCatalogFeedMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedCatalogFeedMilestoneQuery selects capped catalog feed milestones. Empty fields match all.
type CappedCatalogFeedMilestoneQuery struct {
	Locale       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (c *CappedCatalogFeedMilestoneQuery) Matches(item *CappedCatalogFeedMilestone) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.BatchSize < c.MinBatchSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedCatalogFeedMilestoneQuery) Apply(items []*CappedCatalogFeedMilestone) []*CappedCatalogFeedMilestone {
	matched := collections.Filter(items, func(candidate *CappedCatalogFeedMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedCatalogFeedMilestones(store CappedCatalogFeedMilestoneStore, query *CappedCatalogFeedMilestoneQuery) []*CappedCatalogFeedMilestone {
	return query.Apply(store.List())
}

// CappedCatalogFeedMilestoneView how screens and exports show a capped catalog feed milestone.
type CappedCatalogFeedMilestoneView struct {
	Code        string
	Title       string
	Locale      string
	BatchSize   string
	SourceText  string
	StatusLabel string
}

func ToCappedCatalogFeedMilestoneView(item *CappedCatalogFeedMilestone) *CappedCatalogFeedMilestoneView {
	return &CappedCatalogFeedMilestoneView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 80),
		Locale:      item.Locale,
		BatchSize:   strconv.Itoa(item.BatchSize),
		SourceText:  text.Truncate(item.Source, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedCatalogFeedMilestoneViews(items []*CappedCatalogFeedMilestone) []*CappedCatalogFeedMilestoneView {
	views := []*CappedCatalogFeedMilestoneView{}
	for _, item := range items {
		views = append(views, ToCappedCatalogFeedMilestoneView(item))
	}
	return views
}

func SumCappedCatalogFeedMilestoneView(view *CappedCatalogFeedMilestoneView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBatchSize), nil
}

// CappedCatalogFeedMilestoneCoordinator moves capped catalog feed milestones through their life cycle and
// keeps a journal of what it did.
type CappedCatalogFeedMilestoneCoordinator struct {
	Store     CappedCatalogFeedMilestoneStore
	Validator *CappedCatalogFeedMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedCatalogFeedMilestoneCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedCatalogFeedMilestoneCoordinator) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped catalog feed milestone %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedCatalogFeedMilestoneStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CappedCatalogFeedMilestoneCoordinator) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped catalog feed milestone %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedCatalogFeedMilestoneStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CappedCatalogFeedMilestoneCoordinator) Sweep(cutoff int) int {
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

func NewCappedCatalogFeedMilestoneCoordinator(store CappedCatalogFeedMilestoneStore, clockValue clock.Clock) *CappedCatalogFeedMilestoneCoordinator {
	return &CappedCatalogFeedMilestoneCoordinator{
		Store:     store,
		Validator: DefaultCappedCatalogFeedMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CappedCatalogFeedMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// CappedCatalogFeedMilestoneBudgetFit counts how many amounts fit in a budget of 1189.0, in order.
func CappedCatalogFeedMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1189.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedCatalogFeedMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
