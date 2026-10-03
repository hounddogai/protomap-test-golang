package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientPriceLadderLedgerStatus where a lenient price ladder ledger is in its life cycle.
type LenientPriceLadderLedgerStatus string

const (
	LenientPriceLadderLedgerStatusOpen     LenientPriceLadderLedgerStatus = "open"
	LenientPriceLadderLedgerStatusInReview LenientPriceLadderLedgerStatus = "in_review"
	LenientPriceLadderLedgerStatusResolved LenientPriceLadderLedgerStatus = "resolved"
	LenientPriceLadderLedgerStatusReopened LenientPriceLadderLedgerStatus = "reopened"
	LenientPriceLadderLedgerStatusArchived LenientPriceLadderLedgerStatus = "archived"
)

// LenientPriceLadderLedger is one lenient price ladder ledger, with what the planners need to act on it.
type LenientPriceLadderLedger struct {
	Code            string
	Name            string
	Description     string
	DurationMinutes int
	Phone           string
	Category        string
	Retries         int
	UnitPrice       float64
	Status          LenientPriceLadderLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPriceLadderLedger) IsTerminal() bool {
	switch l.Status {
	case LenientPriceLadderLedgerStatusArchived:
		return true
	}
	return false
}

func (l *LenientPriceLadderLedger) CanMoveTo(next LenientPriceLadderLedgerStatus) bool {
	switch l.Status {
	case LenientPriceLadderLedgerStatusOpen:
		return next == LenientPriceLadderLedgerStatusReopened || next == LenientPriceLadderLedgerStatusArchived
	case LenientPriceLadderLedgerStatusInReview:
		return next == LenientPriceLadderLedgerStatusResolved
	case LenientPriceLadderLedgerStatusResolved:
		return next == LenientPriceLadderLedgerStatusReopened
	case LenientPriceLadderLedgerStatusReopened:
		switch next {
		case LenientPriceLadderLedgerStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LenientPriceLadderLedger) MoveTo(next LenientPriceLadderLedgerStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient price ladder ledger %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientPriceLadderLedger) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LenientPriceLadderLedger) NetLoad() float64 {
	return math.Round(float64(l.Retries)*float64(l.DurationMinutes)*100) / 100
}

func (l *LenientPriceLadderLedger) Copy() *LenientPriceLadderLedger {
	return &LenientPriceLadderLedger{
		Code:            l.Code,
		Name:            l.Name,
		Description:     l.Description,
		DurationMinutes: l.DurationMinutes,
		Phone:           l.Phone,
		Category:        l.Category,
		Retries:         l.Retries,
		UnitPrice:       l.UnitPrice,
		Status:          l.Status,
	}
}

func (l *LenientPriceLadderLedger) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLenientPriceLadderLedger starts a lenient price ladder ledger in status open.
func NewLenientPriceLadderLedger(code string, name string) *LenientPriceLadderLedger {
	return &LenientPriceLadderLedger{
		Code:            code,
		Name:            name,
		Description:     "",
		DurationMinutes: 0,
		Phone:           "",
		Category:        "",
		Retries:         0,
		UnitPrice:       0.0,
		Status:          LenientPriceLadderLedgerStatusOpen,
	}
}

// LenientPriceLadderLedgerRule is a rule a lenient price ladder ledger must pass. Check returns its problems,
// or none.
type LenientPriceLadderLedgerRule interface {
	Check(item *LenientPriceLadderLedger) []string
}

type LenientPriceLadderLedgerDescriptionLengthRule struct {
	MaxLength int
}

var _ LenientPriceLadderLedgerRule = (*LenientPriceLadderLedgerDescriptionLengthRule)(nil)

func (l *LenientPriceLadderLedgerDescriptionLengthRule) Check(item *LenientPriceLadderLedger) []string {
	size := len(item.Description)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceLadderLedgerRequiredDescriptionRule struct {
	Message string
}

var _ LenientPriceLadderLedgerRule = (*LenientPriceLadderLedgerRequiredDescriptionRule)(nil)

func (l *LenientPriceLadderLedgerRequiredDescriptionRule) Check(item *LenientPriceLadderLedger) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceLadderLedgerAllowedNameRule struct {
	Allowed []string
}

var _ LenientPriceLadderLedgerRule = (*LenientPriceLadderLedgerAllowedNameRule)(nil)

func (l *LenientPriceLadderLedgerAllowedNameRule) Check(item *LenientPriceLadderLedger) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is duplicated", item.Name)}
	}
	return []string{}
}

type LenientPriceLadderLedgerCodeLengthRule struct {
	MaxLength int
}

var _ LenientPriceLadderLedgerRule = (*LenientPriceLadderLedgerCodeLengthRule)(nil)

func (l *LenientPriceLadderLedgerCodeLengthRule) Check(item *LenientPriceLadderLedger) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceLadderLedgerPhoneLengthRule struct {
	MaxLength int
}

var _ LenientPriceLadderLedgerRule = (*LenientPriceLadderLedgerPhoneLengthRule)(nil)

func (l *LenientPriceLadderLedgerPhoneLengthRule) Check(item *LenientPriceLadderLedger) []string {
	size := len(item.Phone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceLadderLedgerCodePrefixRule struct {
	Prefix string
}

var _ LenientPriceLadderLedgerRule = (*LenientPriceLadderLedgerCodePrefixRule)(nil)

func (l *LenientPriceLadderLedgerCodePrefixRule) Check(item *LenientPriceLadderLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientPriceLadderLedgerValidator runs every rule of a lenient price ladder ledger.
type LenientPriceLadderLedgerValidator struct {
	Rules []LenientPriceLadderLedgerRule
}

func (l *LenientPriceLadderLedgerValidator) Validate(item *LenientPriceLadderLedger) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientPriceLadderLedgerValidator) RequireValid(item *LenientPriceLadderLedger) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPriceLadderLedgerValidator) ValidateAll(items []*LenientPriceLadderLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPriceLadderLedgerValidator() *LenientPriceLadderLedgerValidator {
	return &LenientPriceLadderLedgerValidator{
		Rules: []LenientPriceLadderLedgerRule{
			&LenientPriceLadderLedgerDescriptionLengthRule{MaxLength: 3600},
			&LenientPriceLadderLedgerRequiredDescriptionRule{
				Message: "lenient price ladder ledger needs this field",
			},
			&LenientPriceLadderLedgerAllowedNameRule{Allowed: []string{}},
			&LenientPriceLadderLedgerCodeLengthRule{MaxLength: 120},
			&LenientPriceLadderLedgerPhoneLengthRule{MaxLength: 1000},
			&LenientPriceLadderLedgerCodePrefixRule{Prefix: "Q"},
		},
	}
}

// LenientPriceLadderLedgerStore keeps lenient price ladder ledgers by code.
type LenientPriceLadderLedgerStore interface {
	Find(code string) (*LenientPriceLadderLedger, bool)
	Save(item *LenientPriceLadderLedger)
	Remove(code string) bool
	List() []*LenientPriceLadderLedger
}

// MemoryLenientPriceLadderLedgerStore keeps records in memory, in the order they were first saved.
type MemoryLenientPriceLadderLedgerStore struct {
	Items map[string]*LenientPriceLadderLedger
	Order []string
}

var _ LenientPriceLadderLedgerStore = (*MemoryLenientPriceLadderLedgerStore)(nil)

func (m *MemoryLenientPriceLadderLedgerStore) Find(code string) (*LenientPriceLadderLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPriceLadderLedgerStore) Save(item *LenientPriceLadderLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPriceLadderLedgerStore) Remove(code string) bool {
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

func (m *MemoryLenientPriceLadderLedgerStore) List() []*LenientPriceLadderLedger {
	out := []*LenientPriceLadderLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPriceLadderLedgerStore() LenientPriceLadderLedgerStore {
	return &MemoryLenientPriceLadderLedgerStore{
		Items: map[string]*LenientPriceLadderLedger{},
		Order: []string{},
	}
}

// CachedLenientPriceLadderLedgerStore serves reads from a short-lived cache in front of another store.
type CachedLenientPriceLadderLedgerStore struct {
	Inner  LenientPriceLadderLedgerStore
	Cache  *cache.TTLCache[*LenientPriceLadderLedger]
	Hits   int
	Misses int
}

var _ LenientPriceLadderLedgerStore = (*CachedLenientPriceLadderLedgerStore)(nil)

func (c *CachedLenientPriceLadderLedgerStore) Find(code string) (*LenientPriceLadderLedger, bool) {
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

func (c *CachedLenientPriceLadderLedgerStore) Save(item *LenientPriceLadderLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPriceLadderLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPriceLadderLedgerStore) List() []*LenientPriceLadderLedger {
	return c.Inner.List()
}

func NewCachedLenientPriceLadderLedgerStore(inner LenientPriceLadderLedgerStore, ttl int, clockValue clock.Clock) LenientPriceLadderLedgerStore {
	return &CachedLenientPriceLadderLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPriceLadderLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPriceLadderLedgerQuery selects lenient price ladder ledgers. Empty fields match all.
type LenientPriceLadderLedgerQuery struct {
	Category   string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *LenientPriceLadderLedgerQuery) Matches(item *LenientPriceLadderLedger) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPriceLadderLedgerQuery) Apply(items []*LenientPriceLadderLedger) []*LenientPriceLadderLedger {
	matched := collections.Filter(items, func(candidate *LenientPriceLadderLedger) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPriceLadderLedgers(store LenientPriceLadderLedgerStore, query *LenientPriceLadderLedgerQuery) []*LenientPriceLadderLedger {
	return query.Apply(store.List())
}

// LenientPriceLadderLedgerAdjuster is one step of the lenient price ladder ledger calculation.
type LenientPriceLadderLedgerAdjuster interface {
	Describe() string
	Adjust(item *LenientPriceLadderLedger, value float64) float64
}

type MinimumLenientPriceLadderLedgerAdjuster struct {
	Minimum float64
}

var _ LenientPriceLadderLedgerAdjuster = (*MinimumLenientPriceLadderLedgerAdjuster)(nil)

func (m *MinimumLenientPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientPriceLadderLedgerAdjuster) Adjust(item *LenientPriceLadderLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredLenientPriceLadderLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientPriceLadderLedgerAdjuster = (*TieredLenientPriceLadderLedgerAdjuster)(nil)

func (tlplla *TieredLenientPriceLadderLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlplla.Bounds))
}

func (tlplla *TieredLenientPriceLadderLedgerAdjuster) Adjust(item *LenientPriceLadderLedger, value float64) float64 {
	for index := range len(tlplla.Bounds) {
		if value <= tlplla.Bounds[index] && index < len(tlplla.Rates) {
			return value * tlplla.Rates[index]
		}
	}
	return value
}

type CategoryLenientPriceLadderLedgerAdjuster struct {
	Factors map[string]float64
}

var _ LenientPriceLadderLedgerAdjuster = (*CategoryLenientPriceLadderLedgerAdjuster)(nil)

func (c *CategoryLenientPriceLadderLedgerAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryLenientPriceLadderLedgerAdjuster) Adjust(item *LenientPriceLadderLedger, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LenientPriceLadderLedgerEngine runs the lenient price ladder ledger steps in order and keeps a trace of
// each.
type LenientPriceLadderLedgerEngine struct {
	Steps   []LenientPriceLadderLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPriceLadderLedgerEngine) Evaluate(item *LenientPriceLadderLedger) float64 {
	current := item.NetLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientPriceLadderLedgerEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPriceLadderLedgerEngine) EvaluateAll(items []*LenientPriceLadderLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLenientPriceLadderLedgerEngine() *LenientPriceLadderLedgerEngine {
	return &LenientPriceLadderLedgerEngine{
		Steps: []LenientPriceLadderLedgerAdjuster{
			&MinimumLenientPriceLadderLedgerAdjuster{Minimum: 11.5},
			&TieredLenientPriceLadderLedgerAdjuster{
				Bounds: []float64{2181.0, 3417.0},
				Rates:  []float64{1.18, 0.86},
			},
			&CategoryLenientPriceLadderLedgerAdjuster{Factors: map[string]float64{"north": 1.1, "west": 1.32}},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 41472.8,
	}
}

// LenientPriceLadderLedgerView how screens and exports show a lenient price ladder ledger.
type LenientPriceLadderLedgerView struct {
	Code                string
	NameText            string
	Description         string
	DurationMinutesText string
	PhoneText           string
	Category            string
	Retries             string
	UnitPrice           string
	StatusLabel         string
}

func ToLenientPriceLadderLedgerView(item *LenientPriceLadderLedger) *LenientPriceLadderLedgerView {
	return &LenientPriceLadderLedgerView{
		Code:                text.Truncate(item.Code, 40),
		NameText:            item.Name,
		Description:         text.Truncate(item.Description, 80),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		PhoneText:           item.Phone,
		Category:            item.Category,
		Retries:             strconv.Itoa(item.Retries),
		UnitPrice:           strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPriceLadderLedgerViews(items []*LenientPriceLadderLedger) []*LenientPriceLadderLedgerView {
	views := []*LenientPriceLadderLedgerView{}
	for _, item := range items {
		views = append(views, ToLenientPriceLadderLedgerView(item))
	}
	return views
}

func SumLenientPriceLadderLedgerView(view *LenientPriceLadderLedgerView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedRetries) + parsedUnitPrice, nil
}

// ProbeLenientPriceLadderLedger runs the default retry policy against a probe that succeeds late.
func ProbeLenientPriceLadderLedger() int {
	policy := retry.DefaultPolicy("lenient-price-ladder-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LenientPriceLadderLedgerBudgetFit counts how many amounts fit in a budget of 2341.0, in order.
func LenientPriceLadderLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2341.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
