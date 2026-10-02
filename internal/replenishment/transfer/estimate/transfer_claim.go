package estimate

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

// TransferClaimStatus where a transfer claim is in its life cycle.
type TransferClaimStatus string

const (
	TransferClaimStatusNew     TransferClaimStatus = "new"
	TransferClaimStatusQueued  TransferClaimStatus = "queued"
	TransferClaimStatusRunning TransferClaimStatus = "running"
	TransferClaimStatusDone    TransferClaimStatus = "done"
	TransferClaimStatusFailed  TransferClaimStatus = "failed"
)

// TransferClaim is a transfer claim as the transfer team keeps it.
type TransferClaim struct {
	Code         string
	Label        string
	SKU          string
	Attempts     int
	ReorderPoint int
	Notes        string
	Active       bool
	StoreID      string
	FloorValue   float64
	Status       TransferClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tc *TransferClaim) IsTerminal() bool {
	switch tc.Status {
	case TransferClaimStatusFailed:
		return true
	}
	return false
}

func (tc *TransferClaim) CanMoveTo(next TransferClaimStatus) bool {
	switch tc.Status {
	case TransferClaimStatusNew:
		return next == TransferClaimStatusFailed
	case TransferClaimStatusQueued:
		switch next {
		case TransferClaimStatusFailed:
			return true
		}
		return false
	case TransferClaimStatusRunning:
		return next == TransferClaimStatusFailed
	case TransferClaimStatusDone:
		switch next {
		case TransferClaimStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (tc *TransferClaim) MoveTo(next TransferClaimStatus) error {
	if !tc.CanMoveTo(next) {
		return fmt.Errorf("transfer claim %v cannot move from %v to %v", tc.Code, tc.Status, next)
	}
	tc.Status = next
	return nil
}

func (tc *TransferClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", tc.Code, tc.Label)
}

func (tc *TransferClaim) EffectiveValue() float64 {
	return math.Round((tc.FloorValue-float64(tc.Attempts))*100) / 100
}

func (tc *TransferClaim) Copy() *TransferClaim {
	return &TransferClaim{
		Code:         tc.Code,
		Label:        tc.Label,
		SKU:          tc.SKU,
		Attempts:     tc.Attempts,
		ReorderPoint: tc.ReorderPoint,
		Notes:        tc.Notes,
		Active:       tc.Active,
		StoreID:      tc.StoreID,
		FloorValue:   tc.FloorValue,
		Status:       tc.Status,
	}
}

func (tc *TransferClaim) GroupKey() string {
	return text.Normalize(tc.Label)
}

// NewTransferClaim starts a transfer claim in status new.
func NewTransferClaim(code string, label string) *TransferClaim {
	return &TransferClaim{
		Code:         code,
		Label:        label,
		SKU:          "",
		Attempts:     0,
		ReorderPoint: 0,
		Notes:        "",
		Active:       false,
		StoreID:      "",
		FloorValue:   0.0,
		Status:       TransferClaimStatusNew,
	}
}

// TransferClaimRule is a rule a transfer claim must pass. Check returns its problems, or none.
type TransferClaimRule interface {
	Check(item *TransferClaim) []string
}

type TransferClaimFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ TransferClaimRule = (*TransferClaimFloorValueRangeRule)(nil)

func (tcfvrr *TransferClaimFloorValueRangeRule) Check(item *TransferClaim) []string {
	value := item.FloorValue
	if value < tcfvrr.Min || value > tcfvrr.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, tcfvrr.Min, tcfvrr.Max)}
	}
	return []string{}
}

type TransferClaimRequiredSKURule struct {
	Message string
}

var _ TransferClaimRule = (*TransferClaimRequiredSKURule)(nil)

func (tcrsr *TransferClaimRequiredSKURule) Check(item *TransferClaim) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{tcrsr.Message}
	}
	return []string{}
}

type TransferClaimRequiredLabelRule struct {
	Message string
}

var _ TransferClaimRule = (*TransferClaimRequiredLabelRule)(nil)

func (tcrlr *TransferClaimRequiredLabelRule) Check(item *TransferClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{tcrlr.Message}
	}
	return []string{}
}

type TransferClaimRequiredCodeRule struct {
	Message string
}

var _ TransferClaimRule = (*TransferClaimRequiredCodeRule)(nil)

func (tcrcr *TransferClaimRequiredCodeRule) Check(item *TransferClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tcrcr.Message}
	}
	return []string{}
}

type TransferClaimCodeLengthRule struct {
	MaxLength int
}

var _ TransferClaimRule = (*TransferClaimCodeLengthRule)(nil)

func (tcclr *TransferClaimCodeLengthRule) Check(item *TransferClaim) []string {
	size := len(item.Code)
	if size > tcclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tcclr.MaxLength)}
	}
	return []string{}
}

type TransferClaimActiveGuardRule struct {
	Limit int
}

var _ TransferClaimRule = (*TransferClaimActiveGuardRule)(nil)

func (tcagr *TransferClaimActiveGuardRule) Check(item *TransferClaim) []string {
	if item.Active && item.Attempts > tcagr.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while active", item.Attempts, tcagr.Limit)}
	}
	return []string{}
}

// TransferClaimValidator runs every rule of a transfer claim.
type TransferClaimValidator struct {
	Rules []TransferClaimRule
}

func (tcv *TransferClaimValidator) Validate(item *TransferClaim) []string {
	problems := []string{}
	for _, rule := range tcv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcv *TransferClaimValidator) RequireValid(item *TransferClaim) error {
	problems := tcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcv *TransferClaimValidator) ValidateAll(items []*TransferClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferClaimValidator() *TransferClaimValidator {
	return &TransferClaimValidator{
		Rules: []TransferClaimRule{
			&TransferClaimFloorValueRangeRule{Min: 3.8, Max: 4536.6},
			&TransferClaimRequiredSKURule{Message: "transfer claim needs this field"},
			&TransferClaimRequiredLabelRule{Message: "transfer claim needs a value"},
			&TransferClaimRequiredCodeRule{Message: "transfer claim needs an entry"},
			&TransferClaimCodeLengthRule{MaxLength: 32},
			&TransferClaimActiveGuardRule{Limit: 32},
		},
	}
}

// TransferClaimStore keeps transfer claims by code.
type TransferClaimStore interface {
	Find(code string) (*TransferClaim, bool)
	Save(item *TransferClaim)
	Remove(code string) bool
	List() []*TransferClaim
}

// MemoryTransferClaimStore keeps records in memory, in the order they were first saved.
type MemoryTransferClaimStore struct {
	Items map[string]*TransferClaim
	Order []string
}

var _ TransferClaimStore = (*MemoryTransferClaimStore)(nil)

func (m *MemoryTransferClaimStore) Find(code string) (*TransferClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferClaimStore) Save(item *TransferClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferClaimStore) Remove(code string) bool {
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

func (m *MemoryTransferClaimStore) List() []*TransferClaim {
	out := []*TransferClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferClaimStore() TransferClaimStore {
	return &MemoryTransferClaimStore{Items: map[string]*TransferClaim{}, Order: []string{}}
}

// CachedTransferClaimStore serves reads from a short-lived cache in front of another store.
type CachedTransferClaimStore struct {
	Inner  TransferClaimStore
	Cache  *cache.TTLCache[*TransferClaim]
	Hits   int
	Misses int
}

var _ TransferClaimStore = (*CachedTransferClaimStore)(nil)

func (c *CachedTransferClaimStore) Find(code string) (*TransferClaim, bool) {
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

func (c *CachedTransferClaimStore) Save(item *TransferClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferClaimStore) List() []*TransferClaim {
	return c.Inner.List()
}

func NewCachedTransferClaimStore(inner TransferClaimStore, ttl int, clockValue clock.Clock) TransferClaimStore {
	return &CachedTransferClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferClaimQuery selects transfer claims. Empty fields match all.
type TransferClaimQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (tcq *TransferClaimQuery) Matches(item *TransferClaim) bool {
	if tcq.Label != "" && text.Normalize(item.Label) != text.Normalize(tcq.Label) {
		return false
	}
	if item.ReorderPoint < tcq.MinReorderPoint {
		return false
	}
	if len(tcq.Statuses) > 0 && !slices.Contains(tcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcq *TransferClaimQuery) Apply(items []*TransferClaim) []*TransferClaim {
	matched := collections.Filter(items, func(candidate *TransferClaim) bool { return tcq.Matches(candidate) })
	if tcq.Limit > 0 && len(matched) > tcq.Limit {
		return collections.Take(matched, tcq.Limit)
	}
	return matched
}

func FindTransferClaims(store TransferClaimStore, query *TransferClaimQuery) []*TransferClaim {
	return query.Apply(store.List())
}

// TransferClaimFactor is one step of the transfer claim calculation.
type TransferClaimFactor interface {
	Describe() string
	Adjust(item *TransferClaim, value float64) float64
}

type TransferClaimAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ TransferClaimFactor = (*TransferClaimAttemptsOffsetAdjuster)(nil)

func (tcaoa *TransferClaimAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", tcaoa.Weight)
}

func (tcaoa *TransferClaimAttemptsOffsetAdjuster) Adjust(item *TransferClaim, value float64) float64 {
	return value + float64(item.Attempts)*tcaoa.Weight
}

type TieredTransferClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferClaimFactor = (*TieredTransferClaimAdjuster)(nil)

func (ttca *TieredTransferClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttca.Bounds))
}

func (ttca *TieredTransferClaimAdjuster) Adjust(item *TransferClaim, value float64) float64 {
	for index := range len(ttca.Bounds) {
		if value <= ttca.Bounds[index] && index < len(ttca.Rates) {
			return value * ttca.Rates[index]
		}
	}
	return value
}

type RoundingTransferClaimAdjuster struct {
	Step float64
}

var _ TransferClaimFactor = (*RoundingTransferClaimAdjuster)(nil)

func (r *RoundingTransferClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferClaimAdjuster) Adjust(item *TransferClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumTransferClaimAdjuster struct {
	Minimum float64
}

var _ TransferClaimFactor = (*MinimumTransferClaimAdjuster)(nil)

func (m *MinimumTransferClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferClaimAdjuster) Adjust(item *TransferClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelTransferClaimAdjuster struct {
	Factors map[string]float64
}

var _ TransferClaimFactor = (*LabelTransferClaimAdjuster)(nil)

func (l *LabelTransferClaimAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTransferClaimAdjuster) Adjust(item *TransferClaim, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TransferClaimEngine runs the transfer claim steps in order and keeps a trace of each.
type TransferClaimEngine struct {
	Steps   []TransferClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tce *TransferClaimEngine) Price(item *TransferClaim) float64 {
	current := item.EffectiveValue()
	tce.Trace = []string{}
	for index := range len(tce.Steps) {
		step := tce.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tce.Trace = append(tce.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tce.Floor {
		return tce.Floor
	}
	if current > tce.Ceiling {
		return tce.Ceiling
	}
	return current
}

func (tce *TransferClaimEngine) Explain() string {
	return strings.Join(tce.Trace, "\n")
}

func (tce *TransferClaimEngine) EvaluateAll(items []*TransferClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tce.Price(item)
	}
	return results
}

func DefaultTransferClaimEngine() *TransferClaimEngine {
	return &TransferClaimEngine{
		Steps: []TransferClaimFactor{
			&TransferClaimAttemptsOffsetAdjuster{Weight: 0.14},
			&TieredTransferClaimAdjuster{Bounds: []float64{1758.0, 4746.0}, Rates: []float64{1.15, 0.91}},
			&RoundingTransferClaimAdjuster{Step: 0.25},
			&MinimumTransferClaimAdjuster{Minimum: 47.9},
			&LabelTransferClaimAdjuster{Factors: map[string]float64{"south": 1.33}},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 23748.2,
	}
}

// TransferClaimReport totals of transfer claims by label.
type TransferClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcr *TransferClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcr *TransferClaimReport) Render() string {
	tableValue := table.NewTable(tcr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcr.Totals)) {
		total := tcr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcr.Totals)) {
		total := tcr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferClaimReport(title string, items []*TransferClaim, clockValue clock.Clock) *TransferClaimReport {
	groups := collections.GroupBy(items, func(entry *TransferClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferClaim) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferClaimDesk moves transfer claims through their life cycle and keeps a journal of what it did.
type TransferClaimDesk struct {
	Store     TransferClaimStore
	Validator *TransferClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferClaimEngine
}

func (tcd *TransferClaimDesk) note(message string) {
	tcd.Journal = append(tcd.Journal, fmt.Sprintf("%v %v", tcd.Clock.Now(), message))
}

func (tcd *TransferClaimDesk) Submit(code string) error {
	item, ok := tcd.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer claim %v not found", code)
	}
	if err := tcd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tcd.Store.Save(item)
	tcd.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (tcd *TransferClaimDesk) Close(code string, reason string) error {
	item, ok := tcd.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer claim %v not found", code)
	}
	if item.IsTerminal() {
		tcd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tcd.Store.Save(item)
	tcd.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (tcd *TransferClaimDesk) Evaluate(code string) (float64, error) {
	item, ok := tcd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer claim %v not found", code)
	}
	result := tcd.Engine.Price(item)
	tcd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tcd *TransferClaimDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range tcd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tcd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tcd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferClaimDesk(store TransferClaimStore, clockValue clock.Clock) *TransferClaimDesk {
	return &TransferClaimDesk{
		Store:     store,
		Validator: DefaultTransferClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferClaimEngine(),
	}
}

func MergeTransferClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// TransferClaimBudgetFit counts how many amounts fit in a budget of 85912.0, in order.
func TransferClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 85912.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTransferClaimCode puts a transfer claim code in its canonical TC- form.
func NormalizeTransferClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TC-") {
		return clean
	}
	return fmt.Sprintf("TC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TransferClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.16
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
