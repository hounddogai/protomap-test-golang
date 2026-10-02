package digest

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

// TieredDelistingCycleStatus where a tiered delisting cycle is in its life cycle.
type TieredDelistingCycleStatus string

const (
	TieredDelistingCycleStatusRequested TieredDelistingCycleStatus = "requested"
	TieredDelistingCycleStatusGranted   TieredDelistingCycleStatus = "granted"
	TieredDelistingCycleStatusRevoked   TieredDelistingCycleStatus = "revoked"
	TieredDelistingCycleStatusExpired   TieredDelistingCycleStatus = "expired"
)

// TieredDelistingCycle is one tiered delisting cycle, with what the planners need to act on it.
type TieredDelistingCycle struct {
	Code            string
	Name            string
	Maximum         float64
	Source          string
	DurationMinutes int
	Rate            float64
	Discount        float64
	DiscountRate    float64
	Sequence        int
	Label           string
	Cost            float64
	Status          TieredDelistingCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tdc *TieredDelistingCycle) IsTerminal() bool {
	switch tdc.Status {
	case TieredDelistingCycleStatusExpired:
		return true
	}
	return false
}

func (tdc *TieredDelistingCycle) CanMoveTo(next TieredDelistingCycleStatus) bool {
	switch tdc.Status {
	case TieredDelistingCycleStatusRequested:
		return next == TieredDelistingCycleStatusRevoked || next == TieredDelistingCycleStatusExpired
	case TieredDelistingCycleStatusGranted:
		return next == TieredDelistingCycleStatusExpired
	case TieredDelistingCycleStatusRevoked:
		switch next {
		case TieredDelistingCycleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tdc *TieredDelistingCycle) MoveTo(next TieredDelistingCycleStatus) error {
	if !tdc.CanMoveTo(next) {
		return fmt.Errorf("tiered delisting cycle %v cannot move from %v to %v", tdc.Code, tdc.Status, next)
	}
	tdc.Status = next
	return nil
}

func (tdc *TieredDelistingCycle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", tdc.Code, tdc.Name)
}

func (tdc *TieredDelistingCycle) WeightedVolume() float64 {
	return math.Round(float64(tdc.DurationMinutes)*tdc.DiscountRate*100) / 100
}

func (tdc *TieredDelistingCycle) Copy() *TieredDelistingCycle {
	return &TieredDelistingCycle{
		Code:            tdc.Code,
		Name:            tdc.Name,
		Maximum:         tdc.Maximum,
		Source:          tdc.Source,
		DurationMinutes: tdc.DurationMinutes,
		Rate:            tdc.Rate,
		Discount:        tdc.Discount,
		DiscountRate:    tdc.DiscountRate,
		Sequence:        tdc.Sequence,
		Label:           tdc.Label,
		Cost:            tdc.Cost,
		Status:          tdc.Status,
	}
}

func (tdc *TieredDelistingCycle) GroupKey() string {
	return text.Normalize(tdc.Source)
}

// NewTieredDelistingCycle starts a tiered delisting cycle in status requested.
func NewTieredDelistingCycle(code string, name string) *TieredDelistingCycle {
	return &TieredDelistingCycle{
		Code:            code,
		Name:            name,
		Maximum:         0.0,
		Source:          "",
		DurationMinutes: 0,
		Rate:            0.0,
		Discount:        0.0,
		DiscountRate:    0.0,
		Sequence:        0,
		Label:           "",
		Cost:            0.0,
		Status:          TieredDelistingCycleStatusRequested,
	}
}

// TieredDelistingCycleRule is a rule a tiered delisting cycle must pass. Check returns its problems, or none.
type TieredDelistingCycleRule interface {
	Check(item *TieredDelistingCycle) []string
}

type TieredDelistingCycleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ TieredDelistingCycleRule = (*TieredDelistingCycleDiscountRangeRule)(nil)

func (tdcdrr *TieredDelistingCycleDiscountRangeRule) Check(item *TieredDelistingCycle) []string {
	value := item.Discount
	problems := []string{}
	if value < tdcdrr.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, tdcdrr.Min))
	}
	if value > tdcdrr.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, tdcdrr.Max))
	}
	return problems
}

type TieredDelistingCycleNameLengthRule struct {
	MaxLength int
}

var _ TieredDelistingCycleRule = (*TieredDelistingCycleNameLengthRule)(nil)

func (tdcnlr *TieredDelistingCycleNameLengthRule) Check(item *TieredDelistingCycle) []string {
	size := len(item.Name)
	if size > tdcnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tdcnlr.MaxLength)}
	}
	return []string{}
}

type TieredDelistingCycleMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ TieredDelistingCycleRule = (*TieredDelistingCycleMaximumRangeRule)(nil)

func (tdcmrr *TieredDelistingCycleMaximumRangeRule) Check(item *TieredDelistingCycle) []string {
	value := item.Maximum
	problems := []string{}
	if value < tdcmrr.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, tdcmrr.Min))
	}
	if value > tdcmrr.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, tdcmrr.Max))
	}
	return problems
}

type TieredDelistingCycleRequiredNameRule struct {
	Message string
}

var _ TieredDelistingCycleRule = (*TieredDelistingCycleRequiredNameRule)(nil)

func (tdcrnr *TieredDelistingCycleRequiredNameRule) Check(item *TieredDelistingCycle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tdcrnr.Message}
	}
	return []string{}
}

type TieredDelistingCycleLabelLengthRule struct {
	MaxLength int
}

var _ TieredDelistingCycleRule = (*TieredDelistingCycleLabelLengthRule)(nil)

func (tdcllr *TieredDelistingCycleLabelLengthRule) Check(item *TieredDelistingCycle) []string {
	size := len(item.Label)
	if size > tdcllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tdcllr.MaxLength)}
	}
	return []string{}
}

type TieredDelistingCycleRequiredLabelRule struct {
	Message string
}

var _ TieredDelistingCycleRule = (*TieredDelistingCycleRequiredLabelRule)(nil)

func (tdcrlr *TieredDelistingCycleRequiredLabelRule) Check(item *TieredDelistingCycle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{tdcrlr.Message}
	}
	return []string{}
}

// TieredDelistingCycleValidator runs every rule of a tiered delisting cycle.
type TieredDelistingCycleValidator struct {
	Rules []TieredDelistingCycleRule
}

func (tdcv *TieredDelistingCycleValidator) Validate(item *TieredDelistingCycle) []string {
	problems := []string{}
	for _, rule := range tdcv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tdcv *TieredDelistingCycleValidator) RequireValid(item *TieredDelistingCycle) error {
	problems := tdcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tdcv *TieredDelistingCycleValidator) ValidateAll(items []*TieredDelistingCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tdcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredDelistingCycleValidator() *TieredDelistingCycleValidator {
	return &TieredDelistingCycleValidator{
		Rules: []TieredDelistingCycleRule{
			&TieredDelistingCycleDiscountRangeRule{Min: 2.1, Max: 2349.9},
			&TieredDelistingCycleNameLengthRule{MaxLength: 255},
			&TieredDelistingCycleMaximumRangeRule{Min: 8.6, Max: 2596.6},
			&TieredDelistingCycleRequiredNameRule{Message: "tiered delisting cycle needs an entry"},
			&TieredDelistingCycleLabelLengthRule{MaxLength: 16},
			&TieredDelistingCycleRequiredLabelRule{Message: "tiered delisting cycle needs an entry"},
		},
	}
}

// TieredDelistingCycleStore keeps tiered delisting cycles by code.
type TieredDelistingCycleStore interface {
	Find(code string) (*TieredDelistingCycle, bool)
	Save(item *TieredDelistingCycle)
	Remove(code string) bool
	List() []*TieredDelistingCycle
}

// MemoryTieredDelistingCycleStore keeps records in memory, in the order they were first saved.
type MemoryTieredDelistingCycleStore struct {
	Items map[string]*TieredDelistingCycle
	Order []string
}

var _ TieredDelistingCycleStore = (*MemoryTieredDelistingCycleStore)(nil)

func (m *MemoryTieredDelistingCycleStore) Find(code string) (*TieredDelistingCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredDelistingCycleStore) Save(item *TieredDelistingCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredDelistingCycleStore) Remove(code string) bool {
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

func (m *MemoryTieredDelistingCycleStore) List() []*TieredDelistingCycle {
	out := []*TieredDelistingCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredDelistingCycleStore() TieredDelistingCycleStore {
	return &MemoryTieredDelistingCycleStore{Items: map[string]*TieredDelistingCycle{}, Order: []string{}}
}

// CachedTieredDelistingCycleStore serves reads from a short-lived cache in front of another store.
type CachedTieredDelistingCycleStore struct {
	Inner  TieredDelistingCycleStore
	Cache  *cache.TTLCache[*TieredDelistingCycle]
	Hits   int
	Misses int
}

var _ TieredDelistingCycleStore = (*CachedTieredDelistingCycleStore)(nil)

func (c *CachedTieredDelistingCycleStore) Find(code string) (*TieredDelistingCycle, bool) {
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

func (c *CachedTieredDelistingCycleStore) Save(item *TieredDelistingCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredDelistingCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredDelistingCycleStore) List() []*TieredDelistingCycle {
	return c.Inner.List()
}

func NewCachedTieredDelistingCycleStore(inner TieredDelistingCycleStore, ttl int, clockValue clock.Clock) TieredDelistingCycleStore {
	return &CachedTieredDelistingCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredDelistingCycle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredDelistingCycleQuery selects tiered delisting cycles. Empty fields match all.
type TieredDelistingCycleQuery struct {
	Source          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (tdcq *TieredDelistingCycleQuery) Matches(item *TieredDelistingCycle) bool {
	if tdcq.Source != "" && text.Normalize(item.Source) != text.Normalize(tdcq.Source) {
		return false
	}
	if item.DiscountRate < tdcq.MinDiscountRate {
		return false
	}
	if len(tdcq.Statuses) > 0 && !slices.Contains(tdcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tdcq *TieredDelistingCycleQuery) Apply(items []*TieredDelistingCycle) []*TieredDelistingCycle {
	matched := collections.Filter(items, func(candidate *TieredDelistingCycle) bool { return tdcq.Matches(candidate) })
	if tdcq.Limit > 0 && len(matched) > tdcq.Limit {
		return collections.Take(matched, tdcq.Limit)
	}
	return matched
}

func FindTieredDelistingCycles(store TieredDelistingCycleStore, query *TieredDelistingCycleQuery) []*TieredDelistingCycle {
	return query.Apply(store.List())
}

// TieredDelistingCycleModifier is one step of the tiered delisting cycle calculation.
type TieredDelistingCycleModifier interface {
	Describe() string
	Adjust(item *TieredDelistingCycle, value float64) float64
}

type RoundingTieredDelistingCycleAdjuster struct {
	Step float64
}

var _ TieredDelistingCycleModifier = (*RoundingTieredDelistingCycleAdjuster)(nil)

func (r *RoundingTieredDelistingCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredDelistingCycleAdjuster) Adjust(item *TieredDelistingCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredDelistingCycleCostOffsetAdjuster struct {
	Weight float64
}

var _ TieredDelistingCycleModifier = (*TieredDelistingCycleCostOffsetAdjuster)(nil)

func (tdccoa *TieredDelistingCycleCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", tdccoa.Weight)
}

func (tdccoa *TieredDelistingCycleCostOffsetAdjuster) Adjust(item *TieredDelistingCycle, value float64) float64 {
	return value + item.Cost*tdccoa.Weight
}

type MinimumTieredDelistingCycleAdjuster struct {
	Minimum float64
}

var _ TieredDelistingCycleModifier = (*MinimumTieredDelistingCycleAdjuster)(nil)

func (m *MinimumTieredDelistingCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredDelistingCycleAdjuster) Adjust(item *TieredDelistingCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapTieredDelistingCycleAdjuster struct {
	Cap float64
}

var _ TieredDelistingCycleModifier = (*CapTieredDelistingCycleAdjuster)(nil)

func (c *CapTieredDelistingCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredDelistingCycleAdjuster) Adjust(item *TieredDelistingCycle, value float64) float64 {
	return min(value, c.Cap)
}

type SourceTieredDelistingCycleAdjuster struct {
	Factors map[string]float64
}

var _ TieredDelistingCycleModifier = (*SourceTieredDelistingCycleAdjuster)(nil)

func (s *SourceTieredDelistingCycleAdjuster) Describe() string {
	return "by source"
}

func (s *SourceTieredDelistingCycleAdjuster) Adjust(item *TieredDelistingCycle, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredTieredDelistingCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredDelistingCycleModifier = (*TieredTieredDelistingCycleAdjuster)(nil)

func (ttdca *TieredTieredDelistingCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttdca.Bounds))
}

func (ttdca *TieredTieredDelistingCycleAdjuster) Adjust(item *TieredDelistingCycle, value float64) float64 {
	for index := range len(ttdca.Bounds) {
		if value <= ttdca.Bounds[index] && index < len(ttdca.Rates) {
			return value * ttdca.Rates[index]
		}
	}
	return value
}

// TieredDelistingCycleEngine runs the tiered delisting cycle steps in order and keeps a trace of each.
type TieredDelistingCycleEngine struct {
	Steps   []TieredDelistingCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tdce *TieredDelistingCycleEngine) Compute(item *TieredDelistingCycle) float64 {
	current := item.WeightedVolume()
	tdce.Trace = []string{}
	for _, step := range tdce.Steps {
		next := step.Adjust(item, current)
		tdce.Trace = append(tdce.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tdce.Floor, tdce.Ceiling)
}

func (tdce *TieredDelistingCycleEngine) Explain() string {
	return strings.Join(tdce.Trace, "\n")
}

func (tdce *TieredDelistingCycleEngine) EvaluateAll(items []*TieredDelistingCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tdce.Compute(item)
	}
	return results
}

func DefaultTieredDelistingCycleEngine() *TieredDelistingCycleEngine {
	return &TieredDelistingCycleEngine{
		Steps: []TieredDelistingCycleModifier{
			&RoundingTieredDelistingCycleAdjuster{Step: 0.1},
			&TieredDelistingCycleCostOffsetAdjuster{Weight: 1.15},
			&MinimumTieredDelistingCycleAdjuster{Minimum: 21.3},
			&CapTieredDelistingCycleAdjuster{Cap: 31138.0},
			&SourceTieredDelistingCycleAdjuster{Factors: map[string]float64{"retail": 1.12, "central": 0.7}},
			&TieredTieredDelistingCycleAdjuster{
				Bounds: []float64{383.0, 5802.0, 6410.0, 9181.0},
				Rates:  []float64{1.02, 0.93, 0.93, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 10525.3,
	}
}

// TieredDelistingCycleView how screens and exports show a tiered delisting cycle.
type TieredDelistingCycleView struct {
	Code            string
	Name            string
	Maximum         string
	SourceText      string
	DurationMinutes string
	RateText        string
	Discount        string
	DiscountRate    string
	Sequence        string
	Label           string
	Cost            string
	StatusLabel     string
}

func ToTieredDelistingCycleView(item *TieredDelistingCycle) *TieredDelistingCycleView {
	return &TieredDelistingCycleView{
		Code:            text.Truncate(item.Code, 120),
		Name:            text.Truncate(item.Name, 40),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		SourceText:      item.Source,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		RateText:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		DiscountRate:    strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Sequence:        strconv.Itoa(item.Sequence),
		Label:           text.Truncate(item.Label, 120),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredDelistingCycleViews(items []*TieredDelistingCycle) []*TieredDelistingCycleView {
	views := []*TieredDelistingCycleView{}
	for _, item := range items {
		views = append(views, ToTieredDelistingCycleView(item))
	}
	return views
}

func SumTieredDelistingCycleView(view *TieredDelistingCycleView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedMaximum + float64(parsedDurationMinutes) + parsedRate, nil
}

// TieredDelistingCycleReport totals of tiered delisting cycles by source.
type TieredDelistingCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tdcr *TieredDelistingCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tdcr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tdcr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tdcr *TieredDelistingCycleReport) Render() string {
	tableValue := table.NewTable(tdcr.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tdcr.Totals)) {
		total := tdcr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tdcr.Totals)) {
		total := tdcr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tdcr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredDelistingCycleReport(title string, items []*TieredDelistingCycle, clockValue clock.Clock) *TieredDelistingCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &TieredDelistingCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredDelistingCycleDesk moves tiered delisting cycles through their life cycle and keeps a journal of what
// it did.
type TieredDelistingCycleDesk struct {
	Store     TieredDelistingCycleStore
	Validator *TieredDelistingCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredDelistingCycleEngine
}

func (tdcd *TieredDelistingCycleDesk) note(message string) {
	tdcd.Journal = append(tdcd.Journal, fmt.Sprintf("%v %v", tdcd.Clock.Now(), message))
}

func (tdcd *TieredDelistingCycleDesk) Advance(code string) error {
	item, ok := tdcd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered delisting cycle %v not found", code)
	}
	if err := tdcd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredDelistingCycleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tdcd.Store.Save(item)
	tdcd.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tdcd *TieredDelistingCycleDesk) Retire(code string, reason string) error {
	item, ok := tdcd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered delisting cycle %v not found", code)
	}
	if item.IsTerminal() {
		tdcd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredDelistingCycleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tdcd.Store.Save(item)
	tdcd.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tdcd *TieredDelistingCycleDesk) Quote(code string) (float64, error) {
	item, ok := tdcd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered delisting cycle %v not found", code)
	}
	result := tdcd.Engine.Compute(item)
	tdcd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tdcd *TieredDelistingCycleDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range tdcd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tdcd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tdcd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredDelistingCycleDesk(store TieredDelistingCycleStore, clockValue clock.Clock) *TieredDelistingCycleDesk {
	return &TieredDelistingCycleDesk{
		Store:     store,
		Validator: DefaultTieredDelistingCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredDelistingCycleEngine(),
	}
}

// NormalizeTieredDelistingCycleCode puts a tiered delisting cycle code in its canonical TDC- form.
func NormalizeTieredDelistingCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TDC-") {
		return clean
	}
	return fmt.Sprintf("TDC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TieredDelistingCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func TieredDelistingCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
