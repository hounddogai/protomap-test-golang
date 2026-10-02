// Package ledger holds the weighted price zone ledger records of pricingops's price zone work, and the rules,
// stores, and calculations around them.
package ledger

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedPriceZoneLedgerStatus where a weighted price zone ledger is in its life cycle.
type WeightedPriceZoneLedgerStatus string

const (
	WeightedPriceZoneLedgerStatusProposed  WeightedPriceZoneLedgerStatus = "proposed"
	WeightedPriceZoneLedgerStatusApproved  WeightedPriceZoneLedgerStatus = "approved"
	WeightedPriceZoneLedgerStatusRejected  WeightedPriceZoneLedgerStatus = "rejected"
	WeightedPriceZoneLedgerStatusWithdrawn WeightedPriceZoneLedgerStatus = "withdrawn"
)

// WeightedPriceZoneLedger is a weighted price zone ledger as the price zone team keeps it.
type WeightedPriceZoneLedger struct {
	Code        string
	Name        string
	Source      string
	ExpiresAt   int
	Approved    bool
	Visible     bool
	Weight      float64
	Maximum     float64
	Description string
	Version     int
	Status      WeightedPriceZoneLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPriceZoneLedger) IsTerminal() bool {
	switch w.Status {
	case WeightedPriceZoneLedgerStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedPriceZoneLedger) CanMoveTo(next WeightedPriceZoneLedgerStatus) bool {
	switch w.Status {
	case WeightedPriceZoneLedgerStatusProposed:
		return next == WeightedPriceZoneLedgerStatusApproved || next == WeightedPriceZoneLedgerStatusWithdrawn
	case WeightedPriceZoneLedgerStatusApproved:
		return next == WeightedPriceZoneLedgerStatusRejected || next == WeightedPriceZoneLedgerStatusWithdrawn
	case WeightedPriceZoneLedgerStatusRejected:
		return next == WeightedPriceZoneLedgerStatusWithdrawn
	}
	return false
}

func (w *WeightedPriceZoneLedger) MoveTo(next WeightedPriceZoneLedgerStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted price zone ledger %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.ExpiresAt = int(time.Now().Unix())
	w.Version += 1
	return nil
}

func (w *WeightedPriceZoneLedger) Label() string {
	return fmt.Sprintf("%v %v", "weighted price zone ledger", w.Code)
}

func (w *WeightedPriceZoneLedger) ProjectedTotal() float64 {
	return math.Round((float64(w.ExpiresAt)+w.Maximum)*100) / 100
}

func (w *WeightedPriceZoneLedger) Copy() *WeightedPriceZoneLedger {
	return &WeightedPriceZoneLedger{
		Code:        w.Code,
		Name:        w.Name,
		Source:      w.Source,
		ExpiresAt:   w.ExpiresAt,
		Approved:    w.Approved,
		Visible:     w.Visible,
		Weight:      w.Weight,
		Maximum:     w.Maximum,
		Description: w.Description,
		Version:     w.Version,
		Status:      w.Status,
	}
}

func (w *WeightedPriceZoneLedger) GroupKey() string {
	return text.Normalize(w.Source)
}

// NewWeightedPriceZoneLedger starts a weighted price zone ledger in status proposed.
func NewWeightedPriceZoneLedger(code string, name string) *WeightedPriceZoneLedger {
	return &WeightedPriceZoneLedger{
		Code:        code,
		Name:        name,
		Source:      "",
		ExpiresAt:   0,
		Approved:    false,
		Visible:     false,
		Weight:      0.0,
		Maximum:     0.0,
		Description: "",
		Version:     0,
		Status:      WeightedPriceZoneLedgerStatusProposed,
	}
}

// WeightedPriceZoneLedgerRule is a rule a weighted price zone ledger must pass. Check returns its problems,
// or none.
type WeightedPriceZoneLedgerRule interface {
	Check(item *WeightedPriceZoneLedger) []string
}

type WeightedPriceZoneLedgerCodeLengthRule struct {
	MaxLength int
}

var _ WeightedPriceZoneLedgerRule = (*WeightedPriceZoneLedgerCodeLengthRule)(nil)

func (w *WeightedPriceZoneLedgerCodeLengthRule) Check(item *WeightedPriceZoneLedger) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPriceZoneLedgerApprovedGuardRule struct {
	Limit int
}

var _ WeightedPriceZoneLedgerRule = (*WeightedPriceZoneLedgerApprovedGuardRule)(nil)

func (w *WeightedPriceZoneLedgerApprovedGuardRule) Check(item *WeightedPriceZoneLedger) []string {
	if item.Approved && item.ExpiresAt > w.Limit {
		return []string{fmt.Sprintf("expires at %v exceeds %v while approved", item.ExpiresAt, w.Limit)}
	}
	return []string{}
}

type WeightedPriceZoneLedgerAllowedCodeRule struct {
	Allowed []string
}

var _ WeightedPriceZoneLedgerRule = (*WeightedPriceZoneLedgerAllowedCodeRule)(nil)

func (w *WeightedPriceZoneLedgerAllowedCodeRule) Check(item *WeightedPriceZoneLedger) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type WeightedPriceZoneLedgerExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ WeightedPriceZoneLedgerRule = (*WeightedPriceZoneLedgerExpiresAtRangeRule)(nil)

func (w *WeightedPriceZoneLedgerExpiresAtRangeRule) Check(item *WeightedPriceZoneLedger) []string {
	value := item.ExpiresAt
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WeightedPriceZoneLedgerSourceLengthRule struct {
	MaxLength int
}

var _ WeightedPriceZoneLedgerRule = (*WeightedPriceZoneLedgerSourceLengthRule)(nil)

func (w *WeightedPriceZoneLedgerSourceLengthRule) Check(item *WeightedPriceZoneLedger) []string {
	size := len(item.Source)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedPriceZoneLedgerValidator runs every rule of a weighted price zone ledger.
type WeightedPriceZoneLedgerValidator struct {
	Rules []WeightedPriceZoneLedgerRule
}

func (w *WeightedPriceZoneLedgerValidator) Validate(item *WeightedPriceZoneLedger) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedPriceZoneLedgerValidator) RequireValid(item *WeightedPriceZoneLedger) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedPriceZoneLedgerValidator) ValidateAll(items []*WeightedPriceZoneLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedPriceZoneLedgerValidator() *WeightedPriceZoneLedgerValidator {
	return &WeightedPriceZoneLedgerValidator{
		Rules: []WeightedPriceZoneLedgerRule{
			&WeightedPriceZoneLedgerCodeLengthRule{MaxLength: 64},
			&WeightedPriceZoneLedgerApprovedGuardRule{Limit: 32},
			&WeightedPriceZoneLedgerAllowedCodeRule{Allowed: []string{}},
			&WeightedPriceZoneLedgerExpiresAtRangeRule{Min: 32, Max: 3600},
			&WeightedPriceZoneLedgerSourceLengthRule{MaxLength: 64},
		},
	}
}

// WeightedPriceZoneLedgerStore keeps weighted price zone ledgers by code.
type WeightedPriceZoneLedgerStore interface {
	Find(code string) (*WeightedPriceZoneLedger, bool)
	Save(item *WeightedPriceZoneLedger)
	Remove(code string) bool
	List() []*WeightedPriceZoneLedger
}

// MemoryWeightedPriceZoneLedgerStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPriceZoneLedgerStore struct {
	Items map[string]*WeightedPriceZoneLedger
	Order []string
}

var _ WeightedPriceZoneLedgerStore = (*MemoryWeightedPriceZoneLedgerStore)(nil)

func (m *MemoryWeightedPriceZoneLedgerStore) Find(code string) (*WeightedPriceZoneLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPriceZoneLedgerStore) Save(item *WeightedPriceZoneLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPriceZoneLedgerStore) Remove(code string) bool {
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

func (m *MemoryWeightedPriceZoneLedgerStore) List() []*WeightedPriceZoneLedger {
	out := []*WeightedPriceZoneLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPriceZoneLedgerStore() WeightedPriceZoneLedgerStore {
	return &MemoryWeightedPriceZoneLedgerStore{Items: map[string]*WeightedPriceZoneLedger{}, Order: []string{}}
}

// CachedWeightedPriceZoneLedgerStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPriceZoneLedgerStore struct {
	Inner  WeightedPriceZoneLedgerStore
	Cache  *cache.TTLCache[*WeightedPriceZoneLedger]
	Hits   int
	Misses int
}

var _ WeightedPriceZoneLedgerStore = (*CachedWeightedPriceZoneLedgerStore)(nil)

func (c *CachedWeightedPriceZoneLedgerStore) Find(code string) (*WeightedPriceZoneLedger, bool) {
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

func (c *CachedWeightedPriceZoneLedgerStore) Save(item *WeightedPriceZoneLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPriceZoneLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPriceZoneLedgerStore) List() []*WeightedPriceZoneLedger {
	return c.Inner.List()
}

func NewCachedWeightedPriceZoneLedgerStore(inner WeightedPriceZoneLedgerStore, ttl int, clockValue clock.Clock) WeightedPriceZoneLedgerStore {
	return &CachedWeightedPriceZoneLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPriceZoneLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPriceZoneLedgerQuery selects weighted price zone ledgers. Empty fields match all.
type WeightedPriceZoneLedgerQuery struct {
	Source     string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (w *WeightedPriceZoneLedgerQuery) Matches(item *WeightedPriceZoneLedger) bool {
	if w.Source != "" && text.Normalize(item.Source) != text.Normalize(w.Source) {
		return false
	}
	if item.Maximum < w.MinMaximum {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPriceZoneLedgerQuery) Apply(items []*WeightedPriceZoneLedger) []*WeightedPriceZoneLedger {
	matched := collections.Filter(items, func(candidate *WeightedPriceZoneLedger) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPriceZoneLedgers(store WeightedPriceZoneLedgerStore, query *WeightedPriceZoneLedgerQuery) []*WeightedPriceZoneLedger {
	return query.Apply(store.List())
}

// WeightedPriceZoneLedgerModifier is one step of the weighted price zone ledger calculation.
type WeightedPriceZoneLedgerModifier interface {
	Describe() string
	Adjust(item *WeightedPriceZoneLedger, value float64) float64
}

type CapWeightedPriceZoneLedgerAdjuster struct {
	Cap float64
}

var _ WeightedPriceZoneLedgerModifier = (*CapWeightedPriceZoneLedgerAdjuster)(nil)

func (c *CapWeightedPriceZoneLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedPriceZoneLedgerAdjuster) Adjust(item *WeightedPriceZoneLedger, value float64) float64 {
	return min(value, c.Cap)
}

type TieredWeightedPriceZoneLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedPriceZoneLedgerModifier = (*TieredWeightedPriceZoneLedgerAdjuster)(nil)

func (twpzla *TieredWeightedPriceZoneLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twpzla.Bounds))
}

func (twpzla *TieredWeightedPriceZoneLedgerAdjuster) Adjust(item *WeightedPriceZoneLedger, value float64) float64 {
	for index := range len(twpzla.Bounds) {
		if value <= twpzla.Bounds[index] && index < len(twpzla.Rates) {
			return value * twpzla.Rates[index]
		}
	}
	return value
}

type RoundingWeightedPriceZoneLedgerAdjuster struct {
	Step float64
}

var _ WeightedPriceZoneLedgerModifier = (*RoundingWeightedPriceZoneLedgerAdjuster)(nil)

func (r *RoundingWeightedPriceZoneLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedPriceZoneLedgerAdjuster) Adjust(item *WeightedPriceZoneLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WeightedPriceZoneLedgerEngine runs the weighted price zone ledger steps in order and keeps a trace of each.
type WeightedPriceZoneLedgerEngine struct {
	Steps   []WeightedPriceZoneLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedPriceZoneLedgerEngine) Run(item *WeightedPriceZoneLedger) float64 {
	current := item.ProjectedTotal()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedPriceZoneLedgerEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedPriceZoneLedgerEngine) EvaluateAll(items []*WeightedPriceZoneLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWeightedPriceZoneLedgerEngine() *WeightedPriceZoneLedgerEngine {
	return &WeightedPriceZoneLedgerEngine{
		Steps: []WeightedPriceZoneLedgerModifier{
			&CapWeightedPriceZoneLedgerAdjuster{Cap: 42937.0},
			&TieredWeightedPriceZoneLedgerAdjuster{
				Bounds: []float64{5229.0, 9731.0},
				Rates:  []float64{1.07, 1.06},
			},
			&RoundingWeightedPriceZoneLedgerAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 3544.1,
	}
}

// WeightedPriceZoneLedgerView how screens and exports show a weighted price zone ledger.
type WeightedPriceZoneLedgerView struct {
	Code            string
	Name            string
	Source          string
	ExpiresAt       string
	Approved        string
	Visible         string
	Weight          string
	Maximum         string
	DescriptionText string
	VersionText     string
	StatusLabel     string
}

func ToWeightedPriceZoneLedgerView(item *WeightedPriceZoneLedger) *WeightedPriceZoneLedgerView {
	return &WeightedPriceZoneLedgerView{
		Code:            text.Truncate(item.Code, 120),
		Name:            item.Name,
		Source:          item.Source,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		Approved:        fmt.Sprintf("%v", item.Approved),
		Visible:         fmt.Sprintf("%v", item.Visible),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DescriptionText: text.Truncate(item.Description, 64),
		VersionText:     strconv.Itoa(item.Version),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedPriceZoneLedgerViews(items []*WeightedPriceZoneLedger) []*WeightedPriceZoneLedgerView {
	views := []*WeightedPriceZoneLedgerView{}
	for _, item := range items {
		views = append(views, ToWeightedPriceZoneLedgerView(item))
	}
	return views
}

func SumWeightedPriceZoneLedgerView(view *WeightedPriceZoneLedgerView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedExpiresAt) + parsedWeight + parsedMaximum, nil
}

// WeightedPriceZoneLedgerReport totals of weighted price zone ledgers by source.
type WeightedPriceZoneLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedPriceZoneLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedPriceZoneLedgerReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedPriceZoneLedgerReport(title string, items []*WeightedPriceZoneLedger, clockValue clock.Clock) *WeightedPriceZoneLedgerReport {
	groups := collections.GroupBy(items, func(entry *WeightedPriceZoneLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedPriceZoneLedger) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedPriceZoneLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedPriceZoneLedgerCoordinator moves weighted price zone ledgers through their life cycle and keeps a
// journal of what it did.
type WeightedPriceZoneLedgerCoordinator struct {
	Store     WeightedPriceZoneLedgerStore
	Validator *WeightedPriceZoneLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedPriceZoneLedgerEngine
}

func (w *WeightedPriceZoneLedgerCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedPriceZoneLedgerCoordinator) Start(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted price zone ledger %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedPriceZoneLedgerStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedPriceZoneLedgerCoordinator) Settle(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted price zone ledger %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedPriceZoneLedgerStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedPriceZoneLedgerCoordinator) Score(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted price zone ledger %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedPriceZoneLedgerCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedPriceZoneLedgerCoordinator(store WeightedPriceZoneLedgerStore, clockValue clock.Clock) *WeightedPriceZoneLedgerCoordinator {
	return &WeightedPriceZoneLedgerCoordinator{
		Store:     store,
		Validator: DefaultWeightedPriceZoneLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedPriceZoneLedgerEngine(),
	}
}

func WeightedPriceZoneLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeWeightedPriceZoneLedgerCode puts a weighted price zone ledger code in its canonical WPZL- form.
func NormalizeWeightedPriceZoneLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WPZL-") {
		return clean
	}
	return fmt.Sprintf("WPZL-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WeightedPriceZoneLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
