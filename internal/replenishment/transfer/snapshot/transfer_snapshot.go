// Package snapshot holds the transfer snapshot records of replenishment's transfer work, and the rules,
// stores, and calculations around them.
package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferSnapshotStatus where a transfer snapshot is in its life cycle.
type TransferSnapshotStatus string

const (
	TransferSnapshotStatusIdle     TransferSnapshotStatus = "idle"
	TransferSnapshotStatusWarming  TransferSnapshotStatus = "warming"
	TransferSnapshotStatusReady    TransferSnapshotStatus = "ready"
	TransferSnapshotStatusDraining TransferSnapshotStatus = "draining"
	TransferSnapshotStatusStopped  TransferSnapshotStatus = "stopped"
)

// TransferSnapshot is a transfer snapshot as the transfer team keeps it.
type TransferSnapshot struct {
	Code     string
	Title    string
	TaxCode  string
	Amount   float64
	OwnerID  string
	Quantity int
	StartsAt int
	Status   TransferSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TransferSnapshot) IsTerminal() bool {
	switch ts.Status {
	case TransferSnapshotStatusStopped:
		return true
	}
	return false
}

func (ts *TransferSnapshot) CanMoveTo(next TransferSnapshotStatus) bool {
	switch ts.Status {
	case TransferSnapshotStatusIdle:
		switch next {
		case TransferSnapshotStatusReady, TransferSnapshotStatusStopped:
			return true
		}
		return false
	case TransferSnapshotStatusWarming:
		return next == TransferSnapshotStatusStopped
	case TransferSnapshotStatusReady:
		return next == TransferSnapshotStatusDraining || next == TransferSnapshotStatusStopped
	case TransferSnapshotStatusDraining:
		switch next {
		case TransferSnapshotStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (ts *TransferSnapshot) MoveTo(next TransferSnapshotStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("transfer snapshot %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	ts.StartsAt = int(time.Now().Unix())
	return nil
}

func (ts *TransferSnapshot) Label() string {
	return fmt.Sprintf("%v / %v", ts.Code, ts.Title)
}

func (ts *TransferSnapshot) AdjustedVolume() float64 {
	return math.Round((float64(ts.StartsAt)+ts.Amount)*100) / 100
}

func (ts *TransferSnapshot) Copy() *TransferSnapshot {
	return &TransferSnapshot{
		Code:     ts.Code,
		Title:    ts.Title,
		TaxCode:  ts.TaxCode,
		Amount:   ts.Amount,
		OwnerID:  ts.OwnerID,
		Quantity: ts.Quantity,
		StartsAt: ts.StartsAt,
		Status:   ts.Status,
	}
}

func (ts *TransferSnapshot) GroupKey() string {
	return text.Normalize(ts.Title)
}

// NewTransferSnapshot starts a transfer snapshot in status idle.
func NewTransferSnapshot(code string, title string) *TransferSnapshot {
	return &TransferSnapshot{
		Code:     code,
		Title:    title,
		TaxCode:  "",
		Amount:   0.0,
		OwnerID:  "",
		Quantity: 0,
		StartsAt: 0,
		Status:   TransferSnapshotStatusIdle,
	}
}

// TransferSnapshotRule is a rule a transfer snapshot must pass. Check returns its problems, or none.
type TransferSnapshotRule interface {
	Check(item *TransferSnapshot) []string
}

type TransferSnapshotRequiredOwnerIDRule struct {
	Message string
}

var _ TransferSnapshotRule = (*TransferSnapshotRequiredOwnerIDRule)(nil)

func (tsroir *TransferSnapshotRequiredOwnerIDRule) Check(item *TransferSnapshot) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{tsroir.Message}
	}
	return []string{}
}

type TransferSnapshotAmountRangeRule struct {
	Min float64
	Max float64
}

var _ TransferSnapshotRule = (*TransferSnapshotAmountRangeRule)(nil)

func (tsarr *TransferSnapshotAmountRangeRule) Check(item *TransferSnapshot) []string {
	value := item.Amount
	if value < tsarr.Min || value > tsarr.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, tsarr.Min, tsarr.Max)}
	}
	return []string{}
}

type TransferSnapshotAllowedTitleRule struct {
	Allowed []string
}

var _ TransferSnapshotRule = (*TransferSnapshotAllowedTitleRule)(nil)

func (tsatr *TransferSnapshotAllowedTitleRule) Check(item *TransferSnapshot) []string {
	if len(tsatr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tsatr.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type TransferSnapshotTaxCodeLengthRule struct {
	MaxLength int
}

var _ TransferSnapshotRule = (*TransferSnapshotTaxCodeLengthRule)(nil)

func (tstclr *TransferSnapshotTaxCodeLengthRule) Check(item *TransferSnapshot) []string {
	size := len(item.TaxCode)
	if size > tstclr.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, tstclr.MaxLength)}
	}
	return []string{}
}

type TransferSnapshotStartsAtRangeRule struct {
	Min int
	Max int
}

var _ TransferSnapshotRule = (*TransferSnapshotStartsAtRangeRule)(nil)

func (tssarr *TransferSnapshotStartsAtRangeRule) Check(item *TransferSnapshot) []string {
	value := item.StartsAt
	if value < tssarr.Min || value > tssarr.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, tssarr.Min, tssarr.Max)}
	}
	return []string{}
}

type TransferSnapshotRequiredTaxCodeRule struct {
	Message string
}

var _ TransferSnapshotRule = (*TransferSnapshotRequiredTaxCodeRule)(nil)

func (tsrtcr *TransferSnapshotRequiredTaxCodeRule) Check(item *TransferSnapshot) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{tsrtcr.Message}
	}
	return []string{}
}

// TransferSnapshotValidator runs every rule of a transfer snapshot.
type TransferSnapshotValidator struct {
	Rules []TransferSnapshotRule
}

func (tsv *TransferSnapshotValidator) Validate(item *TransferSnapshot) []string {
	problems := []string{}
	for _, rule := range tsv.Rules {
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

func (tsv *TransferSnapshotValidator) RequireValid(item *TransferSnapshot) error {
	problems := tsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsv *TransferSnapshotValidator) ValidateAll(items []*TransferSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferSnapshotValidator() *TransferSnapshotValidator {
	return &TransferSnapshotValidator{
		Rules: []TransferSnapshotRule{
			&TransferSnapshotRequiredOwnerIDRule{Message: "transfer snapshot needs an entry"},
			&TransferSnapshotAmountRangeRule{Min: 2.9, Max: 2158.9},
			&TransferSnapshotAllowedTitleRule{Allowed: []string{}},
			&TransferSnapshotTaxCodeLengthRule{MaxLength: 120},
			&TransferSnapshotStartsAtRangeRule{Min: 16, Max: 255},
			&TransferSnapshotRequiredTaxCodeRule{Message: "transfer snapshot needs this field"},
		},
	}
}

// TransferSnapshotStore keeps transfer snapshots by code.
type TransferSnapshotStore interface {
	Find(code string) (*TransferSnapshot, bool)
	Save(item *TransferSnapshot)
	Remove(code string) bool
	List() []*TransferSnapshot
}

// MemoryTransferSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryTransferSnapshotStore struct {
	Items map[string]*TransferSnapshot
	Order []string
}

var _ TransferSnapshotStore = (*MemoryTransferSnapshotStore)(nil)

func (m *MemoryTransferSnapshotStore) Find(code string) (*TransferSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferSnapshotStore) Save(item *TransferSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferSnapshotStore) Remove(code string) bool {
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

func (m *MemoryTransferSnapshotStore) List() []*TransferSnapshot {
	out := []*TransferSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferSnapshotStore() TransferSnapshotStore {
	return &MemoryTransferSnapshotStore{Items: map[string]*TransferSnapshot{}, Order: []string{}}
}

// CachedTransferSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedTransferSnapshotStore struct {
	Inner  TransferSnapshotStore
	Cache  *cache.TTLCache[*TransferSnapshot]
	Hits   int
	Misses int
}

var _ TransferSnapshotStore = (*CachedTransferSnapshotStore)(nil)

func (c *CachedTransferSnapshotStore) Find(code string) (*TransferSnapshot, bool) {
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

func (c *CachedTransferSnapshotStore) Save(item *TransferSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferSnapshotStore) List() []*TransferSnapshot {
	return c.Inner.List()
}

func NewCachedTransferSnapshotStore(inner TransferSnapshotStore, ttl int, clockValue clock.Clock) TransferSnapshotStore {
	return &CachedTransferSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferSnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferSnapshotQuery selects transfer snapshots. Empty fields match all.
type TransferSnapshotQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (tsq *TransferSnapshotQuery) Matches(item *TransferSnapshot) bool {
	if tsq.Title != "" && text.Normalize(item.Title) != text.Normalize(tsq.Title) {
		return false
	}
	if item.Quantity < tsq.MinQuantity {
		return false
	}
	if len(tsq.Statuses) > 0 && !slices.Contains(tsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsq *TransferSnapshotQuery) Apply(items []*TransferSnapshot) []*TransferSnapshot {
	matched := collections.Filter(items, func(candidate *TransferSnapshot) bool { return tsq.Matches(candidate) })
	if tsq.Limit > 0 && len(matched) > tsq.Limit {
		return collections.Take(matched, tsq.Limit)
	}
	return matched
}

func FindTransferSnapshots(store TransferSnapshotStore, query *TransferSnapshotQuery) []*TransferSnapshot {
	return query.Apply(store.List())
}

// TransferSnapshotStep is one step of the transfer snapshot calculation.
type TransferSnapshotStep interface {
	Describe() string
	Adjust(item *TransferSnapshot, value float64) float64
}

type TransferSnapshotAmountOffsetAdjuster struct {
	Weight float64
}

var _ TransferSnapshotStep = (*TransferSnapshotAmountOffsetAdjuster)(nil)

func (tsaoa *TransferSnapshotAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", tsaoa.Weight)
}

func (tsaoa *TransferSnapshotAmountOffsetAdjuster) Adjust(item *TransferSnapshot, value float64) float64 {
	return value + item.Amount*tsaoa.Weight
}

type MinimumTransferSnapshotAdjuster struct {
	Minimum float64
}

var _ TransferSnapshotStep = (*MinimumTransferSnapshotAdjuster)(nil)

func (m *MinimumTransferSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferSnapshotAdjuster) Adjust(item *TransferSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTransferSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferSnapshotStep = (*FlaggedTransferSnapshotAdjuster)(nil)

func (f *FlaggedTransferSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferSnapshotAdjuster) Adjust(item *TransferSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredTransferSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferSnapshotStep = (*TieredTransferSnapshotAdjuster)(nil)

func (ttsa *TieredTransferSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttsa.Bounds))
}

func (ttsa *TieredTransferSnapshotAdjuster) Adjust(item *TransferSnapshot, value float64) float64 {
	for index := range len(ttsa.Bounds) {
		if value <= ttsa.Bounds[index] && index < len(ttsa.Rates) {
			return value * ttsa.Rates[index]
		}
	}
	return value
}

type PercentTransferSnapshotAdjuster struct {
	Percent float64
}

var _ TransferSnapshotStep = (*PercentTransferSnapshotAdjuster)(nil)

func (p *PercentTransferSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferSnapshotAdjuster) Adjust(item *TransferSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TitleTransferSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ TransferSnapshotStep = (*TitleTransferSnapshotAdjuster)(nil)

func (ttsa *TitleTransferSnapshotAdjuster) Describe() string {
	return "by title"
}

func (ttsa *TitleTransferSnapshotAdjuster) Adjust(item *TransferSnapshot, value float64) float64 {
	factor, ok := ttsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TransferSnapshotEngine runs the transfer snapshot steps in order and keeps a trace of each.
type TransferSnapshotEngine struct {
	Steps   []TransferSnapshotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tse *TransferSnapshotEngine) Price(item *TransferSnapshot) float64 {
	current := item.AdjustedVolume()
	tse.Trace = []string{}
	for index := range len(tse.Steps) {
		step := tse.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tse.Trace = append(tse.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tse.Floor {
		return tse.Floor
	}
	if current > tse.Ceiling {
		return tse.Ceiling
	}
	return current
}

func (tse *TransferSnapshotEngine) Explain() string {
	return strings.Join(tse.Trace, "\n")
}

func (tse *TransferSnapshotEngine) EvaluateAll(items []*TransferSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tse.Price(item)
	}
	return results
}

func DefaultTransferSnapshotEngine(flagsValue *flags.Registry) *TransferSnapshotEngine {
	return &TransferSnapshotEngine{
		Steps: []TransferSnapshotStep{
			&TransferSnapshotAmountOffsetAdjuster{Weight: 1.39},
			&MinimumTransferSnapshotAdjuster{Minimum: 36.1},
			&FlaggedTransferSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "transfer-snapshot-pending",
				Percent: -5.5,
			},
			&TieredTransferSnapshotAdjuster{
				Bounds: []float64{1182.0, 5419.0, 9400.0},
				Rates:  []float64{1.16, 0.82, 1.19},
			},
			&PercentTransferSnapshotAdjuster{Percent: -23.1},
			&TitleTransferSnapshotAdjuster{
				Factors: map[string]float64{"central": 0.78, "east": 1.24, "north": 1.14},
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 75979.0,
	}
}

// TransferSnapshotView how screens and exports show a transfer snapshot.
type TransferSnapshotView struct {
	CodeText     string
	TitleText    string
	TaxCode      string
	Amount       string
	OwnerID      string
	QuantityText string
	StartsAt     string
	StatusLabel  string
}

func ToTransferSnapshotView(item *TransferSnapshot) *TransferSnapshotView {
	return &TransferSnapshotView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		TaxCode:      item.TaxCode,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		OwnerID:      item.OwnerID,
		QuantityText: strconv.Itoa(item.Quantity),
		StartsAt:     strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTransferSnapshotViews(items []*TransferSnapshot) []*TransferSnapshotView {
	views := []*TransferSnapshotView{}
	for _, item := range items {
		views = append(views, ToTransferSnapshotView(item))
	}
	return views
}

func SumTransferSnapshotView(view *TransferSnapshotView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedAmount + float64(parsedQuantity) + float64(parsedStartsAt), nil
}

// TransferSnapshotReport totals of transfer snapshots by title.
type TransferSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tsr *TransferSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tsr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tsr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tsr *TransferSnapshotReport) Render() string {
	tableValue := table.NewTable(tsr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tsr.Totals)) {
		total := tsr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tsr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferSnapshotReport(title string, items []*TransferSnapshot, clockValue clock.Clock) *TransferSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &TransferSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TransferSnapshotWorkflow moves transfer snapshots through their life cycle and keeps a journal of what it
// did.
type TransferSnapshotWorkflow struct {
	Store     TransferSnapshotStore
	Validator *TransferSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferSnapshotEngine
}

func (tsw *TransferSnapshotWorkflow) note(message string) {
	tsw.Journal = append(tsw.Journal, fmt.Sprintf("%v %v", tsw.Clock.Now(), message))
}

func (tsw *TransferSnapshotWorkflow) Submit(code string) error {
	item, ok := tsw.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer snapshot %v not found", code)
	}
	if err := tsw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferSnapshotStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tsw.Store.Save(item)
	tsw.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tsw *TransferSnapshotWorkflow) Complete(code string, reason string) error {
	item, ok := tsw.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer snapshot %v not found", code)
	}
	if item.IsTerminal() {
		tsw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferSnapshotStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tsw.Store.Save(item)
	tsw.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tsw *TransferSnapshotWorkflow) Score(code string) (float64, error) {
	item, ok := tsw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer snapshot %v not found", code)
	}
	result := tsw.Engine.Price(item)
	tsw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tsw *TransferSnapshotWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range tsw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := tsw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tsw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferSnapshotWorkflow(store TransferSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferSnapshotWorkflow {
	return &TransferSnapshotWorkflow{
		Store:     store,
		Validator: DefaultTransferSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferSnapshotEngine(flagsValue),
	}
}

// NormalizeTransferSnapshotCode puts a transfer snapshot code in its canonical TS- form.
func NormalizeTransferSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TS-") {
		return clean
	}
	return fmt.Sprintf("TS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TransferSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.61
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
