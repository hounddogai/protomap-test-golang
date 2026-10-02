package forecast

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

// TieredFeeLedgerStatus where a tiered fee ledger is in its life cycle.
type TieredFeeLedgerStatus string

const (
	TieredFeeLedgerStatusDraft     TieredFeeLedgerStatus = "draft"
	TieredFeeLedgerStatusPending   TieredFeeLedgerStatus = "pending"
	TieredFeeLedgerStatusActive    TieredFeeLedgerStatus = "active"
	TieredFeeLedgerStatusSuspended TieredFeeLedgerStatus = "suspended"
	TieredFeeLedgerStatusClosed    TieredFeeLedgerStatus = "closed"
)

// TieredFeeLedger is a tiered fee ledger. Its code is unique within a tenant.
type TieredFeeLedger struct {
	Code       string
	Title      string
	WindowDays int
	Score      float64
	FloorValue float64
	CreatedAt  int
	Budget     float64
	Status     TieredFeeLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tfl *TieredFeeLedger) IsTerminal() bool {
	switch tfl.Status {
	case TieredFeeLedgerStatusClosed:
		return true
	}
	return false
}

func (tfl *TieredFeeLedger) CanMoveTo(next TieredFeeLedgerStatus) bool {
	switch tfl.Status {
	case TieredFeeLedgerStatusDraft:
		switch next {
		case TieredFeeLedgerStatusPending, TieredFeeLedgerStatusActive:
			return true
		}
		return false
	case TieredFeeLedgerStatusPending:
		switch next {
		case TieredFeeLedgerStatusClosed:
			return true
		}
		return false
	case TieredFeeLedgerStatusActive:
		return next == TieredFeeLedgerStatusSuspended || next == TieredFeeLedgerStatusClosed
	case TieredFeeLedgerStatusSuspended:
		return next == TieredFeeLedgerStatusClosed
	}
	return false
}

func (tfl *TieredFeeLedger) MoveTo(next TieredFeeLedgerStatus) error {
	if !tfl.CanMoveTo(next) {
		return fmt.Errorf("tiered fee ledger %v cannot move from %v to %v", tfl.Code, tfl.Status, next)
	}
	tfl.Status = next
	tfl.CreatedAt = int(time.Now().Unix())
	return nil
}

func (tfl *TieredFeeLedger) Label() string {
	return fmt.Sprintf("%v %v", "tiered fee ledger", tfl.Code)
}

func (tfl *TieredFeeLedger) ProjectedValue() float64 {
	return math.Round((tfl.Score-tfl.FloorValue)*100) / 100
}

func (tfl *TieredFeeLedger) Copy() *TieredFeeLedger {
	return &TieredFeeLedger{
		Code:       tfl.Code,
		Title:      tfl.Title,
		WindowDays: tfl.WindowDays,
		Score:      tfl.Score,
		FloorValue: tfl.FloorValue,
		CreatedAt:  tfl.CreatedAt,
		Budget:     tfl.Budget,
		Status:     tfl.Status,
	}
}

func (tfl *TieredFeeLedger) GroupKey() string {
	return text.Normalize(tfl.Title)
}

// NewTieredFeeLedger starts a tiered fee ledger in status draft.
func NewTieredFeeLedger(code string, title string) *TieredFeeLedger {
	return &TieredFeeLedger{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Score:      0.0,
		FloorValue: 0.0,
		CreatedAt:  0,
		Budget:     0.0,
		Status:     TieredFeeLedgerStatusDraft,
	}
}

// TieredFeeLedgerRule is a rule a tiered fee ledger must pass. Check returns its problems, or none.
type TieredFeeLedgerRule interface {
	Check(item *TieredFeeLedger) []string
}

type TieredFeeLedgerAllowedCodeRule struct {
	Allowed []string
}

var _ TieredFeeLedgerRule = (*TieredFeeLedgerAllowedCodeRule)(nil)

func (tflacr *TieredFeeLedgerAllowedCodeRule) Check(item *TieredFeeLedger) []string {
	if len(tflacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tflacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type TieredFeeLedgerCodePrefixRule struct {
	Prefix string
}

var _ TieredFeeLedgerRule = (*TieredFeeLedgerCodePrefixRule)(nil)

func (tflcpr *TieredFeeLedgerCodePrefixRule) Check(item *TieredFeeLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tflcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tflcpr.Prefix)}
	}
	return []string{}
}

type TieredFeeLedgerRequiredCodeRule struct {
	Message string
}

var _ TieredFeeLedgerRule = (*TieredFeeLedgerRequiredCodeRule)(nil)

func (tflrcr *TieredFeeLedgerRequiredCodeRule) Check(item *TieredFeeLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tflrcr.Message}
	}
	return []string{}
}

// TieredFeeLedgerValidator runs every rule of a tiered fee ledger.
type TieredFeeLedgerValidator struct {
	Rules []TieredFeeLedgerRule
}

func (tflv *TieredFeeLedgerValidator) Validate(item *TieredFeeLedger) []string {
	problems := []string{}
	for _, rule := range tflv.Rules {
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

func (tflv *TieredFeeLedgerValidator) RequireValid(item *TieredFeeLedger) error {
	problems := tflv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tflv *TieredFeeLedgerValidator) ValidateAll(items []*TieredFeeLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tflv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredFeeLedgerValidator() *TieredFeeLedgerValidator {
	return &TieredFeeLedgerValidator{
		Rules: []TieredFeeLedgerRule{
			&TieredFeeLedgerAllowedCodeRule{Allowed: []string{}},
			&TieredFeeLedgerCodePrefixRule{Prefix: "REF"},
			&TieredFeeLedgerRequiredCodeRule{Message: "tiered fee ledger needs a value"},
		},
	}
}

// TieredFeeLedgerStore keeps tiered fee ledgers by code.
type TieredFeeLedgerStore interface {
	Find(code string) (*TieredFeeLedger, bool)
	Save(item *TieredFeeLedger)
	Remove(code string) bool
	List() []*TieredFeeLedger
}

// MemoryTieredFeeLedgerStore keeps records in memory, in the order they were first saved.
type MemoryTieredFeeLedgerStore struct {
	Items map[string]*TieredFeeLedger
	Order []string
}

var _ TieredFeeLedgerStore = (*MemoryTieredFeeLedgerStore)(nil)

func (m *MemoryTieredFeeLedgerStore) Find(code string) (*TieredFeeLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredFeeLedgerStore) Save(item *TieredFeeLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredFeeLedgerStore) Remove(code string) bool {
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

func (m *MemoryTieredFeeLedgerStore) List() []*TieredFeeLedger {
	out := []*TieredFeeLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredFeeLedgerStore() TieredFeeLedgerStore {
	return &MemoryTieredFeeLedgerStore{Items: map[string]*TieredFeeLedger{}, Order: []string{}}
}

// CachedTieredFeeLedgerStore serves reads from a short-lived cache in front of another store.
type CachedTieredFeeLedgerStore struct {
	Inner  TieredFeeLedgerStore
	Cache  *cache.TTLCache[*TieredFeeLedger]
	Hits   int
	Misses int
}

var _ TieredFeeLedgerStore = (*CachedTieredFeeLedgerStore)(nil)

func (c *CachedTieredFeeLedgerStore) Find(code string) (*TieredFeeLedger, bool) {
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

func (c *CachedTieredFeeLedgerStore) Save(item *TieredFeeLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredFeeLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredFeeLedgerStore) List() []*TieredFeeLedger {
	return c.Inner.List()
}

func NewCachedTieredFeeLedgerStore(inner TieredFeeLedgerStore, ttl int, clockValue clock.Clock) TieredFeeLedgerStore {
	return &CachedTieredFeeLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredFeeLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredFeeLedgerQuery selects tiered fee ledgers. Empty fields match all.
type TieredFeeLedgerQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (tflq *TieredFeeLedgerQuery) Matches(item *TieredFeeLedger) bool {
	if tflq.Title != "" && text.Normalize(item.Title) != text.Normalize(tflq.Title) {
		return false
	}
	if item.FloorValue < tflq.MinFloorValue {
		return false
	}
	if len(tflq.Statuses) > 0 && !slices.Contains(tflq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tflq *TieredFeeLedgerQuery) Apply(items []*TieredFeeLedger) []*TieredFeeLedger {
	matched := collections.Filter(items, func(candidate *TieredFeeLedger) bool { return tflq.Matches(candidate) })
	if tflq.Limit > 0 && len(matched) > tflq.Limit {
		return collections.Take(matched, tflq.Limit)
	}
	return matched
}

func FindTieredFeeLedgers(store TieredFeeLedgerStore, query *TieredFeeLedgerQuery) []*TieredFeeLedger {
	return query.Apply(store.List())
}

// TieredFeeLedgerFactor is one step of the tiered fee ledger calculation.
type TieredFeeLedgerFactor interface {
	Describe() string
	Adjust(item *TieredFeeLedger, value float64) float64
}

type TieredTieredFeeLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredFeeLedgerFactor = (*TieredTieredFeeLedgerAdjuster)(nil)

func (ttfla *TieredTieredFeeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttfla.Bounds))
}

func (ttfla *TieredTieredFeeLedgerAdjuster) Adjust(item *TieredFeeLedger, value float64) float64 {
	for index := range len(ttfla.Bounds) {
		if value <= ttfla.Bounds[index] && index < len(ttfla.Rates) {
			return value * ttfla.Rates[index]
		}
	}
	return value
}

type TieredFeeLedgerWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ TieredFeeLedgerFactor = (*TieredFeeLedgerWindowDaysOffsetAdjuster)(nil)

func (tflwdoa *TieredFeeLedgerWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", tflwdoa.Weight)
}

func (tflwdoa *TieredFeeLedgerWindowDaysOffsetAdjuster) Adjust(item *TieredFeeLedger, value float64) float64 {
	return value + float64(item.WindowDays)*tflwdoa.Weight
}

type RoundingTieredFeeLedgerAdjuster struct {
	Step float64
}

var _ TieredFeeLedgerFactor = (*RoundingTieredFeeLedgerAdjuster)(nil)

func (r *RoundingTieredFeeLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredFeeLedgerAdjuster) Adjust(item *TieredFeeLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TieredFeeLedgerEngine runs the tiered fee ledger steps in order and keeps a trace of each.
type TieredFeeLedgerEngine struct {
	Steps   []TieredFeeLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tfle *TieredFeeLedgerEngine) Run(item *TieredFeeLedger) float64 {
	current := item.ProjectedValue()
	tfle.Trace = []string{}
	for index := range len(tfle.Steps) {
		step := tfle.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tfle.Trace = append(tfle.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tfle.Floor {
		return tfle.Floor
	}
	if current > tfle.Ceiling {
		return tfle.Ceiling
	}
	return current
}

func (tfle *TieredFeeLedgerEngine) Explain() string {
	return strings.Join(tfle.Trace, "\n")
}

func (tfle *TieredFeeLedgerEngine) EvaluateAll(items []*TieredFeeLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tfle.Run(item)
	}
	return results
}

func DefaultTieredFeeLedgerEngine() *TieredFeeLedgerEngine {
	return &TieredFeeLedgerEngine{
		Steps: []TieredFeeLedgerFactor{
			&TieredTieredFeeLedgerAdjuster{Bounds: []float64{2804.0, 8335.0}, Rates: []float64{1.05, 0.86}},
			&TieredFeeLedgerWindowDaysOffsetAdjuster{Weight: 1.55},
			&RoundingTieredFeeLedgerAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 25244.5,
	}
}

// TieredFeeLedgerView how screens and exports show a tiered fee ledger.
type TieredFeeLedgerView struct {
	Code        string
	Title       string
	WindowDays  string
	ScoreText   string
	FloorValue  string
	CreatedAt   string
	Budget      string
	StatusLabel string
}

func ToTieredFeeLedgerView(item *TieredFeeLedger) *TieredFeeLedgerView {
	return &TieredFeeLedgerView{
		Code:        item.Code,
		Title:       item.Title,
		WindowDays:  strconv.Itoa(item.WindowDays),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredFeeLedgerViews(items []*TieredFeeLedger) []*TieredFeeLedgerView {
	views := []*TieredFeeLedgerView{}
	for _, item := range items {
		views = append(views, ToTieredFeeLedgerView(item))
	}
	return views
}

func SumTieredFeeLedgerView(view *TieredFeeLedgerView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedWindowDays) + parsedScore + parsedFloorValue, nil
}

// TieredFeeLedgerReport totals of tiered fee ledgers by title.
type TieredFeeLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tflr *TieredFeeLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tflr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tflr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tflr *TieredFeeLedgerReport) Render() string {
	tableValue := table.NewTable(tflr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tflr.Totals)) {
		total := tflr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tflr.Totals)) {
		total := tflr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tflr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredFeeLedgerReport(title string, items []*TieredFeeLedger, clockValue clock.Clock) *TieredFeeLedgerReport {
	groups := collections.GroupBy(items, func(entry *TieredFeeLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredFeeLedger) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredFeeLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyTieredFeeLedger names the band a tiered fee ledger score falls in.
func ClassifyTieredFeeLedger(score float64) string {
	if score < 49.9 {
		return "watch"
	}
	if score < 52.0 {
		return "high"
	}
	if score < 75.7 {
		return "medium"
	}
	return "elevated"
}

func MergeTieredFeeLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
