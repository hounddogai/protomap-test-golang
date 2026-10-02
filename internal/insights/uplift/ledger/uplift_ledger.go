// Package ledger holds the uplift ledger records of insights's uplift work, and the rules, stores, and
// calculations around them.
package ledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftLedgerStatus where a uplift ledger is in its life cycle.
type UpliftLedgerStatus string

const (
	UpliftLedgerStatusPlanned    UpliftLedgerStatus = "planned"
	UpliftLedgerStatusScheduled  UpliftLedgerStatus = "scheduled"
	UpliftLedgerStatusInProgress UpliftLedgerStatus = "in_progress"
	UpliftLedgerStatusCompleted  UpliftLedgerStatus = "completed"
	UpliftLedgerStatusCancelled  UpliftLedgerStatus = "cancelled"
)

// UpliftLedger is a uplift ledger as the uplift team keeps it.
type UpliftLedger struct {
	Code      string
	Name      string
	ExpiresAt int
	OwnerID   string
	Title     string
	Status    UpliftLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftLedger) IsTerminal() bool {
	switch u.Status {
	case UpliftLedgerStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftLedger) CanMoveTo(next UpliftLedgerStatus) bool {
	switch u.Status {
	case UpliftLedgerStatusPlanned:
		return next == UpliftLedgerStatusScheduled || next == UpliftLedgerStatusCompleted
	case UpliftLedgerStatusScheduled:
		return next == UpliftLedgerStatusInProgress || next == UpliftLedgerStatusCompleted
	case UpliftLedgerStatusInProgress:
		switch next {
		case UpliftLedgerStatusCancelled:
			return true
		}
		return false
	case UpliftLedgerStatusCompleted:
		switch next {
		case UpliftLedgerStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftLedger) MoveTo(next UpliftLedgerStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift ledger %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftLedger) Label() string {
	return fmt.Sprintf("%v %v", "uplift ledger", u.Code)
}

func (u *UpliftLedger) MeasuredValue() float64 {
	return float64(u.ExpiresAt)
}

func (u *UpliftLedger) Copy() *UpliftLedger {
	return &UpliftLedger{
		Code:      u.Code,
		Name:      u.Name,
		ExpiresAt: u.ExpiresAt,
		OwnerID:   u.OwnerID,
		Title:     u.Title,
		Status:    u.Status,
	}
}

func (u *UpliftLedger) GroupKey() string {
	return text.Normalize(u.Name)
}

// NewUpliftLedger starts a uplift ledger in status planned.
func NewUpliftLedger(code string, name string) *UpliftLedger {
	return &UpliftLedger{
		Code:      code,
		Name:      name,
		ExpiresAt: 0,
		OwnerID:   "",
		Title:     "",
		Status:    UpliftLedgerStatusPlanned,
	}
}

// UpliftLedgerRule is a rule a uplift ledger must pass. Check returns its problems, or none.
type UpliftLedgerRule interface {
	Check(item *UpliftLedger) []string
}

type UpliftLedgerRequiredNameRule struct {
	Message string
}

var _ UpliftLedgerRule = (*UpliftLedgerRequiredNameRule)(nil)

func (u *UpliftLedgerRequiredNameRule) Check(item *UpliftLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftLedgerCodePrefixRule struct {
	Prefix string
}

var _ UpliftLedgerRule = (*UpliftLedgerCodePrefixRule)(nil)

func (u *UpliftLedgerCodePrefixRule) Check(item *UpliftLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftLedgerRequiredOwnerIDRule struct {
	Message string
}

var _ UpliftLedgerRule = (*UpliftLedgerRequiredOwnerIDRule)(nil)

func (u *UpliftLedgerRequiredOwnerIDRule) Check(item *UpliftLedger) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftLedgerAllowedOwnerIDRule struct {
	Allowed []string
}

var _ UpliftLedgerRule = (*UpliftLedgerAllowedOwnerIDRule)(nil)

func (u *UpliftLedgerAllowedOwnerIDRule) Check(item *UpliftLedger) []string {
	if len(u.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(u.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is out of range", item.OwnerID)}
	}
	return []string{}
}

type UpliftLedgerCodeLengthRule struct {
	MaxLength int
}

var _ UpliftLedgerRule = (*UpliftLedgerCodeLengthRule)(nil)

func (u *UpliftLedgerCodeLengthRule) Check(item *UpliftLedger) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftLedgerValidator runs every rule of a uplift ledger.
type UpliftLedgerValidator struct {
	Rules []UpliftLedgerRule
}

func (u *UpliftLedgerValidator) Validate(item *UpliftLedger) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftLedgerValidator) RequireValid(item *UpliftLedger) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftLedgerValidator) ValidateAll(items []*UpliftLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftLedgerValidator() *UpliftLedgerValidator {
	return &UpliftLedgerValidator{
		Rules: []UpliftLedgerRule{
			&UpliftLedgerRequiredNameRule{Message: "uplift ledger needs an entry"},
			&UpliftLedgerCodePrefixRule{Prefix: "Q"},
			&UpliftLedgerRequiredOwnerIDRule{Message: "uplift ledger needs an entry"},
			&UpliftLedgerAllowedOwnerIDRule{Allowed: []string{"fallback", "weighted"}},
			&UpliftLedgerCodeLengthRule{MaxLength: 120},
		},
	}
}

// UpliftLedgerStore keeps uplift ledgers by code.
type UpliftLedgerStore interface {
	Find(code string) (*UpliftLedger, bool)
	Save(item *UpliftLedger)
	Remove(code string) bool
	List() []*UpliftLedger
}

// MemoryUpliftLedgerStore keeps records in memory, in the order they were first saved.
type MemoryUpliftLedgerStore struct {
	Items map[string]*UpliftLedger
	Order []string
}

var _ UpliftLedgerStore = (*MemoryUpliftLedgerStore)(nil)

func (m *MemoryUpliftLedgerStore) Find(code string) (*UpliftLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftLedgerStore) Save(item *UpliftLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftLedgerStore) Remove(code string) bool {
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

func (m *MemoryUpliftLedgerStore) List() []*UpliftLedger {
	out := []*UpliftLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftLedgerStore() UpliftLedgerStore {
	return &MemoryUpliftLedgerStore{Items: map[string]*UpliftLedger{}, Order: []string{}}
}

// CachedUpliftLedgerStore serves reads from a short-lived cache in front of another store.
type CachedUpliftLedgerStore struct {
	Inner  UpliftLedgerStore
	Cache  *cache.TTLCache[*UpliftLedger]
	Hits   int
	Misses int
}

var _ UpliftLedgerStore = (*CachedUpliftLedgerStore)(nil)

func (c *CachedUpliftLedgerStore) Find(code string) (*UpliftLedger, bool) {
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

func (c *CachedUpliftLedgerStore) Save(item *UpliftLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftLedgerStore) List() []*UpliftLedger {
	return c.Inner.List()
}

func NewCachedUpliftLedgerStore(inner UpliftLedgerStore, ttl int, clockValue clock.Clock) UpliftLedgerStore {
	return &CachedUpliftLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftLedgerQuery selects uplift ledgers. Empty fields match all.
type UpliftLedgerQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (u *UpliftLedgerQuery) Matches(item *UpliftLedger) bool {
	if u.Name != "" && text.Normalize(item.Name) != text.Normalize(u.Name) {
		return false
	}
	if item.ExpiresAt < u.MinExpiresAt {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftLedgerQuery) Apply(items []*UpliftLedger) []*UpliftLedger {
	matched := collections.Filter(items, func(candidate *UpliftLedger) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftLedgers(store UpliftLedgerStore, query *UpliftLedgerQuery) []*UpliftLedger {
	return query.Apply(store.List())
}

// UpliftLedgerStep is one step of the uplift ledger calculation.
type UpliftLedgerStep interface {
	Describe() string
	Adjust(item *UpliftLedger, value float64) float64
}

type RoundingUpliftLedgerAdjuster struct {
	Step float64
}

var _ UpliftLedgerStep = (*RoundingUpliftLedgerAdjuster)(nil)

func (r *RoundingUpliftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftLedgerAdjuster) Adjust(item *UpliftLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapUpliftLedgerAdjuster struct {
	Cap float64
}

var _ UpliftLedgerStep = (*CapUpliftLedgerAdjuster)(nil)

func (c *CapUpliftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftLedgerAdjuster) Adjust(item *UpliftLedger, value float64) float64 {
	return min(value, c.Cap)
}

type TieredUpliftLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftLedgerStep = (*TieredUpliftLedgerAdjuster)(nil)

func (tula *TieredUpliftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tula.Bounds))
}

func (tula *TieredUpliftLedgerAdjuster) Adjust(item *UpliftLedger, value float64) float64 {
	for index := range len(tula.Bounds) {
		if value <= tula.Bounds[index] && index < len(tula.Rates) {
			return value * tula.Rates[index]
		}
	}
	return value
}

type UpliftLedgerExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ UpliftLedgerStep = (*UpliftLedgerExpiresAtOffsetAdjuster)(nil)

func (u *UpliftLedgerExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", u.Weight)
}

func (u *UpliftLedgerExpiresAtOffsetAdjuster) Adjust(item *UpliftLedger, value float64) float64 {
	return value + float64(item.ExpiresAt)*u.Weight
}

type PercentUpliftLedgerAdjuster struct {
	Percent float64
}

var _ UpliftLedgerStep = (*PercentUpliftLedgerAdjuster)(nil)

func (p *PercentUpliftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftLedgerAdjuster) Adjust(item *UpliftLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedUpliftLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftLedgerStep = (*FlaggedUpliftLedgerAdjuster)(nil)

func (f *FlaggedUpliftLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftLedgerAdjuster) Adjust(item *UpliftLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// UpliftLedgerEngine runs the uplift ledger steps in order and keeps a trace of each.
type UpliftLedgerEngine struct {
	Steps   []UpliftLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftLedgerEngine) Evaluate(item *UpliftLedger) float64 {
	current := item.MeasuredValue()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftLedgerEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftLedgerEngine) EvaluateAll(items []*UpliftLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Evaluate(item)
	}
	return results
}

func DefaultUpliftLedgerEngine(flagsValue *flags.Registry) *UpliftLedgerEngine {
	return &UpliftLedgerEngine{
		Steps: []UpliftLedgerStep{
			&RoundingUpliftLedgerAdjuster{Step: 0.1},
			&CapUpliftLedgerAdjuster{Cap: 35393.0},
			&TieredUpliftLedgerAdjuster{Bounds: []float64{2563.0, 9414.0}, Rates: []float64{0.85, 0.89}},
			&UpliftLedgerExpiresAtOffsetAdjuster{Weight: 1.8},
			&PercentUpliftLedgerAdjuster{Percent: 21.4},
			&FlaggedUpliftLedgerAdjuster{Flags: flagsValue, Flag: "uplift-ledger-weighted", Percent: 6.4},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 20851.2,
	}
}

// UpliftLedgerView how screens and exports show a uplift ledger.
type UpliftLedgerView struct {
	Code        string
	NameText    string
	ExpiresAt   string
	OwnerID     string
	Title       string
	StatusLabel string
}

func ToUpliftLedgerView(item *UpliftLedger) *UpliftLedgerView {
	return &UpliftLedgerView{
		Code:        item.Code,
		NameText:    text.Truncate(item.Name, 40),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		OwnerID:     item.OwnerID,
		Title:       text.Truncate(item.Title, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftLedgerViews(items []*UpliftLedger) []*UpliftLedgerView {
	views := []*UpliftLedgerView{}
	for _, item := range items {
		views = append(views, ToUpliftLedgerView(item))
	}
	return views
}

func SumUpliftLedgerView(view *UpliftLedgerView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedExpiresAt), nil
}

// UpliftLedgerWorkflow moves uplift ledgers through their life cycle and keeps a journal of what it did.
type UpliftLedgerWorkflow struct {
	Store     UpliftLedgerStore
	Validator *UpliftLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftLedgerEngine
}

func (u *UpliftLedgerWorkflow) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftLedgerWorkflow) Open(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift ledger %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftLedgerStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (u *UpliftLedgerWorkflow) Retire(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift ledger %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftLedgerStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (u *UpliftLedgerWorkflow) Quote(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift ledger %v not found", code)
	}
	result := u.Engine.Evaluate(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftLedgerWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftLedgerWorkflow(store UpliftLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *UpliftLedgerWorkflow {
	return &UpliftLedgerWorkflow{
		Store:     store,
		Validator: DefaultUpliftLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftLedgerEngine(flagsValue),
	}
}

// UpliftLedgerBudgetFit counts how many amounts fit in a budget of 72120.0, in order.
func UpliftLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72120.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeUpliftLedgerCode puts a uplift ledger code in its canonical UL- form.
func NormalizeUpliftLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UL-") {
		return clean
	}
	return fmt.Sprintf("UL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func UpliftLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func UpliftLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
