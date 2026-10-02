package allocation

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

// SeasonalForecastRunRollupStatus where a seasonal forecast run rollup is in its life cycle.
type SeasonalForecastRunRollupStatus string

const (
	SeasonalForecastRunRollupStatusIdle     SeasonalForecastRunRollupStatus = "idle"
	SeasonalForecastRunRollupStatusWarming  SeasonalForecastRunRollupStatus = "warming"
	SeasonalForecastRunRollupStatusReady    SeasonalForecastRunRollupStatus = "ready"
	SeasonalForecastRunRollupStatusDraining SeasonalForecastRunRollupStatus = "draining"
	SeasonalForecastRunRollupStatusStopped  SeasonalForecastRunRollupStatus = "stopped"
)

// SeasonalForecastRunRollup is a seasonal forecast run rollup. Its code is unique within a tenant.
type SeasonalForecastRunRollup struct {
	Code     string
	Label    string
	StartsAt int
	OwnerID  string
	Unit     string
	Status   SeasonalForecastRunRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalForecastRunRollup) IsTerminal() bool {
	switch s.Status {
	case SeasonalForecastRunRollupStatusStopped:
		return true
	}
	return false
}

func (s *SeasonalForecastRunRollup) CanMoveTo(next SeasonalForecastRunRollupStatus) bool {
	switch s.Status {
	case SeasonalForecastRunRollupStatusIdle:
		switch next {
		case SeasonalForecastRunRollupStatusDraining:
			return true
		}
		return false
	case SeasonalForecastRunRollupStatusWarming:
		switch next {
		case SeasonalForecastRunRollupStatusReady, SeasonalForecastRunRollupStatusDraining:
			return true
		}
		return false
	case SeasonalForecastRunRollupStatusReady:
		switch next {
		case SeasonalForecastRunRollupStatusDraining, SeasonalForecastRunRollupStatusStopped:
			return true
		}
		return false
	case SeasonalForecastRunRollupStatusDraining:
		switch next {
		case SeasonalForecastRunRollupStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalForecastRunRollup) MoveTo(next SeasonalForecastRunRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal forecast run rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalForecastRunRollup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SeasonalForecastRunRollup) MeasuredValue() float64 {
	return float64(s.StartsAt)
}

func (s *SeasonalForecastRunRollup) Copy() *SeasonalForecastRunRollup {
	return &SeasonalForecastRunRollup{
		Code:     s.Code,
		Label:    s.Label,
		StartsAt: s.StartsAt,
		OwnerID:  s.OwnerID,
		Unit:     s.Unit,
		Status:   s.Status,
	}
}

func (s *SeasonalForecastRunRollup) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewSeasonalForecastRunRollup starts a seasonal forecast run rollup in status idle.
func NewSeasonalForecastRunRollup(code string, label string) *SeasonalForecastRunRollup {
	return &SeasonalForecastRunRollup{
		Code:     code,
		Label:    label,
		StartsAt: 0,
		OwnerID:  "",
		Unit:     "",
		Status:   SeasonalForecastRunRollupStatusIdle,
	}
}

// SeasonalForecastRunRollupRule is a rule a seasonal forecast run rollup must pass. Check returns its
// problems, or none.
type SeasonalForecastRunRollupRule interface {
	Check(item *SeasonalForecastRunRollup) []string
}

type SeasonalForecastRunRollupRequiredOwnerIDRule struct {
	Message string
}

var _ SeasonalForecastRunRollupRule = (*SeasonalForecastRunRollupRequiredOwnerIDRule)(nil)

func (s *SeasonalForecastRunRollupRequiredOwnerIDRule) Check(item *SeasonalForecastRunRollup) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalForecastRunRollupLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalForecastRunRollupRule = (*SeasonalForecastRunRollupLabelLengthRule)(nil)

func (s *SeasonalForecastRunRollupLabelLengthRule) Check(item *SeasonalForecastRunRollup) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalForecastRunRollupRequiredUnitRule struct {
	Message string
}

var _ SeasonalForecastRunRollupRule = (*SeasonalForecastRunRollupRequiredUnitRule)(nil)

func (s *SeasonalForecastRunRollupRequiredUnitRule) Check(item *SeasonalForecastRunRollup) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalForecastRunRollupOwnerIDLengthRule struct {
	MaxLength int
}

var _ SeasonalForecastRunRollupRule = (*SeasonalForecastRunRollupOwnerIDLengthRule)(nil)

func (s *SeasonalForecastRunRollupOwnerIDLengthRule) Check(item *SeasonalForecastRunRollup) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalForecastRunRollupValidator runs every rule of a seasonal forecast run rollup.
type SeasonalForecastRunRollupValidator struct {
	Rules []SeasonalForecastRunRollupRule
}

func (s *SeasonalForecastRunRollupValidator) Validate(item *SeasonalForecastRunRollup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SeasonalForecastRunRollupValidator) RequireValid(item *SeasonalForecastRunRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalForecastRunRollupValidator) ValidateAll(items []*SeasonalForecastRunRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalForecastRunRollupValidator() *SeasonalForecastRunRollupValidator {
	return &SeasonalForecastRunRollupValidator{
		Rules: []SeasonalForecastRunRollupRule{
			&SeasonalForecastRunRollupRequiredOwnerIDRule{Message: "seasonal forecast run rollup needs a value"},
			&SeasonalForecastRunRollupLabelLengthRule{MaxLength: 32},
			&SeasonalForecastRunRollupRequiredUnitRule{Message: "seasonal forecast run rollup needs an entry"},
			&SeasonalForecastRunRollupOwnerIDLengthRule{MaxLength: 255},
		},
	}
}

// SeasonalForecastRunRollupStore keeps seasonal forecast run rollups by code.
type SeasonalForecastRunRollupStore interface {
	Find(code string) (*SeasonalForecastRunRollup, bool)
	Save(item *SeasonalForecastRunRollup)
	Remove(code string) bool
	List() []*SeasonalForecastRunRollup
}

// MemorySeasonalForecastRunRollupStore keeps records in memory, in the order they were first saved.
type MemorySeasonalForecastRunRollupStore struct {
	Items map[string]*SeasonalForecastRunRollup
	Order []string
}

var _ SeasonalForecastRunRollupStore = (*MemorySeasonalForecastRunRollupStore)(nil)

func (m *MemorySeasonalForecastRunRollupStore) Find(code string) (*SeasonalForecastRunRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalForecastRunRollupStore) Save(item *SeasonalForecastRunRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalForecastRunRollupStore) Remove(code string) bool {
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

func (m *MemorySeasonalForecastRunRollupStore) List() []*SeasonalForecastRunRollup {
	out := []*SeasonalForecastRunRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalForecastRunRollupStore() SeasonalForecastRunRollupStore {
	return &MemorySeasonalForecastRunRollupStore{
		Items: map[string]*SeasonalForecastRunRollup{},
		Order: []string{},
	}
}

// CachedSeasonalForecastRunRollupStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalForecastRunRollupStore struct {
	Inner  SeasonalForecastRunRollupStore
	Cache  *cache.TTLCache[*SeasonalForecastRunRollup]
	Hits   int
	Misses int
}

var _ SeasonalForecastRunRollupStore = (*CachedSeasonalForecastRunRollupStore)(nil)

func (c *CachedSeasonalForecastRunRollupStore) Find(code string) (*SeasonalForecastRunRollup, bool) {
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

func (c *CachedSeasonalForecastRunRollupStore) Save(item *SeasonalForecastRunRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalForecastRunRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalForecastRunRollupStore) List() []*SeasonalForecastRunRollup {
	return c.Inner.List()
}

func NewCachedSeasonalForecastRunRollupStore(inner SeasonalForecastRunRollupStore, ttl int, clockValue clock.Clock) SeasonalForecastRunRollupStore {
	return &CachedSeasonalForecastRunRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalForecastRunRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalForecastRunRollupQuery selects seasonal forecast run rollups. Empty fields match all.
type SeasonalForecastRunRollupQuery struct {
	Unit        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *SeasonalForecastRunRollupQuery) Matches(item *SeasonalForecastRunRollup) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalForecastRunRollupQuery) Apply(items []*SeasonalForecastRunRollup) []*SeasonalForecastRunRollup {
	matched := collections.Filter(items, func(candidate *SeasonalForecastRunRollup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalForecastRunRollups(store SeasonalForecastRunRollupStore, query *SeasonalForecastRunRollupQuery) []*SeasonalForecastRunRollup {
	return query.Apply(store.List())
}

// SeasonalForecastRunRollupAdjuster is one step of the seasonal forecast run rollup calculation.
type SeasonalForecastRunRollupAdjuster interface {
	Describe() string
	Adjust(item *SeasonalForecastRunRollup, value float64) float64
}

type UnitSeasonalForecastRunRollupAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalForecastRunRollupAdjuster = (*UnitSeasonalForecastRunRollupAdjuster)(nil)

func (u *UnitSeasonalForecastRunRollupAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitSeasonalForecastRunRollupAdjuster) Adjust(item *SeasonalForecastRunRollup, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSeasonalForecastRunRollupAdjuster struct {
	Percent float64
}

var _ SeasonalForecastRunRollupAdjuster = (*PercentSeasonalForecastRunRollupAdjuster)(nil)

func (p *PercentSeasonalForecastRunRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalForecastRunRollupAdjuster) Adjust(item *SeasonalForecastRunRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSeasonalForecastRunRollupAdjuster struct {
	Cap float64
}

var _ SeasonalForecastRunRollupAdjuster = (*CapSeasonalForecastRunRollupAdjuster)(nil)

func (c *CapSeasonalForecastRunRollupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalForecastRunRollupAdjuster) Adjust(item *SeasonalForecastRunRollup, value float64) float64 {
	return min(value, c.Cap)
}

// SeasonalForecastRunRollupEngine runs the seasonal forecast run rollup steps in order and keeps a trace of
// each.
type SeasonalForecastRunRollupEngine struct {
	Steps   []SeasonalForecastRunRollupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalForecastRunRollupEngine) Evaluate(item *SeasonalForecastRunRollup) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SeasonalForecastRunRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalForecastRunRollupEngine) EvaluateAll(items []*SeasonalForecastRunRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalForecastRunRollupEngine() *SeasonalForecastRunRollupEngine {
	return &SeasonalForecastRunRollupEngine{
		Steps: []SeasonalForecastRunRollupAdjuster{
			&UnitSeasonalForecastRunRollupAdjuster{Factors: map[string]float64{"north": 1.23}},
			&PercentSeasonalForecastRunRollupAdjuster{Percent: -11.3},
			&CapSeasonalForecastRunRollupAdjuster{Cap: 3306.0},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 1990.3,
	}
}

// SeasonalForecastRunRollupView how screens and exports show a seasonal forecast run rollup.
type SeasonalForecastRunRollupView struct {
	Code        string
	Label       string
	StartsAt    string
	OwnerID     string
	UnitText    string
	StatusLabel string
}

func ToSeasonalForecastRunRollupView(item *SeasonalForecastRunRollup) *SeasonalForecastRunRollupView {
	return &SeasonalForecastRunRollupView{
		Code:        text.Truncate(item.Code, 120),
		Label:       text.Truncate(item.Label, 40),
		StartsAt:    strconv.Itoa(item.StartsAt),
		OwnerID:     text.Truncate(item.OwnerID, 40),
		UnitText:    item.Unit,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalForecastRunRollupViews(items []*SeasonalForecastRunRollup) []*SeasonalForecastRunRollupView {
	views := []*SeasonalForecastRunRollupView{}
	for _, item := range items {
		views = append(views, ToSeasonalForecastRunRollupView(item))
	}
	return views
}

func SumSeasonalForecastRunRollupView(view *SeasonalForecastRunRollupView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedStartsAt), nil
}

// SeasonalForecastRunRollupReport totals of seasonal forecast run rollups by unit.
type SeasonalForecastRunRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalForecastRunRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalForecastRunRollupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSeasonalForecastRunRollupReport(title string, items []*SeasonalForecastRunRollup, clockValue clock.Clock) *SeasonalForecastRunRollupReport {
	groups := collections.GroupBy(items, func(entry *SeasonalForecastRunRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalForecastRunRollup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalForecastRunRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalForecastRunRollupDesk moves seasonal forecast run rollups through their life cycle and keeps a
// journal of what it did.
type SeasonalForecastRunRollupDesk struct {
	Store     SeasonalForecastRunRollupStore
	Validator *SeasonalForecastRunRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalForecastRunRollupEngine
}

func (s *SeasonalForecastRunRollupDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalForecastRunRollupDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal forecast run rollup %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalForecastRunRollupStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *SeasonalForecastRunRollupDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal forecast run rollup %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalForecastRunRollupStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *SeasonalForecastRunRollupDesk) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal forecast run rollup %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalForecastRunRollupDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSeasonalForecastRunRollupDesk(store SeasonalForecastRunRollupStore, clockValue clock.Clock) *SeasonalForecastRunRollupDesk {
	return &SeasonalForecastRunRollupDesk{
		Store:     store,
		Validator: DefaultSeasonalForecastRunRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalForecastRunRollupEngine(),
	}
}

func SeasonalForecastRunRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeSeasonalForecastRunRollupCode puts a seasonal forecast run rollup code in its canonical SFRR-
// form.
func NormalizeSeasonalForecastRunRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFRR-") {
		return clean
	}
	return fmt.Sprintf("SFRR-%v", strings.ReplaceAll(clean, " ", "-"))
}
