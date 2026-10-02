package target

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredPriceLadderRollupStatus where a tiered price ladder rollup is in its life cycle.
type TieredPriceLadderRollupStatus string

const (
	TieredPriceLadderRollupStatusPlanned    TieredPriceLadderRollupStatus = "planned"
	TieredPriceLadderRollupStatusScheduled  TieredPriceLadderRollupStatus = "scheduled"
	TieredPriceLadderRollupStatusInProgress TieredPriceLadderRollupStatus = "in_progress"
	TieredPriceLadderRollupStatusCompleted  TieredPriceLadderRollupStatus = "completed"
	TieredPriceLadderRollupStatusCancelled  TieredPriceLadderRollupStatus = "cancelled"
)

// TieredPriceLadderRollup is one tiered price ladder rollup, with what the planners need to act on it.
type TieredPriceLadderRollup struct {
	Code      string
	Name      string
	Title     string
	CreatedAt int
	PromoCode string
	Status    TieredPriceLadderRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tplr *TieredPriceLadderRollup) IsTerminal() bool {
	switch tplr.Status {
	case TieredPriceLadderRollupStatusCancelled:
		return true
	}
	return false
}

func (tplr *TieredPriceLadderRollup) CanMoveTo(next TieredPriceLadderRollupStatus) bool {
	switch tplr.Status {
	case TieredPriceLadderRollupStatusPlanned:
		switch next {
		case TieredPriceLadderRollupStatusScheduled, TieredPriceLadderRollupStatusInProgress:
			return true
		}
		return false
	case TieredPriceLadderRollupStatusScheduled:
		switch next {
		case TieredPriceLadderRollupStatusCancelled:
			return true
		}
		return false
	case TieredPriceLadderRollupStatusInProgress:
		return next == TieredPriceLadderRollupStatusCancelled
	case TieredPriceLadderRollupStatusCompleted:
		switch next {
		case TieredPriceLadderRollupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tplr *TieredPriceLadderRollup) MoveTo(next TieredPriceLadderRollupStatus) error {
	if !tplr.CanMoveTo(next) {
		return fmt.Errorf("tiered price ladder rollup %v cannot move from %v to %v", tplr.Code, tplr.Status, next)
	}
	tplr.Status = next
	tplr.CreatedAt = int(time.Now().Unix())
	return nil
}

func (tplr *TieredPriceLadderRollup) Label() string {
	return fmt.Sprintf("%v [%v]", tplr.Code, tplr.Name)
}

func (tplr *TieredPriceLadderRollup) MeasuredValue() float64 {
	return float64(tplr.CreatedAt)
}

func (tplr *TieredPriceLadderRollup) Copy() *TieredPriceLadderRollup {
	return &TieredPriceLadderRollup{
		Code:      tplr.Code,
		Name:      tplr.Name,
		Title:     tplr.Title,
		CreatedAt: tplr.CreatedAt,
		PromoCode: tplr.PromoCode,
		Status:    tplr.Status,
	}
}

func (tplr *TieredPriceLadderRollup) GroupKey() string {
	return text.Normalize(tplr.Name)
}

// NewTieredPriceLadderRollup starts a tiered price ladder rollup in status planned.
func NewTieredPriceLadderRollup(code string, name string) *TieredPriceLadderRollup {
	return &TieredPriceLadderRollup{
		Code:      code,
		Name:      name,
		Title:     "",
		CreatedAt: 0,
		PromoCode: "",
		Status:    TieredPriceLadderRollupStatusPlanned,
	}
}

// TieredPriceLadderRollupRule is a rule a tiered price ladder rollup must pass. Check returns its problems,
// or none.
type TieredPriceLadderRollupRule interface {
	Check(item *TieredPriceLadderRollup) []string
}

type TieredPriceLadderRollupCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ TieredPriceLadderRollupRule = (*TieredPriceLadderRollupCreatedAtRangeRule)(nil)

func (tplrcarr *TieredPriceLadderRollupCreatedAtRangeRule) Check(item *TieredPriceLadderRollup) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < tplrcarr.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, tplrcarr.Min))
	}
	if value > tplrcarr.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, tplrcarr.Max))
	}
	return problems
}

type TieredPriceLadderRollupCodePrefixRule struct {
	Prefix string
}

var _ TieredPriceLadderRollupRule = (*TieredPriceLadderRollupCodePrefixRule)(nil)

func (tplrcpr *TieredPriceLadderRollupCodePrefixRule) Check(item *TieredPriceLadderRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tplrcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tplrcpr.Prefix)}
	}
	return []string{}
}

type TieredPriceLadderRollupNameLengthRule struct {
	MaxLength int
}

var _ TieredPriceLadderRollupRule = (*TieredPriceLadderRollupNameLengthRule)(nil)

func (tplrnlr *TieredPriceLadderRollupNameLengthRule) Check(item *TieredPriceLadderRollup) []string {
	size := len(item.Name)
	if size > tplrnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tplrnlr.MaxLength)}
	}
	return []string{}
}

type TieredPriceLadderRollupCodeLengthRule struct {
	MaxLength int
}

var _ TieredPriceLadderRollupRule = (*TieredPriceLadderRollupCodeLengthRule)(nil)

func (tplrclr *TieredPriceLadderRollupCodeLengthRule) Check(item *TieredPriceLadderRollup) []string {
	size := len(item.Code)
	if size > tplrclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tplrclr.MaxLength)}
	}
	return []string{}
}

type TieredPriceLadderRollupTitleLengthRule struct {
	MaxLength int
}

var _ TieredPriceLadderRollupRule = (*TieredPriceLadderRollupTitleLengthRule)(nil)

func (tplrtlr *TieredPriceLadderRollupTitleLengthRule) Check(item *TieredPriceLadderRollup) []string {
	size := len(item.Title)
	if size > tplrtlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tplrtlr.MaxLength)}
	}
	return []string{}
}

// TieredPriceLadderRollupValidator runs every rule of a tiered price ladder rollup.
type TieredPriceLadderRollupValidator struct {
	Rules []TieredPriceLadderRollupRule
}

func (tplrv *TieredPriceLadderRollupValidator) Validate(item *TieredPriceLadderRollup) []string {
	problems := []string{}
	for _, rule := range tplrv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tplrv *TieredPriceLadderRollupValidator) RequireValid(item *TieredPriceLadderRollup) error {
	problems := tplrv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tplrv *TieredPriceLadderRollupValidator) ValidateAll(items []*TieredPriceLadderRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tplrv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPriceLadderRollupValidator() *TieredPriceLadderRollupValidator {
	return &TieredPriceLadderRollupValidator{
		Rules: []TieredPriceLadderRollupRule{
			&TieredPriceLadderRollupCreatedAtRangeRule{Min: 64, Max: 1000},
			&TieredPriceLadderRollupCodePrefixRule{Prefix: "X"},
			&TieredPriceLadderRollupNameLengthRule{MaxLength: 16},
			&TieredPriceLadderRollupCodeLengthRule{MaxLength: 86400},
			&TieredPriceLadderRollupTitleLengthRule{MaxLength: 80},
		},
	}
}

// TieredPriceLadderRollupStore keeps tiered price ladder rollups by code.
type TieredPriceLadderRollupStore interface {
	Find(code string) (*TieredPriceLadderRollup, bool)
	Save(item *TieredPriceLadderRollup)
	Remove(code string) bool
	List() []*TieredPriceLadderRollup
}

// MemoryTieredPriceLadderRollupStore keeps records in memory, in the order they were first saved.
type MemoryTieredPriceLadderRollupStore struct {
	Items map[string]*TieredPriceLadderRollup
	Order []string
}

var _ TieredPriceLadderRollupStore = (*MemoryTieredPriceLadderRollupStore)(nil)

func (m *MemoryTieredPriceLadderRollupStore) Find(code string) (*TieredPriceLadderRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPriceLadderRollupStore) Save(item *TieredPriceLadderRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPriceLadderRollupStore) Remove(code string) bool {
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

func (m *MemoryTieredPriceLadderRollupStore) List() []*TieredPriceLadderRollup {
	out := []*TieredPriceLadderRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPriceLadderRollupStore() TieredPriceLadderRollupStore {
	return &MemoryTieredPriceLadderRollupStore{Items: map[string]*TieredPriceLadderRollup{}, Order: []string{}}
}

// CachedTieredPriceLadderRollupStore serves reads from a short-lived cache in front of another store.
type CachedTieredPriceLadderRollupStore struct {
	Inner  TieredPriceLadderRollupStore
	Cache  *cache.TTLCache[*TieredPriceLadderRollup]
	Hits   int
	Misses int
}

var _ TieredPriceLadderRollupStore = (*CachedTieredPriceLadderRollupStore)(nil)

func (c *CachedTieredPriceLadderRollupStore) Find(code string) (*TieredPriceLadderRollup, bool) {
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

func (c *CachedTieredPriceLadderRollupStore) Save(item *TieredPriceLadderRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPriceLadderRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPriceLadderRollupStore) List() []*TieredPriceLadderRollup {
	return c.Inner.List()
}

func NewCachedTieredPriceLadderRollupStore(inner TieredPriceLadderRollupStore, ttl int, clockValue clock.Clock) TieredPriceLadderRollupStore {
	return &CachedTieredPriceLadderRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPriceLadderRollup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPriceLadderRollupQuery selects tiered price ladder rollups. Empty fields match all.
type TieredPriceLadderRollupQuery struct {
	Name         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (tplrq *TieredPriceLadderRollupQuery) Matches(item *TieredPriceLadderRollup) bool {
	if tplrq.Name != "" && text.Normalize(item.Name) != text.Normalize(tplrq.Name) {
		return false
	}
	if item.CreatedAt < tplrq.MinCreatedAt {
		return false
	}
	if len(tplrq.Statuses) > 0 && !slices.Contains(tplrq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tplrq *TieredPriceLadderRollupQuery) Apply(items []*TieredPriceLadderRollup) []*TieredPriceLadderRollup {
	matched := collections.Filter(items, func(candidate *TieredPriceLadderRollup) bool { return tplrq.Matches(candidate) })
	if tplrq.Limit > 0 && len(matched) > tplrq.Limit {
		return collections.Take(matched, tplrq.Limit)
	}
	return matched
}

func FindTieredPriceLadderRollups(store TieredPriceLadderRollupStore, query *TieredPriceLadderRollupQuery) []*TieredPriceLadderRollup {
	return query.Apply(store.List())
}

// TieredPriceLadderRollupCoordinator moves tiered price ladder rollups through their life cycle and keeps a
// journal of what it did.
type TieredPriceLadderRollupCoordinator struct {
	Store     TieredPriceLadderRollupStore
	Validator *TieredPriceLadderRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (tplrc *TieredPriceLadderRollupCoordinator) note(message string) {
	tplrc.Journal = append(tplrc.Journal, fmt.Sprintf("%v %v", tplrc.Clock.Now(), message))
}

func (tplrc *TieredPriceLadderRollupCoordinator) Open(code string) error {
	item, ok := tplrc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered price ladder rollup %v not found", code)
	}
	if err := tplrc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredPriceLadderRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tplrc.Store.Save(item)
	tplrc.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (tplrc *TieredPriceLadderRollupCoordinator) Finish(code string, reason string) error {
	item, ok := tplrc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered price ladder rollup %v not found", code)
	}
	if item.IsTerminal() {
		tplrc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredPriceLadderRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tplrc.Store.Save(item)
	tplrc.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (tplrc *TieredPriceLadderRollupCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range tplrc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := tplrc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tplrc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredPriceLadderRollupCoordinator(store TieredPriceLadderRollupStore, clockValue clock.Clock) *TieredPriceLadderRollupCoordinator {
	return &TieredPriceLadderRollupCoordinator{
		Store:     store,
		Validator: DefaultTieredPriceLadderRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func TieredPriceLadderRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func TieredPriceLadderRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// TieredPriceLadderRollupBudgetFit counts how many amounts fit in a budget of 1407.0, in order.
func TieredPriceLadderRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1407.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
