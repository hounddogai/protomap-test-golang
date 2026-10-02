package tier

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

// CurbsideManifestStatus where a curbside manifest is in its life cycle.
type CurbsideManifestStatus string

const (
	CurbsideManifestStatusNew     CurbsideManifestStatus = "new"
	CurbsideManifestStatusQueued  CurbsideManifestStatus = "queued"
	CurbsideManifestStatusRunning CurbsideManifestStatus = "running"
	CurbsideManifestStatusDone    CurbsideManifestStatus = "done"
	CurbsideManifestStatusFailed  CurbsideManifestStatus = "failed"
)

// CurbsideManifest is one curbside manifest, with what the planners need to act on it.
type CurbsideManifest struct {
	Code      string
	Name      string
	Aisle     string
	Timezone  string
	Sequence  int
	BatchSize int
	Amount    float64
	UnitPrice float64
	Segment   string
	Maximum   float64
	Visible   bool
	Status    CurbsideManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideManifest) IsTerminal() bool {
	switch c.Status {
	case CurbsideManifestStatusFailed:
		return true
	}
	return false
}

func (c *CurbsideManifest) CanMoveTo(next CurbsideManifestStatus) bool {
	switch c.Status {
	case CurbsideManifestStatusNew:
		return next == CurbsideManifestStatusDone
	case CurbsideManifestStatusQueued:
		switch next {
		case CurbsideManifestStatusRunning, CurbsideManifestStatusDone:
			return true
		}
		return false
	case CurbsideManifestStatusRunning:
		return next == CurbsideManifestStatusDone
	case CurbsideManifestStatusDone:
		return next == CurbsideManifestStatusFailed
	}
	return false
}

func (c *CurbsideManifest) MoveTo(next CurbsideManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideManifest) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CurbsideManifest) ProjectedLoad() float64 {
	return math.Round((c.UnitPrice-float64(c.BatchSize))*100) / 100
}

func (c *CurbsideManifest) Copy() *CurbsideManifest {
	return &CurbsideManifest{
		Code:      c.Code,
		Name:      c.Name,
		Aisle:     c.Aisle,
		Timezone:  c.Timezone,
		Sequence:  c.Sequence,
		BatchSize: c.BatchSize,
		Amount:    c.Amount,
		UnitPrice: c.UnitPrice,
		Segment:   c.Segment,
		Maximum:   c.Maximum,
		Visible:   c.Visible,
		Status:    c.Status,
	}
}

func (c *CurbsideManifest) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCurbsideManifest starts a curbside manifest in status new.
func NewCurbsideManifest(code string, name string) *CurbsideManifest {
	return &CurbsideManifest{
		Code:      code,
		Name:      name,
		Aisle:     "",
		Timezone:  "",
		Sequence:  0,
		BatchSize: 0,
		Amount:    0.0,
		UnitPrice: 0.0,
		Segment:   "",
		Maximum:   0.0,
		Visible:   false,
		Status:    CurbsideManifestStatusNew,
	}
}

// CurbsideManifestRule is a rule a curbside manifest must pass. Check returns its problems, or none.
type CurbsideManifestRule interface {
	Check(item *CurbsideManifest) []string
}

type CurbsideManifestAllowedAisleRule struct {
	Allowed []string
}

var _ CurbsideManifestRule = (*CurbsideManifestAllowedAisleRule)(nil)

func (c *CurbsideManifestAllowedAisleRule) Check(item *CurbsideManifest) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is not allowed", item.Aisle)}
	}
	return []string{}
}

type CurbsideManifestTimezoneLengthRule struct {
	MaxLength int
}

var _ CurbsideManifestRule = (*CurbsideManifestTimezoneLengthRule)(nil)

func (c *CurbsideManifestTimezoneLengthRule) Check(item *CurbsideManifest) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideManifestRequiredAisleRule struct {
	Message string
}

var _ CurbsideManifestRule = (*CurbsideManifestRequiredAisleRule)(nil)

func (c *CurbsideManifestRequiredAisleRule) Check(item *CurbsideManifest) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CurbsideManifestBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ CurbsideManifestRule = (*CurbsideManifestBatchSizeRangeRule)(nil)

func (c *CurbsideManifestBatchSizeRangeRule) Check(item *CurbsideManifest) []string {
	value := item.BatchSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CurbsideManifestCodePrefixRule struct {
	Prefix string
}

var _ CurbsideManifestRule = (*CurbsideManifestCodePrefixRule)(nil)

func (c *CurbsideManifestCodePrefixRule) Check(item *CurbsideManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CurbsideManifestValidator runs every rule of a curbside manifest.
type CurbsideManifestValidator struct {
	Rules []CurbsideManifestRule
}

func (c *CurbsideManifestValidator) Validate(item *CurbsideManifest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CurbsideManifestValidator) RequireValid(item *CurbsideManifest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideManifestValidator) ValidateAll(items []*CurbsideManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideManifestValidator() *CurbsideManifestValidator {
	return &CurbsideManifestValidator{
		Rules: []CurbsideManifestRule{
			&CurbsideManifestAllowedAisleRule{Allowed: []string{"batched", "pending", "strict"}},
			&CurbsideManifestTimezoneLengthRule{MaxLength: 64},
			&CurbsideManifestRequiredAisleRule{Message: "curbside manifest needs this field"},
			&CurbsideManifestBatchSizeRangeRule{Min: 64, Max: 1000},
			&CurbsideManifestCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// CurbsideManifestStore keeps curbside manifests by code.
type CurbsideManifestStore interface {
	Find(code string) (*CurbsideManifest, bool)
	Save(item *CurbsideManifest)
	Remove(code string) bool
	List() []*CurbsideManifest
}

// MemoryCurbsideManifestStore keeps records in memory, in the order they were first saved.
type MemoryCurbsideManifestStore struct {
	Items map[string]*CurbsideManifest
	Order []string
}

var _ CurbsideManifestStore = (*MemoryCurbsideManifestStore)(nil)

func (m *MemoryCurbsideManifestStore) Find(code string) (*CurbsideManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCurbsideManifestStore) Save(item *CurbsideManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCurbsideManifestStore) Remove(code string) bool {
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

func (m *MemoryCurbsideManifestStore) List() []*CurbsideManifest {
	out := []*CurbsideManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCurbsideManifestStore() CurbsideManifestStore {
	return &MemoryCurbsideManifestStore{Items: map[string]*CurbsideManifest{}, Order: []string{}}
}

// CachedCurbsideManifestStore serves reads from a short-lived cache in front of another store.
type CachedCurbsideManifestStore struct {
	Inner  CurbsideManifestStore
	Cache  *cache.TTLCache[*CurbsideManifest]
	Hits   int
	Misses int
}

var _ CurbsideManifestStore = (*CachedCurbsideManifestStore)(nil)

func (c *CachedCurbsideManifestStore) Find(code string) (*CurbsideManifest, bool) {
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

func (c *CachedCurbsideManifestStore) Save(item *CurbsideManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCurbsideManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCurbsideManifestStore) List() []*CurbsideManifest {
	return c.Inner.List()
}

func NewCachedCurbsideManifestStore(inner CurbsideManifestStore, ttl int, clockValue clock.Clock) CurbsideManifestStore {
	return &CachedCurbsideManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CurbsideManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CurbsideManifestQuery selects curbside manifests. Empty fields match all.
type CurbsideManifestQuery struct {
	Segment   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CurbsideManifestQuery) Matches(item *CurbsideManifest) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CurbsideManifestQuery) Apply(items []*CurbsideManifest) []*CurbsideManifest {
	matched := collections.Filter(items, func(candidate *CurbsideManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCurbsideManifests(store CurbsideManifestStore, query *CurbsideManifestQuery) []*CurbsideManifest {
	return query.Apply(store.List())
}

// CurbsideManifestAdjuster is one step of the curbside manifest calculation.
type CurbsideManifestAdjuster interface {
	Describe() string
	Adjust(item *CurbsideManifest, value float64) float64
}

type CurbsideManifestAmountOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideManifestAdjuster = (*CurbsideManifestAmountOffsetAdjuster)(nil)

func (c *CurbsideManifestAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", c.Weight)
}

func (c *CurbsideManifestAmountOffsetAdjuster) Adjust(item *CurbsideManifest, value float64) float64 {
	return value + item.Amount*c.Weight
}

type SegmentCurbsideManifestAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideManifestAdjuster = (*SegmentCurbsideManifestAdjuster)(nil)

func (s *SegmentCurbsideManifestAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentCurbsideManifestAdjuster) Adjust(item *CurbsideManifest, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCurbsideManifestAdjuster struct {
	Minimum float64
}

var _ CurbsideManifestAdjuster = (*MinimumCurbsideManifestAdjuster)(nil)

func (m *MinimumCurbsideManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideManifestAdjuster) Adjust(item *CurbsideManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapCurbsideManifestAdjuster struct {
	Cap float64
}

var _ CurbsideManifestAdjuster = (*CapCurbsideManifestAdjuster)(nil)

func (c *CapCurbsideManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideManifestAdjuster) Adjust(item *CurbsideManifest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCurbsideManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideManifestAdjuster = (*TieredCurbsideManifestAdjuster)(nil)

func (tcma *TieredCurbsideManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredCurbsideManifestAdjuster) Adjust(item *CurbsideManifest, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

type PercentCurbsideManifestAdjuster struct {
	Percent float64
}

var _ CurbsideManifestAdjuster = (*PercentCurbsideManifestAdjuster)(nil)

func (p *PercentCurbsideManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideManifestAdjuster) Adjust(item *CurbsideManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CurbsideManifestEngine runs the curbside manifest steps in order and keeps a trace of each.
type CurbsideManifestEngine struct {
	Steps   []CurbsideManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideManifestEngine) Compute(item *CurbsideManifest) float64 {
	current := item.ProjectedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideManifestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideManifestEngine) EvaluateAll(items []*CurbsideManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCurbsideManifestEngine() *CurbsideManifestEngine {
	return &CurbsideManifestEngine{
		Steps: []CurbsideManifestAdjuster{
			&CurbsideManifestAmountOffsetAdjuster{Weight: 1.87},
			&SegmentCurbsideManifestAdjuster{
				Factors: map[string]float64{"east": 0.83, "retail": 1.25, "north": 0.94},
			},
			&MinimumCurbsideManifestAdjuster{Minimum: 25.5},
			&CapCurbsideManifestAdjuster{Cap: 24513.0},
			&TieredCurbsideManifestAdjuster{Bounds: []float64{3830.0, 8296.0}, Rates: []float64{1.11, 1.11}},
			&PercentCurbsideManifestAdjuster{Percent: 13.1},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 76874.7,
	}
}

// CurbsideManifestView how screens and exports show a curbside manifest.
type CurbsideManifestView struct {
	Code          string
	Name          string
	AisleText     string
	Timezone      string
	Sequence      string
	BatchSize     string
	Amount        string
	UnitPriceText string
	Segment       string
	Maximum       string
	VisibleText   string
	StatusLabel   string
}

func ToCurbsideManifestView(item *CurbsideManifest) *CurbsideManifestView {
	return &CurbsideManifestView{
		Code:          text.Truncate(item.Code, 64),
		Name:          item.Name,
		AisleText:     text.Truncate(item.Aisle, 40),
		Timezone:      text.Truncate(item.Timezone, 80),
		Sequence:      strconv.Itoa(item.Sequence),
		BatchSize:     strconv.Itoa(item.BatchSize),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Segment:       item.Segment,
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideManifestViews(items []*CurbsideManifest) []*CurbsideManifestView {
	views := []*CurbsideManifestView{}
	for _, item := range items {
		views = append(views, ToCurbsideManifestView(item))
	}
	return views
}

func SumCurbsideManifestView(view *CurbsideManifestView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedSequence) + float64(parsedBatchSize) + parsedAmount, nil
}

// CurbsideManifestReport totals of curbside manifests by segment.
type CurbsideManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideManifestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCurbsideManifestReport(title string, items []*CurbsideManifest, clockValue clock.Clock) *CurbsideManifestReport {
	groups := collections.GroupBy(items, func(entry *CurbsideManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CurbsideManifest) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CurbsideManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CurbsideManifestDesk moves curbside manifests through their life cycle and keeps a journal of what it did.
type CurbsideManifestDesk struct {
	Store     CurbsideManifestStore
	Validator *CurbsideManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CurbsideManifestEngine
}

func (c *CurbsideManifestDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CurbsideManifestDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside manifest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CurbsideManifestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CurbsideManifestDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("curbside manifest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CurbsideManifestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CurbsideManifestDesk) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("curbside manifest %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CurbsideManifestDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCurbsideManifestDesk(store CurbsideManifestStore, clockValue clock.Clock) *CurbsideManifestDesk {
	return &CurbsideManifestDesk{
		Store:     store,
		Validator: DefaultCurbsideManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCurbsideManifestEngine(),
	}
}

func CurbsideManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCurbsideManifest names the band a curbside manifest score falls in.
func ClassifyCurbsideManifest(score float64) string {
	if score < 1.5 {
		return "watch"
	}
	if score < 3.5 {
		return "low"
	}
	if score < 26.5 {
		return "ok"
	}
	if score < 80.7 {
		return "critical"
	}
	return "elevated"
}
