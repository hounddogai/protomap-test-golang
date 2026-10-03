package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftBundleStatus where a shift bundle is in its life cycle.
type ShiftBundleStatus string

const (
	ShiftBundleStatusDraft     ShiftBundleStatus = "draft"
	ShiftBundleStatusPending   ShiftBundleStatus = "pending"
	ShiftBundleStatusActive    ShiftBundleStatus = "active"
	ShiftBundleStatusSuspended ShiftBundleStatus = "suspended"
	ShiftBundleStatusClosed    ShiftBundleStatus = "closed"
)

// ShiftBundle is a shift bundle as the shift team keeps it.
type ShiftBundle struct {
	Code       string
	Title      string
	Country    string
	StoreID    string
	Source     string
	MarginRate float64
	FloorValue float64
	Budget     float64
	Amount     float64
	Status     ShiftBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftBundle) IsTerminal() bool {
	switch s.Status {
	case ShiftBundleStatusClosed:
		return true
	}
	return false
}

func (s *ShiftBundle) CanMoveTo(next ShiftBundleStatus) bool {
	switch s.Status {
	case ShiftBundleStatusDraft:
		return next == ShiftBundleStatusActive || next == ShiftBundleStatusSuspended
	case ShiftBundleStatusPending:
		return next == ShiftBundleStatusActive || next == ShiftBundleStatusSuspended
	case ShiftBundleStatusActive:
		switch next {
		case ShiftBundleStatusSuspended:
			return true
		}
		return false
	case ShiftBundleStatusSuspended:
		switch next {
		case ShiftBundleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftBundle) MoveTo(next ShiftBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftBundle) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ShiftBundle) NetExposure() float64 {
	return math.Round((s.FloorValue+s.Budget)*100) / 100
}

func (s *ShiftBundle) Copy() *ShiftBundle {
	return &ShiftBundle{
		Code:       s.Code,
		Title:      s.Title,
		Country:    s.Country,
		StoreID:    s.StoreID,
		Source:     s.Source,
		MarginRate: s.MarginRate,
		FloorValue: s.FloorValue,
		Budget:     s.Budget,
		Amount:     s.Amount,
		Status:     s.Status,
	}
}

func (s *ShiftBundle) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewShiftBundle starts a shift bundle in status draft.
func NewShiftBundle(code string, title string) *ShiftBundle {
	return &ShiftBundle{
		Code:       code,
		Title:      title,
		Country:    "",
		StoreID:    "",
		Source:     "",
		MarginRate: 0.0,
		FloorValue: 0.0,
		Budget:     0.0,
		Amount:     0.0,
		Status:     ShiftBundleStatusDraft,
	}
}

// ShiftBundleRule is a rule a shift bundle must pass. Check returns its problems, or none.
type ShiftBundleRule interface {
	Check(item *ShiftBundle) []string
}

type ShiftBundleTitleLengthRule struct {
	MaxLength int
}

var _ ShiftBundleRule = (*ShiftBundleTitleLengthRule)(nil)

func (s *ShiftBundleTitleLengthRule) Check(item *ShiftBundle) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftBundleCodeLengthRule struct {
	MaxLength int
}

var _ ShiftBundleRule = (*ShiftBundleCodeLengthRule)(nil)

func (s *ShiftBundleCodeLengthRule) Check(item *ShiftBundle) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftBundleRequiredCountryRule struct {
	Message string
}

var _ ShiftBundleRule = (*ShiftBundleRequiredCountryRule)(nil)

func (s *ShiftBundleRequiredCountryRule) Check(item *ShiftBundle) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftBundleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftBundleRule = (*ShiftBundleAmountRangeRule)(nil)

func (s *ShiftBundleAmountRangeRule) Check(item *ShiftBundle) []string {
	value := item.Amount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftBundleMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftBundleRule = (*ShiftBundleMarginRateRangeRule)(nil)

func (s *ShiftBundleMarginRateRangeRule) Check(item *ShiftBundle) []string {
	value := item.MarginRate
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftBundleBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftBundleRule = (*ShiftBundleBudgetRangeRule)(nil)

func (s *ShiftBundleBudgetRangeRule) Check(item *ShiftBundle) []string {
	value := item.Budget
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, s.Max))
	}
	return problems
}

// ShiftBundleValidator runs every rule of a shift bundle.
type ShiftBundleValidator struct {
	Rules []ShiftBundleRule
}

func (s *ShiftBundleValidator) Validate(item *ShiftBundle) []string {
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

func (s *ShiftBundleValidator) RequireValid(item *ShiftBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftBundleValidator) ValidateAll(items []*ShiftBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftBundleValidator() *ShiftBundleValidator {
	return &ShiftBundleValidator{
		Rules: []ShiftBundleRule{
			&ShiftBundleTitleLengthRule{MaxLength: 1000},
			&ShiftBundleCodeLengthRule{MaxLength: 255},
			&ShiftBundleRequiredCountryRule{Message: "shift bundle needs this field"},
			&ShiftBundleAmountRangeRule{Min: 0.8, Max: 1830.0},
			&ShiftBundleMarginRateRangeRule{Min: 0.6, Max: 3673.6},
			&ShiftBundleBudgetRangeRule{Min: 5.2, Max: 2496.0},
		},
	}
}

// ShiftBundleStore keeps shift bundles by code.
type ShiftBundleStore interface {
	Find(code string) (*ShiftBundle, bool)
	Save(item *ShiftBundle)
	Remove(code string) bool
	List() []*ShiftBundle
}

// MemoryShiftBundleStore keeps records in memory, in the order they were first saved.
type MemoryShiftBundleStore struct {
	Items map[string]*ShiftBundle
	Order []string
}

var _ ShiftBundleStore = (*MemoryShiftBundleStore)(nil)

func (m *MemoryShiftBundleStore) Find(code string) (*ShiftBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftBundleStore) Save(item *ShiftBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftBundleStore) Remove(code string) bool {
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

func (m *MemoryShiftBundleStore) List() []*ShiftBundle {
	out := []*ShiftBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftBundleStore() ShiftBundleStore {
	return &MemoryShiftBundleStore{Items: map[string]*ShiftBundle{}, Order: []string{}}
}

// CachedShiftBundleStore serves reads from a short-lived cache in front of another store.
type CachedShiftBundleStore struct {
	Inner  ShiftBundleStore
	Cache  *cache.TTLCache[*ShiftBundle]
	Hits   int
	Misses int
}

var _ ShiftBundleStore = (*CachedShiftBundleStore)(nil)

func (c *CachedShiftBundleStore) Find(code string) (*ShiftBundle, bool) {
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

func (c *CachedShiftBundleStore) Save(item *ShiftBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftBundleStore) List() []*ShiftBundle {
	return c.Inner.List()
}

func NewCachedShiftBundleStore(inner ShiftBundleStore, ttl int, clockValue clock.Clock) ShiftBundleStore {
	return &CachedShiftBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftBundleQuery selects shift bundles. Empty fields match all.
type ShiftBundleQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (s *ShiftBundleQuery) Matches(item *ShiftBundle) bool {
	if s.Country != "" && text.Normalize(item.Country) != text.Normalize(s.Country) {
		return false
	}
	if item.Amount < s.MinAmount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftBundleQuery) Apply(items []*ShiftBundle) []*ShiftBundle {
	matched := collections.Filter(items, func(candidate *ShiftBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftBundles(store ShiftBundleStore, query *ShiftBundleQuery) []*ShiftBundle {
	return query.Apply(store.List())
}

// ShiftBundleStep is one step of the shift bundle calculation.
type ShiftBundleStep interface {
	Describe() string
	Adjust(item *ShiftBundle, value float64) float64
}

type CountryShiftBundleAdjuster struct {
	Factors map[string]float64
}

var _ ShiftBundleStep = (*CountryShiftBundleAdjuster)(nil)

func (c *CountryShiftBundleAdjuster) Describe() string {
	return "by country"
}

func (c *CountryShiftBundleAdjuster) Adjust(item *ShiftBundle, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapShiftBundleAdjuster struct {
	Cap float64
}

var _ ShiftBundleStep = (*CapShiftBundleAdjuster)(nil)

func (c *CapShiftBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftBundleAdjuster) Adjust(item *ShiftBundle, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedShiftBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftBundleStep = (*FlaggedShiftBundleAdjuster)(nil)

func (f *FlaggedShiftBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftBundleAdjuster) Adjust(item *ShiftBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingShiftBundleAdjuster struct {
	Step float64
}

var _ ShiftBundleStep = (*RoundingShiftBundleAdjuster)(nil)

func (r *RoundingShiftBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftBundleAdjuster) Adjust(item *ShiftBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShiftBundleEngine runs the shift bundle steps in order and keeps a trace of each.
type ShiftBundleEngine struct {
	Steps   []ShiftBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftBundleEngine) Evaluate(item *ShiftBundle) float64 {
	current := item.NetExposure()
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

func (s *ShiftBundleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftBundleEngine) EvaluateAll(items []*ShiftBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShiftBundleEngine(flagsValue *flags.Registry) *ShiftBundleEngine {
	return &ShiftBundleEngine{
		Steps: []ShiftBundleStep{
			&CountryShiftBundleAdjuster{Factors: map[string]float64{"retail": 1.23}},
			&CapShiftBundleAdjuster{Cap: 35735.0},
			&FlaggedShiftBundleAdjuster{Flags: flagsValue, Flag: "shift-bundle-scheduled", Percent: -7.9},
			&RoundingShiftBundleAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 96336.1,
	}
}

// ShiftBundleView how screens and exports show a shift bundle.
type ShiftBundleView struct {
	Code           string
	Title          string
	CountryText    string
	StoreIDText    string
	Source         string
	MarginRateText string
	FloorValue     string
	Budget         string
	Amount         string
	StatusLabel    string
}

func ToShiftBundleView(item *ShiftBundle) *ShiftBundleView {
	return &ShiftBundleView{
		Code:           text.Truncate(item.Code, 40),
		Title:          item.Title,
		CountryText:    item.Country,
		StoreIDText:    text.Truncate(item.StoreID, 64),
		Source:         item.Source,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		FloorValue:     strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Budget:         strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToShiftBundleViews(items []*ShiftBundle) []*ShiftBundleView {
	views := []*ShiftBundleView{}
	for _, item := range items {
		views = append(views, ToShiftBundleView(item))
	}
	return views
}

func SumShiftBundleView(view *ShiftBundleView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedMarginRate + parsedFloorValue + parsedBudget, nil
}

// ShiftBundleReport totals of shift bundles by country.
type ShiftBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftBundleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildShiftBundleReport(title string, items []*ShiftBundle, clockValue clock.Clock) *ShiftBundleReport {
	groups := collections.GroupBy(items, func(entry *ShiftBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShiftBundle) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ShiftBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftBundleDesk moves shift bundles through their life cycle and keeps a journal of what it did.
type ShiftBundleDesk struct {
	Store     ShiftBundleStore
	Validator *ShiftBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShiftBundleEngine
}

func (s *ShiftBundleDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftBundleDesk) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift bundle %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftBundleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShiftBundleDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift bundle %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftBundleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShiftBundleDesk) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shift bundle %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShiftBundleDesk) Scan(cutoff int) int {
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

func NewShiftBundleDesk(store ShiftBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ShiftBundleDesk {
	return &ShiftBundleDesk{
		Store:     store,
		Validator: DefaultShiftBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShiftBundleEngine(flagsValue),
	}
}

func MergeShiftBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyShiftBundle names the band a shift bundle score falls in.
func ClassifyShiftBundle(score float64) string {
	if score < 6.1 {
		return "medium"
	}
	if score < 25.0 {
		return "high"
	}
	if score < 59.8 {
		return "minimal"
	}
	if score < 87.8 {
		return "ok"
	}
	return "critical"
}

// NormalizeShiftBundleCode puts a shift bundle code in its canonical SB- form.
func NormalizeShiftBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}
