package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingListingScheduleStatus where a pending listing schedule is in its life cycle.
type PendingListingScheduleStatus string

const (
	PendingListingScheduleStatusCreated   PendingListingScheduleStatus = "created"
	PendingListingScheduleStatusValidated PendingListingScheduleStatus = "validated"
	PendingListingScheduleStatusPublished PendingListingScheduleStatus = "published"
	PendingListingScheduleStatusRetired   PendingListingScheduleStatus = "retired"
)

// PendingListingSchedule is one pending listing schedule, with what the planners need to act on it.
type PendingListingSchedule struct {
	Code       string
	Title      string
	Threshold  float64
	Version    int
	Ceiling    float64
	Aisle      string
	BasketSize int
	Cost       float64
	Budget     float64
	MarginRate float64
	Notes      string
	Status     PendingListingScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingListingSchedule) IsTerminal() bool {
	switch p.Status {
	case PendingListingScheduleStatusRetired:
		return true
	}
	return false
}

func (p *PendingListingSchedule) CanMoveTo(next PendingListingScheduleStatus) bool {
	switch p.Status {
	case PendingListingScheduleStatusCreated:
		return next == PendingListingScheduleStatusPublished
	case PendingListingScheduleStatusValidated:
		return next == PendingListingScheduleStatusPublished || next == PendingListingScheduleStatusRetired
	case PendingListingScheduleStatusPublished:
		return next == PendingListingScheduleStatusRetired
	}
	return false
}

func (p *PendingListingSchedule) MoveTo(next PendingListingScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending listing schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PendingListingSchedule) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PendingListingSchedule) ProjectedVolume() float64 {
	return math.Round(float64(p.Version)*p.MarginRate*100) / 100
}

func (p *PendingListingSchedule) Copy() *PendingListingSchedule {
	return &PendingListingSchedule{
		Code:       p.Code,
		Title:      p.Title,
		Threshold:  p.Threshold,
		Version:    p.Version,
		Ceiling:    p.Ceiling,
		Aisle:      p.Aisle,
		BasketSize: p.BasketSize,
		Cost:       p.Cost,
		Budget:     p.Budget,
		MarginRate: p.MarginRate,
		Notes:      p.Notes,
		Status:     p.Status,
	}
}

func (p *PendingListingSchedule) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingListingSchedule starts a pending listing schedule in status created.
func NewPendingListingSchedule(code string, title string) *PendingListingSchedule {
	return &PendingListingSchedule{
		Code:       code,
		Title:      title,
		Threshold:  0.0,
		Version:    0,
		Ceiling:    0.0,
		Aisle:      "",
		BasketSize: 0,
		Cost:       0.0,
		Budget:     0.0,
		MarginRate: 0.0,
		Notes:      "",
		Status:     PendingListingScheduleStatusCreated,
	}
}

// PendingListingScheduleRule is a rule a pending listing schedule must pass. Check returns its problems, or
// none.
type PendingListingScheduleRule interface {
	Check(item *PendingListingSchedule) []string
}

type PendingListingScheduleCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ PendingListingScheduleRule = (*PendingListingScheduleCeilingRangeRule)(nil)

func (p *PendingListingScheduleCeilingRangeRule) Check(item *PendingListingSchedule) []string {
	value := item.Ceiling
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingListingScheduleCodeLengthRule struct {
	MaxLength int
}

var _ PendingListingScheduleRule = (*PendingListingScheduleCodeLengthRule)(nil)

func (p *PendingListingScheduleCodeLengthRule) Check(item *PendingListingSchedule) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingListingScheduleRequiredAisleRule struct {
	Message string
}

var _ PendingListingScheduleRule = (*PendingListingScheduleRequiredAisleRule)(nil)

func (p *PendingListingScheduleRequiredAisleRule) Check(item *PendingListingSchedule) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingListingScheduleCodePrefixRule struct {
	Prefix string
}

var _ PendingListingScheduleRule = (*PendingListingScheduleCodePrefixRule)(nil)

func (p *PendingListingScheduleCodePrefixRule) Check(item *PendingListingSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingListingScheduleVersionRangeRule struct {
	Min int
	Max int
}

var _ PendingListingScheduleRule = (*PendingListingScheduleVersionRangeRule)(nil)

func (p *PendingListingScheduleVersionRangeRule) Check(item *PendingListingSchedule) []string {
	value := item.Version
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PendingListingScheduleValidator runs every rule of a pending listing schedule.
type PendingListingScheduleValidator struct {
	Rules []PendingListingScheduleRule
}

func (p *PendingListingScheduleValidator) Validate(item *PendingListingSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PendingListingScheduleValidator) RequireValid(item *PendingListingSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingListingScheduleValidator) ValidateAll(items []*PendingListingSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingListingScheduleValidator() *PendingListingScheduleValidator {
	return &PendingListingScheduleValidator{
		Rules: []PendingListingScheduleRule{
			&PendingListingScheduleCeilingRangeRule{Min: 4.0, Max: 1775.2},
			&PendingListingScheduleCodeLengthRule{MaxLength: 32},
			&PendingListingScheduleRequiredAisleRule{Message: "pending listing schedule needs an entry"},
			&PendingListingScheduleCodePrefixRule{Prefix: "OPS"},
			&PendingListingScheduleVersionRangeRule{Min: 80, Max: 80},
		},
	}
}

// PendingListingScheduleStore keeps pending listing schedules by code.
type PendingListingScheduleStore interface {
	Find(code string) (*PendingListingSchedule, bool)
	Save(item *PendingListingSchedule)
	Remove(code string) bool
	List() []*PendingListingSchedule
}

// MemoryPendingListingScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPendingListingScheduleStore struct {
	Items map[string]*PendingListingSchedule
	Order []string
}

var _ PendingListingScheduleStore = (*MemoryPendingListingScheduleStore)(nil)

func (m *MemoryPendingListingScheduleStore) Find(code string) (*PendingListingSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingListingScheduleStore) Save(item *PendingListingSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingListingScheduleStore) Remove(code string) bool {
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

func (m *MemoryPendingListingScheduleStore) List() []*PendingListingSchedule {
	out := []*PendingListingSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingListingScheduleStore() PendingListingScheduleStore {
	return &MemoryPendingListingScheduleStore{Items: map[string]*PendingListingSchedule{}, Order: []string{}}
}

// CachedPendingListingScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPendingListingScheduleStore struct {
	Inner  PendingListingScheduleStore
	Cache  *cache.TTLCache[*PendingListingSchedule]
	Hits   int
	Misses int
}

var _ PendingListingScheduleStore = (*CachedPendingListingScheduleStore)(nil)

func (c *CachedPendingListingScheduleStore) Find(code string) (*PendingListingSchedule, bool) {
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

func (c *CachedPendingListingScheduleStore) Save(item *PendingListingSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingListingScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingListingScheduleStore) List() []*PendingListingSchedule {
	return c.Inner.List()
}

func NewCachedPendingListingScheduleStore(inner PendingListingScheduleStore, ttl int, clockValue clock.Clock) PendingListingScheduleStore {
	return &CachedPendingListingScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingListingSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingListingScheduleQuery selects pending listing schedules. Empty fields match all.
type PendingListingScheduleQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (p *PendingListingScheduleQuery) Matches(item *PendingListingSchedule) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Threshold < p.MinThreshold {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingListingScheduleQuery) Apply(items []*PendingListingSchedule) []*PendingListingSchedule {
	matched := collections.Filter(items, func(candidate *PendingListingSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingListingSchedules(store PendingListingScheduleStore, query *PendingListingScheduleQuery) []*PendingListingSchedule {
	return query.Apply(store.List())
}

// PendingListingScheduleFactor is one step of the pending listing schedule calculation.
type PendingListingScheduleFactor interface {
	Describe() string
	Adjust(item *PendingListingSchedule, value float64) float64
}

type TitlePendingListingScheduleAdjuster struct {
	Factors map[string]float64
}

var _ PendingListingScheduleFactor = (*TitlePendingListingScheduleAdjuster)(nil)

func (tplsa *TitlePendingListingScheduleAdjuster) Describe() string {
	return "by title"
}

func (tplsa *TitlePendingListingScheduleAdjuster) Adjust(item *PendingListingSchedule, value float64) float64 {
	factor, ok := tplsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPendingListingScheduleAdjuster struct {
	Step float64
}

var _ PendingListingScheduleFactor = (*RoundingPendingListingScheduleAdjuster)(nil)

func (r *RoundingPendingListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingListingScheduleAdjuster) Adjust(item *PendingListingSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPendingListingScheduleAdjuster struct {
	Cap float64
}

var _ PendingListingScheduleFactor = (*CapPendingListingScheduleAdjuster)(nil)

func (c *CapPendingListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingListingScheduleAdjuster) Adjust(item *PendingListingSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPendingListingScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingListingScheduleFactor = (*TieredPendingListingScheduleAdjuster)(nil)

func (tplsa *TieredPendingListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplsa.Bounds))
}

func (tplsa *TieredPendingListingScheduleAdjuster) Adjust(item *PendingListingSchedule, value float64) float64 {
	for index := range len(tplsa.Bounds) {
		if value <= tplsa.Bounds[index] && index < len(tplsa.Rates) {
			return value * tplsa.Rates[index]
		}
	}
	return value
}

type MinimumPendingListingScheduleAdjuster struct {
	Minimum float64
}

var _ PendingListingScheduleFactor = (*MinimumPendingListingScheduleAdjuster)(nil)

func (m *MinimumPendingListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingListingScheduleAdjuster) Adjust(item *PendingListingSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPendingListingScheduleAdjuster struct {
	Percent float64
}

var _ PendingListingScheduleFactor = (*PercentPendingListingScheduleAdjuster)(nil)

func (p *PercentPendingListingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingListingScheduleAdjuster) Adjust(item *PendingListingSchedule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PendingListingScheduleEngine runs the pending listing schedule steps in order and keeps a trace of each.
type PendingListingScheduleEngine struct {
	Steps   []PendingListingScheduleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingListingScheduleEngine) Run(item *PendingListingSchedule) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingListingScheduleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingListingScheduleEngine) EvaluateAll(items []*PendingListingSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPendingListingScheduleEngine() *PendingListingScheduleEngine {
	return &PendingListingScheduleEngine{
		Steps: []PendingListingScheduleFactor{
			&TitlePendingListingScheduleAdjuster{Factors: map[string]float64{"west": 0.99, "central": 0.95}},
			&RoundingPendingListingScheduleAdjuster{Step: 5.0},
			&CapPendingListingScheduleAdjuster{Cap: 16141.0},
			&TieredPendingListingScheduleAdjuster{
				Bounds: []float64{3546.0, 6065.0, 7297.0, 9410.0},
				Rates:  []float64{0.88, 1.1, 1.03, 0.99},
			},
			&MinimumPendingListingScheduleAdjuster{Minimum: 4.1},
			&PercentPendingListingScheduleAdjuster{Percent: -7.5},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 12611.2,
	}
}

// PendingListingScheduleView how screens and exports show a pending listing schedule.
type PendingListingScheduleView struct {
	Code        string
	TitleText   string
	Threshold   string
	Version     string
	CeilingText string
	Aisle       string
	BasketSize  string
	CostText    string
	BudgetText  string
	MarginRate  string
	NotesText   string
	StatusLabel string
}

func ToPendingListingScheduleView(item *PendingListingSchedule) *PendingListingScheduleView {
	return &PendingListingScheduleView{
		Code:        text.Truncate(item.Code, 64),
		TitleText:   text.Truncate(item.Title, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		CeilingText: strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Aisle:       item.Aisle,
		BasketSize:  strconv.Itoa(item.BasketSize),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		NotesText:   text.Truncate(item.Notes, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingListingScheduleViews(items []*PendingListingSchedule) []*PendingListingScheduleView {
	views := []*PendingListingScheduleView{}
	for _, item := range items {
		views = append(views, ToPendingListingScheduleView(item))
	}
	return views
}

func SumPendingListingScheduleView(view *PendingListingScheduleView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedThreshold + float64(parsedVersion) + parsedCeiling, nil
}

// PendingListingScheduleReport totals of pending listing schedules by title.
type PendingListingScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingListingScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingListingScheduleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPendingListingScheduleReport(title string, items []*PendingListingSchedule, clockValue clock.Clock) *PendingListingScheduleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &PendingListingScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingListingScheduleDesk moves pending listing schedules through their life cycle and keeps a journal of
// what it did.
type PendingListingScheduleDesk struct {
	Store     PendingListingScheduleStore
	Validator *PendingListingScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingListingScheduleEngine
}

func (p *PendingListingScheduleDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingListingScheduleDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending listing schedule %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingListingScheduleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PendingListingScheduleDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending listing schedule %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingListingScheduleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PendingListingScheduleDesk) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending listing schedule %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingListingScheduleDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingListingScheduleDesk(store PendingListingScheduleStore, clockValue clock.Clock) *PendingListingScheduleDesk {
	return &PendingListingScheduleDesk{
		Store:     store,
		Validator: DefaultPendingListingScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingListingScheduleEngine(),
	}
}

func MergePendingListingScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePendingListingSchedule runs the default retry policy against a probe that succeeds late.
func ProbePendingListingSchedule() int {
	policy := retry.DefaultPolicy("pending-listing-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPendingListingSchedule names the band a pending listing schedule score falls in.
func ClassifyPendingListingSchedule(score float64) string {
	if score < 13.6 {
		return "ok"
	}
	if score < 41.3 {
		return "elevated"
	}
	if score < 43.8 {
		return "critical"
	}
	return "minimal"
}

func PendingListingScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
