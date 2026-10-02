package window

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackTaskLedgerStatus where a fallback task ledger is in its life cycle.
type FallbackTaskLedgerStatus string

const (
	FallbackTaskLedgerStatusNew     FallbackTaskLedgerStatus = "new"
	FallbackTaskLedgerStatusQueued  FallbackTaskLedgerStatus = "queued"
	FallbackTaskLedgerStatusRunning FallbackTaskLedgerStatus = "running"
	FallbackTaskLedgerStatusDone    FallbackTaskLedgerStatus = "done"
	FallbackTaskLedgerStatusFailed  FallbackTaskLedgerStatus = "failed"
)

// FallbackTaskLedger is the record of a fallback task ledger and its current status.
type FallbackTaskLedger struct {
	Code         string
	Name         string
	ContactEmail string
	CreatedAt    int
	Aisle        string
	Channel      string
	OwnerID      string
	Status       FallbackTaskLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackTaskLedger) IsTerminal() bool {
	switch f.Status {
	case FallbackTaskLedgerStatusFailed:
		return true
	}
	return false
}

func (f *FallbackTaskLedger) CanMoveTo(next FallbackTaskLedgerStatus) bool {
	switch f.Status {
	case FallbackTaskLedgerStatusNew:
		switch next {
		case FallbackTaskLedgerStatusRunning:
			return true
		}
		return false
	case FallbackTaskLedgerStatusQueued:
		return next == FallbackTaskLedgerStatusFailed
	case FallbackTaskLedgerStatusRunning:
		switch next {
		case FallbackTaskLedgerStatusDone, FallbackTaskLedgerStatusFailed:
			return true
		}
		return false
	case FallbackTaskLedgerStatusDone:
		return next == FallbackTaskLedgerStatusFailed
	}
	return false
}

func (f *FallbackTaskLedger) MoveTo(next FallbackTaskLedgerStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback task ledger %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackTaskLedger) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FallbackTaskLedger) MeasuredValue() float64 {
	return float64(f.CreatedAt)
}

func (f *FallbackTaskLedger) Copy() *FallbackTaskLedger {
	return &FallbackTaskLedger{
		Code:         f.Code,
		Name:         f.Name,
		ContactEmail: f.ContactEmail,
		CreatedAt:    f.CreatedAt,
		Aisle:        f.Aisle,
		Channel:      f.Channel,
		OwnerID:      f.OwnerID,
		Status:       f.Status,
	}
}

func (f *FallbackTaskLedger) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFallbackTaskLedger starts a fallback task ledger in status new.
func NewFallbackTaskLedger(code string, name string) *FallbackTaskLedger {
	return &FallbackTaskLedger{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		CreatedAt:    0,
		Aisle:        "",
		Channel:      "",
		OwnerID:      "",
		Status:       FallbackTaskLedgerStatusNew,
	}
}

// FallbackTaskLedgerRule is a rule a fallback task ledger must pass. Check returns its problems, or none.
type FallbackTaskLedgerRule interface {
	Check(item *FallbackTaskLedger) []string
}

type FallbackTaskLedgerContactEmailLengthRule struct {
	MaxLength int
}

var _ FallbackTaskLedgerRule = (*FallbackTaskLedgerContactEmailLengthRule)(nil)

func (f *FallbackTaskLedgerContactEmailLengthRule) Check(item *FallbackTaskLedger) []string {
	size := len(item.ContactEmail)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackTaskLedgerAisleLengthRule struct {
	MaxLength int
}

var _ FallbackTaskLedgerRule = (*FallbackTaskLedgerAisleLengthRule)(nil)

func (f *FallbackTaskLedgerAisleLengthRule) Check(item *FallbackTaskLedger) []string {
	size := len(item.Aisle)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackTaskLedgerRequiredNameRule struct {
	Message string
}

var _ FallbackTaskLedgerRule = (*FallbackTaskLedgerRequiredNameRule)(nil)

func (f *FallbackTaskLedgerRequiredNameRule) Check(item *FallbackTaskLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackTaskLedgerAllowedNameRule struct {
	Allowed []string
}

var _ FallbackTaskLedgerRule = (*FallbackTaskLedgerAllowedNameRule)(nil)

func (f *FallbackTaskLedgerAllowedNameRule) Check(item *FallbackTaskLedger) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

type FallbackTaskLedgerNameLengthRule struct {
	MaxLength int
}

var _ FallbackTaskLedgerRule = (*FallbackTaskLedgerNameLengthRule)(nil)

func (f *FallbackTaskLedgerNameLengthRule) Check(item *FallbackTaskLedger) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackTaskLedgerValidator runs every rule of a fallback task ledger.
type FallbackTaskLedgerValidator struct {
	Rules []FallbackTaskLedgerRule
}

func (f *FallbackTaskLedgerValidator) Validate(item *FallbackTaskLedger) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackTaskLedgerValidator) RequireValid(item *FallbackTaskLedger) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackTaskLedgerValidator) ValidateAll(items []*FallbackTaskLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackTaskLedgerValidator() *FallbackTaskLedgerValidator {
	return &FallbackTaskLedgerValidator{
		Rules: []FallbackTaskLedgerRule{
			&FallbackTaskLedgerContactEmailLengthRule{MaxLength: 16},
			&FallbackTaskLedgerAisleLengthRule{MaxLength: 32},
			&FallbackTaskLedgerRequiredNameRule{Message: "fallback task ledger needs an entry"},
			&FallbackTaskLedgerAllowedNameRule{Allowed: []string{"default"}},
			&FallbackTaskLedgerNameLengthRule{MaxLength: 1000},
		},
	}
}

// FallbackTaskLedgerStore keeps fallback task ledgers by code.
type FallbackTaskLedgerStore interface {
	Find(code string) (*FallbackTaskLedger, bool)
	Save(item *FallbackTaskLedger)
	Remove(code string) bool
	List() []*FallbackTaskLedger
}

// MemoryFallbackTaskLedgerStore keeps records in memory, in the order they were first saved.
type MemoryFallbackTaskLedgerStore struct {
	Items map[string]*FallbackTaskLedger
	Order []string
}

var _ FallbackTaskLedgerStore = (*MemoryFallbackTaskLedgerStore)(nil)

func (m *MemoryFallbackTaskLedgerStore) Find(code string) (*FallbackTaskLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackTaskLedgerStore) Save(item *FallbackTaskLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackTaskLedgerStore) Remove(code string) bool {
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

func (m *MemoryFallbackTaskLedgerStore) List() []*FallbackTaskLedger {
	out := []*FallbackTaskLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackTaskLedgerStore() FallbackTaskLedgerStore {
	return &MemoryFallbackTaskLedgerStore{Items: map[string]*FallbackTaskLedger{}, Order: []string{}}
}

// CachedFallbackTaskLedgerStore serves reads from a short-lived cache in front of another store.
type CachedFallbackTaskLedgerStore struct {
	Inner  FallbackTaskLedgerStore
	Cache  *cache.TTLCache[*FallbackTaskLedger]
	Hits   int
	Misses int
}

var _ FallbackTaskLedgerStore = (*CachedFallbackTaskLedgerStore)(nil)

func (c *CachedFallbackTaskLedgerStore) Find(code string) (*FallbackTaskLedger, bool) {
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

func (c *CachedFallbackTaskLedgerStore) Save(item *FallbackTaskLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackTaskLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackTaskLedgerStore) List() []*FallbackTaskLedger {
	return c.Inner.List()
}

func NewCachedFallbackTaskLedgerStore(inner FallbackTaskLedgerStore, ttl int, clockValue clock.Clock) FallbackTaskLedgerStore {
	return &CachedFallbackTaskLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackTaskLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackTaskLedgerQuery selects fallback task ledgers. Empty fields match all.
type FallbackTaskLedgerQuery struct {
	Channel      string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (f *FallbackTaskLedgerQuery) Matches(item *FallbackTaskLedger) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.CreatedAt < f.MinCreatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackTaskLedgerQuery) Apply(items []*FallbackTaskLedger) []*FallbackTaskLedger {
	matched := collections.Filter(items, func(candidate *FallbackTaskLedger) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackTaskLedgers(store FallbackTaskLedgerStore, query *FallbackTaskLedgerQuery) []*FallbackTaskLedger {
	return query.Apply(store.List())
}

// FallbackTaskLedgerView how screens and exports show a fallback task ledger.
type FallbackTaskLedgerView struct {
	Code             string
	Name             string
	ContactEmailText string
	CreatedAtText    string
	AisleText        string
	Channel          string
	OwnerID          string
	StatusLabel      string
}

func ToFallbackTaskLedgerView(item *FallbackTaskLedger) *FallbackTaskLedgerView {
	return &FallbackTaskLedgerView{
		Code:             item.Code,
		Name:             item.Name,
		ContactEmailText: item.ContactEmail,
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		AisleText:        item.Aisle,
		Channel:          item.Channel,
		OwnerID:          item.OwnerID,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackTaskLedgerViews(items []*FallbackTaskLedger) []*FallbackTaskLedgerView {
	views := []*FallbackTaskLedgerView{}
	for _, item := range items {
		views = append(views, ToFallbackTaskLedgerView(item))
	}
	return views
}

func SumFallbackTaskLedgerView(view *FallbackTaskLedgerView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedCreatedAt), nil
}

// FallbackTaskLedgerCoordinator moves fallback task ledgers through their life cycle and keeps a journal of
// what it did.
type FallbackTaskLedgerCoordinator struct {
	Store     FallbackTaskLedgerStore
	Validator *FallbackTaskLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FallbackTaskLedgerCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackTaskLedgerCoordinator) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback task ledger %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackTaskLedgerStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FallbackTaskLedgerCoordinator) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback task ledger %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackTaskLedgerStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FallbackTaskLedgerCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackTaskLedgerCoordinator(store FallbackTaskLedgerStore, clockValue clock.Clock) *FallbackTaskLedgerCoordinator {
	return &FallbackTaskLedgerCoordinator{
		Store:     store,
		Validator: DefaultFallbackTaskLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeFallbackTaskLedger runs the default retry policy against a probe that succeeds late.
func ProbeFallbackTaskLedger() int {
	policy := retry.DefaultPolicy("fallback-task-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FallbackTaskLedgerBudgetFit counts how many amounts fit in a budget of 68656.0, in order.
func FallbackTaskLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 68656.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFallbackTaskLedger names the band a fallback task ledger score falls in.
func ClassifyFallbackTaskLedger(score float64) string {
	if score < 9.6 {
		return "medium"
	}
	if score < 63.8 {
		return "high"
	}
	if score < 85.3 {
		return "minimal"
	}
	return "elevated"
}
