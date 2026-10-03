// Package ledger holds the adaptive allocation ledger records of replenishment's allocation work, and the
// rules, stores, and calculations around them.
package ledger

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

// AdaptiveAllocationLedgerStatus where a adaptive allocation ledger is in its life cycle.
type AdaptiveAllocationLedgerStatus string

const (
	AdaptiveAllocationLedgerStatusIdle     AdaptiveAllocationLedgerStatus = "idle"
	AdaptiveAllocationLedgerStatusWarming  AdaptiveAllocationLedgerStatus = "warming"
	AdaptiveAllocationLedgerStatusReady    AdaptiveAllocationLedgerStatus = "ready"
	AdaptiveAllocationLedgerStatusDraining AdaptiveAllocationLedgerStatus = "draining"
	AdaptiveAllocationLedgerStatusStopped  AdaptiveAllocationLedgerStatus = "stopped"
)

// AdaptiveAllocationLedger is one adaptive allocation ledger, with what the planners need to act on it.
type AdaptiveAllocationLedger struct {
	Code         string
	Label        string
	ContactEmail string
	Capacity     int
	Threshold    float64
	Ratio        float64
	UnitPrice    float64
	Status       AdaptiveAllocationLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAllocationLedger) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAllocationLedgerStatusStopped:
		return true
	}
	return false
}

func (a *AdaptiveAllocationLedger) CanMoveTo(next AdaptiveAllocationLedgerStatus) bool {
	switch a.Status {
	case AdaptiveAllocationLedgerStatusIdle:
		switch next {
		case AdaptiveAllocationLedgerStatusWarming, AdaptiveAllocationLedgerStatusDraining:
			return true
		}
		return false
	case AdaptiveAllocationLedgerStatusWarming:
		return next == AdaptiveAllocationLedgerStatusStopped
	case AdaptiveAllocationLedgerStatusReady:
		return next == AdaptiveAllocationLedgerStatusDraining || next == AdaptiveAllocationLedgerStatusStopped
	case AdaptiveAllocationLedgerStatusDraining:
		return next == AdaptiveAllocationLedgerStatusStopped
	}
	return false
}

func (a *AdaptiveAllocationLedger) MoveTo(next AdaptiveAllocationLedgerStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive allocation ledger %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveAllocationLedger) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AdaptiveAllocationLedger) AdjustedExposure() float64 {
	return math.Round(float64(a.Capacity)*a.UnitPrice*100) / 100
}

func (a *AdaptiveAllocationLedger) Copy() *AdaptiveAllocationLedger {
	return &AdaptiveAllocationLedger{
		Code:         a.Code,
		Label:        a.Label,
		ContactEmail: a.ContactEmail,
		Capacity:     a.Capacity,
		Threshold:    a.Threshold,
		Ratio:        a.Ratio,
		UnitPrice:    a.UnitPrice,
		Status:       a.Status,
	}
}

func (a *AdaptiveAllocationLedger) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveAllocationLedger starts a adaptive allocation ledger in status idle.
func NewAdaptiveAllocationLedger(code string, label string) *AdaptiveAllocationLedger {
	return &AdaptiveAllocationLedger{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Capacity:     0,
		Threshold:    0.0,
		Ratio:        0.0,
		UnitPrice:    0.0,
		Status:       AdaptiveAllocationLedgerStatusIdle,
	}
}

// AdaptiveAllocationLedgerRule is a rule a adaptive allocation ledger must pass. Check returns its problems,
// or none.
type AdaptiveAllocationLedgerRule interface {
	Check(item *AdaptiveAllocationLedger) []string
}

type AdaptiveAllocationLedgerRequiredCodeRule struct {
	Message string
}

var _ AdaptiveAllocationLedgerRule = (*AdaptiveAllocationLedgerRequiredCodeRule)(nil)

func (a *AdaptiveAllocationLedgerRequiredCodeRule) Check(item *AdaptiveAllocationLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveAllocationLedgerLabelLengthRule struct {
	MaxLength int
}

var _ AdaptiveAllocationLedgerRule = (*AdaptiveAllocationLedgerLabelLengthRule)(nil)

func (a *AdaptiveAllocationLedgerLabelLengthRule) Check(item *AdaptiveAllocationLedger) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveAllocationLedgerCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveAllocationLedgerRule = (*AdaptiveAllocationLedgerCodePrefixRule)(nil)

func (a *AdaptiveAllocationLedgerCodePrefixRule) Check(item *AdaptiveAllocationLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AdaptiveAllocationLedgerValidator runs every rule of a adaptive allocation ledger.
type AdaptiveAllocationLedgerValidator struct {
	Rules []AdaptiveAllocationLedgerRule
}

func (a *AdaptiveAllocationLedgerValidator) Validate(item *AdaptiveAllocationLedger) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveAllocationLedgerValidator) RequireValid(item *AdaptiveAllocationLedger) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveAllocationLedgerValidator) ValidateAll(items []*AdaptiveAllocationLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveAllocationLedgerValidator() *AdaptiveAllocationLedgerValidator {
	return &AdaptiveAllocationLedgerValidator{
		Rules: []AdaptiveAllocationLedgerRule{
			&AdaptiveAllocationLedgerRequiredCodeRule{Message: "adaptive allocation ledger needs a value"},
			&AdaptiveAllocationLedgerLabelLengthRule{MaxLength: 86400},
			&AdaptiveAllocationLedgerCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// AdaptiveAllocationLedgerStore keeps adaptive allocation ledgers by code.
type AdaptiveAllocationLedgerStore interface {
	Find(code string) (*AdaptiveAllocationLedger, bool)
	Save(item *AdaptiveAllocationLedger)
	Remove(code string) bool
	List() []*AdaptiveAllocationLedger
}

// MemoryAdaptiveAllocationLedgerStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveAllocationLedgerStore struct {
	Items map[string]*AdaptiveAllocationLedger
	Order []string
}

var _ AdaptiveAllocationLedgerStore = (*MemoryAdaptiveAllocationLedgerStore)(nil)

func (m *MemoryAdaptiveAllocationLedgerStore) Find(code string) (*AdaptiveAllocationLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveAllocationLedgerStore) Save(item *AdaptiveAllocationLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveAllocationLedgerStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveAllocationLedgerStore) List() []*AdaptiveAllocationLedger {
	out := []*AdaptiveAllocationLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveAllocationLedgerStore() AdaptiveAllocationLedgerStore {
	return &MemoryAdaptiveAllocationLedgerStore{
		Items: map[string]*AdaptiveAllocationLedger{},
		Order: []string{},
	}
}

// CachedAdaptiveAllocationLedgerStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveAllocationLedgerStore struct {
	Inner  AdaptiveAllocationLedgerStore
	Cache  *cache.TTLCache[*AdaptiveAllocationLedger]
	Hits   int
	Misses int
}

var _ AdaptiveAllocationLedgerStore = (*CachedAdaptiveAllocationLedgerStore)(nil)

func (c *CachedAdaptiveAllocationLedgerStore) Find(code string) (*AdaptiveAllocationLedger, bool) {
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

func (c *CachedAdaptiveAllocationLedgerStore) Save(item *AdaptiveAllocationLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveAllocationLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveAllocationLedgerStore) List() []*AdaptiveAllocationLedger {
	return c.Inner.List()
}

func NewCachedAdaptiveAllocationLedgerStore(inner AdaptiveAllocationLedgerStore, ttl int, clockValue clock.Clock) AdaptiveAllocationLedgerStore {
	return &CachedAdaptiveAllocationLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveAllocationLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveAllocationLedgerQuery selects adaptive allocation ledgers. Empty fields match all.
type AdaptiveAllocationLedgerQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (a *AdaptiveAllocationLedgerQuery) Matches(item *AdaptiveAllocationLedger) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Capacity < a.MinCapacity {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveAllocationLedgerQuery) Apply(items []*AdaptiveAllocationLedger) []*AdaptiveAllocationLedger {
	matched := collections.Filter(items, func(candidate *AdaptiveAllocationLedger) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveAllocationLedgers(store AdaptiveAllocationLedgerStore, query *AdaptiveAllocationLedgerQuery) []*AdaptiveAllocationLedger {
	return query.Apply(store.List())
}

// AdaptiveAllocationLedgerView how screens and exports show a adaptive allocation ledger.
type AdaptiveAllocationLedgerView struct {
	Code             string
	LabelText        string
	ContactEmailText string
	Capacity         string
	Threshold        string
	Ratio            string
	UnitPrice        string
	StatusLabel      string
}

func ToAdaptiveAllocationLedgerView(item *AdaptiveAllocationLedger) *AdaptiveAllocationLedgerView {
	return &AdaptiveAllocationLedgerView{
		Code:             item.Code,
		LabelText:        item.Label,
		ContactEmailText: item.ContactEmail,
		Capacity:         strconv.Itoa(item.Capacity),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveAllocationLedgerViews(items []*AdaptiveAllocationLedger) []*AdaptiveAllocationLedgerView {
	views := []*AdaptiveAllocationLedgerView{}
	for _, item := range items {
		views = append(views, ToAdaptiveAllocationLedgerView(item))
	}
	return views
}

func SumAdaptiveAllocationLedgerView(view *AdaptiveAllocationLedgerView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedCapacity) + parsedThreshold + parsedRatio, nil
}

// AdaptiveAllocationLedgerReport totals of adaptive allocation ledgers by label.
type AdaptiveAllocationLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AdaptiveAllocationLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AdaptiveAllocationLedgerReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAdaptiveAllocationLedgerReport(title string, items []*AdaptiveAllocationLedger, clockValue clock.Clock) *AdaptiveAllocationLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &AdaptiveAllocationLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AdaptiveAllocationLedgerManager moves adaptive allocation ledgers through their life cycle and keeps a
// journal of what it did.
type AdaptiveAllocationLedgerManager struct {
	Store     AdaptiveAllocationLedgerStore
	Validator *AdaptiveAllocationLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveAllocationLedgerManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveAllocationLedgerManager) Submit(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive allocation ledger %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveAllocationLedgerStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AdaptiveAllocationLedgerManager) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive allocation ledger %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveAllocationLedgerStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AdaptiveAllocationLedgerManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveAllocationLedgerManager(store AdaptiveAllocationLedgerStore, clockValue clock.Clock) *AdaptiveAllocationLedgerManager {
	return &AdaptiveAllocationLedgerManager{
		Store:     store,
		Validator: DefaultAdaptiveAllocationLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AdaptiveAllocationLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func AdaptiveAllocationLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
