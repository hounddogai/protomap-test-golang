package storedraft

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

// ShipFromStoreBundleStatus where a ship from store bundle is in its life cycle.
type ShipFromStoreBundleStatus string

const (
	ShipFromStoreBundleStatusCreated   ShipFromStoreBundleStatus = "created"
	ShipFromStoreBundleStatusValidated ShipFromStoreBundleStatus = "validated"
	ShipFromStoreBundleStatusPublished ShipFromStoreBundleStatus = "published"
	ShipFromStoreBundleStatusRetired   ShipFromStoreBundleStatus = "retired"
)

// ShipFromStoreBundle is a ship from store bundle as the ship from store team keeps it.
type ShipFromStoreBundle struct {
	Code         string
	Title        string
	Margin       float64
	Description  string
	Weight       float64
	Notes        string
	LeadTimeDays int
	StoreID      string
	MarginRate   float64
	WindowDays   int
	Status       ShipFromStoreBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreBundle) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreBundleStatusRetired:
		return true
	}
	return false
}

func (s *ShipFromStoreBundle) CanMoveTo(next ShipFromStoreBundleStatus) bool {
	switch s.Status {
	case ShipFromStoreBundleStatusCreated:
		return next == ShipFromStoreBundleStatusRetired
	case ShipFromStoreBundleStatusValidated:
		switch next {
		case ShipFromStoreBundleStatusPublished, ShipFromStoreBundleStatusRetired:
			return true
		}
		return false
	case ShipFromStoreBundleStatusPublished:
		switch next {
		case ShipFromStoreBundleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreBundle) MoveTo(next ShipFromStoreBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreBundle) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ShipFromStoreBundle) NetVolume() float64 {
	return math.Round(s.MarginRate*float64(s.LeadTimeDays)*100) / 100
}

func (s *ShipFromStoreBundle) Copy() *ShipFromStoreBundle {
	return &ShipFromStoreBundle{
		Code:         s.Code,
		Title:        s.Title,
		Margin:       s.Margin,
		Description:  s.Description,
		Weight:       s.Weight,
		Notes:        s.Notes,
		LeadTimeDays: s.LeadTimeDays,
		StoreID:      s.StoreID,
		MarginRate:   s.MarginRate,
		WindowDays:   s.WindowDays,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreBundle) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShipFromStoreBundle starts a ship from store bundle in status created.
func NewShipFromStoreBundle(code string, title string) *ShipFromStoreBundle {
	return &ShipFromStoreBundle{
		Code:         code,
		Title:        title,
		Margin:       0.0,
		Description:  "",
		Weight:       0.0,
		Notes:        "",
		LeadTimeDays: 0,
		StoreID:      "",
		MarginRate:   0.0,
		WindowDays:   0,
		Status:       ShipFromStoreBundleStatusCreated,
	}
}

// ShipFromStoreBundleRule is a rule a ship from store bundle must pass. Check returns its problems, or none.
type ShipFromStoreBundleRule interface {
	Check(item *ShipFromStoreBundle) []string
}

type ShipFromStoreBundleRequiredNotesRule struct {
	Message string
}

var _ ShipFromStoreBundleRule = (*ShipFromStoreBundleRequiredNotesRule)(nil)

func (s *ShipFromStoreBundleRequiredNotesRule) Check(item *ShipFromStoreBundle) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreBundleRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreBundleRule = (*ShipFromStoreBundleRequiredCodeRule)(nil)

func (s *ShipFromStoreBundleRequiredCodeRule) Check(item *ShipFromStoreBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreBundleTitleLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreBundleRule = (*ShipFromStoreBundleTitleLengthRule)(nil)

func (s *ShipFromStoreBundleTitleLengthRule) Check(item *ShipFromStoreBundle) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreBundleMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShipFromStoreBundleRule = (*ShipFromStoreBundleMarginRateRangeRule)(nil)

func (s *ShipFromStoreBundleMarginRateRangeRule) Check(item *ShipFromStoreBundle) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShipFromStoreBundleValidator runs every rule of a ship from store bundle.
type ShipFromStoreBundleValidator struct {
	Rules []ShipFromStoreBundleRule
}

func (s *ShipFromStoreBundleValidator) Validate(item *ShipFromStoreBundle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreBundleValidator) RequireValid(item *ShipFromStoreBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreBundleValidator) ValidateAll(items []*ShipFromStoreBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreBundleValidator() *ShipFromStoreBundleValidator {
	return &ShipFromStoreBundleValidator{
		Rules: []ShipFromStoreBundleRule{
			&ShipFromStoreBundleRequiredNotesRule{Message: "ship from store bundle needs a value"},
			&ShipFromStoreBundleRequiredCodeRule{Message: "ship from store bundle needs a value"},
			&ShipFromStoreBundleTitleLengthRule{MaxLength: 3600},
			&ShipFromStoreBundleMarginRateRangeRule{Min: 8.3, Max: 3218.6},
		},
	}
}

// ShipFromStoreBundleStore keeps ship from store bundles by code.
type ShipFromStoreBundleStore interface {
	Find(code string) (*ShipFromStoreBundle, bool)
	Save(item *ShipFromStoreBundle)
	Remove(code string) bool
	List() []*ShipFromStoreBundle
}

// MemoryShipFromStoreBundleStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreBundleStore struct {
	Items map[string]*ShipFromStoreBundle
	Order []string
}

var _ ShipFromStoreBundleStore = (*MemoryShipFromStoreBundleStore)(nil)

func (m *MemoryShipFromStoreBundleStore) Find(code string) (*ShipFromStoreBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreBundleStore) Save(item *ShipFromStoreBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreBundleStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreBundleStore) List() []*ShipFromStoreBundle {
	out := []*ShipFromStoreBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreBundleStore() ShipFromStoreBundleStore {
	return &MemoryShipFromStoreBundleStore{Items: map[string]*ShipFromStoreBundle{}, Order: []string{}}
}

// CachedShipFromStoreBundleStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreBundleStore struct {
	Inner  ShipFromStoreBundleStore
	Cache  *cache.TTLCache[*ShipFromStoreBundle]
	Hits   int
	Misses int
}

var _ ShipFromStoreBundleStore = (*CachedShipFromStoreBundleStore)(nil)

func (c *CachedShipFromStoreBundleStore) Find(code string) (*ShipFromStoreBundle, bool) {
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

func (c *CachedShipFromStoreBundleStore) Save(item *ShipFromStoreBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreBundleStore) List() []*ShipFromStoreBundle {
	return c.Inner.List()
}

func NewCachedShipFromStoreBundleStore(inner ShipFromStoreBundleStore, ttl int, clockValue clock.Clock) ShipFromStoreBundleStore {
	return &CachedShipFromStoreBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreBundleQuery selects ship from store bundles. Empty fields match all.
type ShipFromStoreBundleQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (s *ShipFromStoreBundleQuery) Matches(item *ShipFromStoreBundle) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.LeadTimeDays < s.MinLeadTimeDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreBundleQuery) Apply(items []*ShipFromStoreBundle) []*ShipFromStoreBundle {
	matched := collections.Filter(items, func(candidate *ShipFromStoreBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreBundles(store ShipFromStoreBundleStore, query *ShipFromStoreBundleQuery) []*ShipFromStoreBundle {
	return query.Apply(store.List())
}

// ShipFromStoreBundleAdjuster is one step of the ship from store bundle calculation.
type ShipFromStoreBundleAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStoreBundle, value float64) float64
}

type RoundingShipFromStoreBundleAdjuster struct {
	Step float64
}

var _ ShipFromStoreBundleAdjuster = (*RoundingShipFromStoreBundleAdjuster)(nil)

func (r *RoundingShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStoreBundleAdjuster) Adjust(item *ShipFromStoreBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ShipFromStoreBundleMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStoreBundleAdjuster = (*ShipFromStoreBundleMarginRateOffsetAdjuster)(nil)

func (s *ShipFromStoreBundleMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", s.Weight)
}

func (s *ShipFromStoreBundleMarginRateOffsetAdjuster) Adjust(item *ShipFromStoreBundle, value float64) float64 {
	return value + item.MarginRate*s.Weight
}

type TieredShipFromStoreBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShipFromStoreBundleAdjuster = (*TieredShipFromStoreBundleAdjuster)(nil)

func (tsfsba *TieredShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfsba.Bounds))
}

func (tsfsba *TieredShipFromStoreBundleAdjuster) Adjust(item *ShipFromStoreBundle, value float64) float64 {
	for index := range len(tsfsba.Bounds) {
		if value <= tsfsba.Bounds[index] && index < len(tsfsba.Rates) {
			return value * tsfsba.Rates[index]
		}
	}
	return value
}

type MinimumShipFromStoreBundleAdjuster struct {
	Minimum float64
}

var _ ShipFromStoreBundleAdjuster = (*MinimumShipFromStoreBundleAdjuster)(nil)

func (m *MinimumShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStoreBundleAdjuster) Adjust(item *ShipFromStoreBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapShipFromStoreBundleAdjuster struct {
	Cap float64
}

var _ ShipFromStoreBundleAdjuster = (*CapShipFromStoreBundleAdjuster)(nil)

func (c *CapShipFromStoreBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStoreBundleAdjuster) Adjust(item *ShipFromStoreBundle, value float64) float64 {
	return min(value, c.Cap)
}

// ShipFromStoreBundleEngine runs the ship from store bundle steps in order and keeps a trace of each.
type ShipFromStoreBundleEngine struct {
	Steps   []ShipFromStoreBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStoreBundleEngine) Price(item *ShipFromStoreBundle) float64 {
	current := item.NetVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShipFromStoreBundleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStoreBundleEngine) EvaluateAll(items []*ShipFromStoreBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShipFromStoreBundleEngine() *ShipFromStoreBundleEngine {
	return &ShipFromStoreBundleEngine{
		Steps: []ShipFromStoreBundleAdjuster{
			&RoundingShipFromStoreBundleAdjuster{Step: 0.5},
			&ShipFromStoreBundleMarginRateOffsetAdjuster{Weight: 0.08},
			&TieredShipFromStoreBundleAdjuster{
				Bounds: []float64{263.0, 5426.0, 7984.0},
				Rates:  []float64{1.07, 0.84, 1.08},
			},
			&MinimumShipFromStoreBundleAdjuster{Minimum: 4.0},
			&CapShipFromStoreBundleAdjuster{Cap: 35934.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 7510.4,
	}
}

// ShipFromStoreBundleView how screens and exports show a ship from store bundle.
type ShipFromStoreBundleView struct {
	Code           string
	Title          string
	Margin         string
	Description    string
	Weight         string
	Notes          string
	LeadTimeDays   string
	StoreIDText    string
	MarginRate     string
	WindowDaysText string
	StatusLabel    string
}

func ToShipFromStoreBundleView(item *ShipFromStoreBundle) *ShipFromStoreBundleView {
	return &ShipFromStoreBundleView{
		Code:           text.Truncate(item.Code, 80),
		Title:          item.Title,
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Description:    item.Description,
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Notes:          item.Notes,
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		StoreIDText:    text.Truncate(item.StoreID, 80),
		MarginRate:     strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreBundleViews(items []*ShipFromStoreBundle) []*ShipFromStoreBundleView {
	views := []*ShipFromStoreBundleView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreBundleView(item))
	}
	return views
}

func SumShipFromStoreBundleView(view *ShipFromStoreBundleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedMargin + parsedWeight + float64(parsedLeadTimeDays), nil
}

// ShipFromStoreBundleReport totals of ship from store bundles by title.
type ShipFromStoreBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreBundleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildShipFromStoreBundleReport(title string, items []*ShipFromStoreBundle, clockValue clock.Clock) *ShipFromStoreBundleReport {
	groups := collections.GroupBy(items, func(entry *ShipFromStoreBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShipFromStoreBundle) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ShipFromStoreBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStoreBundleCoordinator moves ship from store bundles through their life cycle and keeps a journal
// of what it did.
type ShipFromStoreBundleCoordinator struct {
	Store     ShipFromStoreBundleStore
	Validator *ShipFromStoreBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStoreBundleEngine
}

func (s *ShipFromStoreBundleCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreBundleCoordinator) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store bundle %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreBundleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ShipFromStoreBundleCoordinator) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store bundle %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreBundleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ShipFromStoreBundleCoordinator) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store bundle %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStoreBundleCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewShipFromStoreBundleCoordinator(store ShipFromStoreBundleStore, clockValue clock.Clock) *ShipFromStoreBundleCoordinator {
	return &ShipFromStoreBundleCoordinator{
		Store:     store,
		Validator: DefaultShipFromStoreBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStoreBundleEngine(),
	}
}

// NormalizeShipFromStoreBundleCode puts a ship from store bundle code in its canonical SFSB- form.
func NormalizeShipFromStoreBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSB-") {
		return clean
	}
	return fmt.Sprintf("SFSB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ShipFromStoreBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ShipFromStoreBundleBudgetFit counts how many amounts fit in a budget of 46908.0, in order.
func ShipFromStoreBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46908.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
