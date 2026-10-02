package listingdraft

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

// ScheduledListingBaselineStatus where a scheduled listing baseline is in its life cycle.
type ScheduledListingBaselineStatus string

const (
	ScheduledListingBaselineStatusProposed  ScheduledListingBaselineStatus = "proposed"
	ScheduledListingBaselineStatusApproved  ScheduledListingBaselineStatus = "approved"
	ScheduledListingBaselineStatusRejected  ScheduledListingBaselineStatus = "rejected"
	ScheduledListingBaselineStatusWithdrawn ScheduledListingBaselineStatus = "withdrawn"
)

// ScheduledListingBaseline is a scheduled listing baseline as the listing team keeps it.
type ScheduledListingBaseline struct {
	Code         string
	Label        string
	Maximum      float64
	StoreID      string
	VendorID     string
	PackSize     int
	Channel      string
	ContactEmail string
	Archived     bool
	UnitPrice    float64
	Ratio        float64
	Status       ScheduledListingBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledListingBaseline) IsTerminal() bool {
	switch s.Status {
	case ScheduledListingBaselineStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScheduledListingBaseline) CanMoveTo(next ScheduledListingBaselineStatus) bool {
	switch s.Status {
	case ScheduledListingBaselineStatusProposed:
		return next == ScheduledListingBaselineStatusWithdrawn
	case ScheduledListingBaselineStatusApproved:
		return next == ScheduledListingBaselineStatusRejected || next == ScheduledListingBaselineStatusWithdrawn
	case ScheduledListingBaselineStatusRejected:
		switch next {
		case ScheduledListingBaselineStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledListingBaseline) MoveTo(next ScheduledListingBaselineStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled listing baseline %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledListingBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ScheduledListingBaseline) ProjectedTotal() float64 {
	return math.Round(float64(s.PackSize)*s.Maximum*100) / 100
}

func (s *ScheduledListingBaseline) Copy() *ScheduledListingBaseline {
	return &ScheduledListingBaseline{
		Code:         s.Code,
		Label:        s.Label,
		Maximum:      s.Maximum,
		StoreID:      s.StoreID,
		VendorID:     s.VendorID,
		PackSize:     s.PackSize,
		Channel:      s.Channel,
		ContactEmail: s.ContactEmail,
		Archived:     s.Archived,
		UnitPrice:    s.UnitPrice,
		Ratio:        s.Ratio,
		Status:       s.Status,
	}
}

func (s *ScheduledListingBaseline) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewScheduledListingBaseline starts a scheduled listing baseline in status proposed.
func NewScheduledListingBaseline(code string, label string) *ScheduledListingBaseline {
	return &ScheduledListingBaseline{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		StoreID:      "",
		VendorID:     "",
		PackSize:     0,
		Channel:      "",
		ContactEmail: "",
		Archived:     false,
		UnitPrice:    0.0,
		Ratio:        0.0,
		Status:       ScheduledListingBaselineStatusProposed,
	}
}

// ScheduledListingBaselineRule is a rule a scheduled listing baseline must pass. Check returns its problems,
// or none.
type ScheduledListingBaselineRule interface {
	Check(item *ScheduledListingBaseline) []string
}

type ScheduledListingBaselineUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledListingBaselineRule = (*ScheduledListingBaselineUnitPriceRangeRule)(nil)

func (s *ScheduledListingBaselineUnitPriceRangeRule) Check(item *ScheduledListingBaseline) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledListingBaselineCodePrefixRule struct {
	Prefix string
}

var _ ScheduledListingBaselineRule = (*ScheduledListingBaselineCodePrefixRule)(nil)

func (s *ScheduledListingBaselineCodePrefixRule) Check(item *ScheduledListingBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledListingBaselineMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledListingBaselineRule = (*ScheduledListingBaselineMaximumRangeRule)(nil)

func (s *ScheduledListingBaselineMaximumRangeRule) Check(item *ScheduledListingBaseline) []string {
	value := item.Maximum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, s.Max))
	}
	return problems
}

// ScheduledListingBaselineValidator runs every rule of a scheduled listing baseline.
type ScheduledListingBaselineValidator struct {
	Rules []ScheduledListingBaselineRule
}

func (s *ScheduledListingBaselineValidator) Validate(item *ScheduledListingBaseline) []string {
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

func (s *ScheduledListingBaselineValidator) RequireValid(item *ScheduledListingBaseline) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledListingBaselineValidator) ValidateAll(items []*ScheduledListingBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledListingBaselineValidator() *ScheduledListingBaselineValidator {
	return &ScheduledListingBaselineValidator{
		Rules: []ScheduledListingBaselineRule{
			&ScheduledListingBaselineUnitPriceRangeRule{Min: 8.9, Max: 3171.6},
			&ScheduledListingBaselineCodePrefixRule{Prefix: "Q"},
			&ScheduledListingBaselineMaximumRangeRule{Min: 9.2, Max: 2405.1},
		},
	}
}

// ScheduledListingBaselineStore keeps scheduled listing baselines by code.
type ScheduledListingBaselineStore interface {
	Find(code string) (*ScheduledListingBaseline, bool)
	Save(item *ScheduledListingBaseline)
	Remove(code string) bool
	List() []*ScheduledListingBaseline
}

// MemoryScheduledListingBaselineStore keeps records in memory, in the order they were first saved.
type MemoryScheduledListingBaselineStore struct {
	Items map[string]*ScheduledListingBaseline
	Order []string
}

var _ ScheduledListingBaselineStore = (*MemoryScheduledListingBaselineStore)(nil)

func (m *MemoryScheduledListingBaselineStore) Find(code string) (*ScheduledListingBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledListingBaselineStore) Save(item *ScheduledListingBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledListingBaselineStore) Remove(code string) bool {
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

func (m *MemoryScheduledListingBaselineStore) List() []*ScheduledListingBaseline {
	out := []*ScheduledListingBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledListingBaselineStore() ScheduledListingBaselineStore {
	return &MemoryScheduledListingBaselineStore{
		Items: map[string]*ScheduledListingBaseline{},
		Order: []string{},
	}
}

// CachedScheduledListingBaselineStore serves reads from a short-lived cache in front of another store.
type CachedScheduledListingBaselineStore struct {
	Inner  ScheduledListingBaselineStore
	Cache  *cache.TTLCache[*ScheduledListingBaseline]
	Hits   int
	Misses int
}

var _ ScheduledListingBaselineStore = (*CachedScheduledListingBaselineStore)(nil)

func (c *CachedScheduledListingBaselineStore) Find(code string) (*ScheduledListingBaseline, bool) {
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

func (c *CachedScheduledListingBaselineStore) Save(item *ScheduledListingBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledListingBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledListingBaselineStore) List() []*ScheduledListingBaseline {
	return c.Inner.List()
}

func NewCachedScheduledListingBaselineStore(inner ScheduledListingBaselineStore, ttl int, clockValue clock.Clock) ScheduledListingBaselineStore {
	return &CachedScheduledListingBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledListingBaseline](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledListingBaselineQuery selects scheduled listing baselines. Empty fields match all.
type ScheduledListingBaselineQuery struct {
	Channel     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *ScheduledListingBaselineQuery) Matches(item *ScheduledListingBaseline) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledListingBaselineQuery) Apply(items []*ScheduledListingBaseline) []*ScheduledListingBaseline {
	matched := collections.Filter(items, func(candidate *ScheduledListingBaseline) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledListingBaselines(store ScheduledListingBaselineStore, query *ScheduledListingBaselineQuery) []*ScheduledListingBaseline {
	return query.Apply(store.List())
}

// ScheduledListingBaselineAdjuster is one step of the scheduled listing baseline calculation.
type ScheduledListingBaselineAdjuster interface {
	Describe() string
	Adjust(item *ScheduledListingBaseline, value float64) float64
}

type ChannelScheduledListingBaselineAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledListingBaselineAdjuster = (*ChannelScheduledListingBaselineAdjuster)(nil)

func (c *ChannelScheduledListingBaselineAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelScheduledListingBaselineAdjuster) Adjust(item *ScheduledListingBaseline, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapScheduledListingBaselineAdjuster struct {
	Cap float64
}

var _ ScheduledListingBaselineAdjuster = (*CapScheduledListingBaselineAdjuster)(nil)

func (c *CapScheduledListingBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledListingBaselineAdjuster) Adjust(item *ScheduledListingBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type ScheduledListingBaselineMaximumOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledListingBaselineAdjuster = (*ScheduledListingBaselineMaximumOffsetAdjuster)(nil)

func (s *ScheduledListingBaselineMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", s.Weight)
}

func (s *ScheduledListingBaselineMaximumOffsetAdjuster) Adjust(item *ScheduledListingBaseline, value float64) float64 {
	return value + item.Maximum*s.Weight
}

type TieredScheduledListingBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledListingBaselineAdjuster = (*TieredScheduledListingBaselineAdjuster)(nil)

func (tslba *TieredScheduledListingBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tslba.Bounds))
}

func (tslba *TieredScheduledListingBaselineAdjuster) Adjust(item *ScheduledListingBaseline, value float64) float64 {
	for index := range len(tslba.Bounds) {
		if value <= tslba.Bounds[index] && index < len(tslba.Rates) {
			return value * tslba.Rates[index]
		}
	}
	return value
}

type MinimumScheduledListingBaselineAdjuster struct {
	Minimum float64
}

var _ ScheduledListingBaselineAdjuster = (*MinimumScheduledListingBaselineAdjuster)(nil)

func (m *MinimumScheduledListingBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledListingBaselineAdjuster) Adjust(item *ScheduledListingBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingScheduledListingBaselineAdjuster struct {
	Step float64
}

var _ ScheduledListingBaselineAdjuster = (*RoundingScheduledListingBaselineAdjuster)(nil)

func (r *RoundingScheduledListingBaselineAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledListingBaselineAdjuster) Adjust(item *ScheduledListingBaseline, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScheduledListingBaselineEngine runs the scheduled listing baseline steps in order and keeps a trace of
// each.
type ScheduledListingBaselineEngine struct {
	Steps   []ScheduledListingBaselineAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledListingBaselineEngine) Compute(item *ScheduledListingBaseline) float64 {
	current := item.ProjectedTotal()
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

func (s *ScheduledListingBaselineEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledListingBaselineEngine) EvaluateAll(items []*ScheduledListingBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledListingBaselineEngine() *ScheduledListingBaselineEngine {
	return &ScheduledListingBaselineEngine{
		Steps: []ScheduledListingBaselineAdjuster{
			&ChannelScheduledListingBaselineAdjuster{
				Factors: map[string]float64{"east": 0.81, "west": 0.94, "south": 1.05},
			},
			&CapScheduledListingBaselineAdjuster{Cap: 23724.0},
			&ScheduledListingBaselineMaximumOffsetAdjuster{Weight: 0.74},
			&TieredScheduledListingBaselineAdjuster{
				Bounds: []float64{3971.0, 9824.0},
				Rates:  []float64{1.09, 0.89},
			},
			&MinimumScheduledListingBaselineAdjuster{Minimum: 12.1},
			&RoundingScheduledListingBaselineAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 60977.4,
	}
}

// ScheduledListingBaselineView how screens and exports show a scheduled listing baseline.
type ScheduledListingBaselineView struct {
	Code         string
	LabelText    string
	Maximum      string
	StoreID      string
	VendorIDText string
	PackSizeText string
	Channel      string
	ContactEmail string
	ArchivedText string
	UnitPrice    string
	RatioText    string
	StatusLabel  string
}

func ToScheduledListingBaselineView(item *ScheduledListingBaseline) *ScheduledListingBaselineView {
	return &ScheduledListingBaselineView{
		Code:         item.Code,
		LabelText:    item.Label,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StoreID:      text.Truncate(item.StoreID, 64),
		VendorIDText: text.Truncate(item.VendorID, 120),
		PackSizeText: strconv.Itoa(item.PackSize),
		Channel:      item.Channel,
		ContactEmail: text.Truncate(item.ContactEmail, 80),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledListingBaselineViews(items []*ScheduledListingBaseline) []*ScheduledListingBaselineView {
	views := []*ScheduledListingBaselineView{}
	for _, item := range items {
		views = append(views, ToScheduledListingBaselineView(item))
	}
	return views
}

func SumScheduledListingBaselineView(view *ScheduledListingBaselineView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMaximum + float64(parsedPackSize) + parsedUnitPrice, nil
}

// ScheduledListingBaselineReport totals of scheduled listing baselines by channel.
type ScheduledListingBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledListingBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledListingBaselineReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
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

func BuildScheduledListingBaselineReport(title string, items []*ScheduledListingBaseline, clockValue clock.Clock) *ScheduledListingBaselineReport {
	groups := collections.GroupBy(items, func(entry *ScheduledListingBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledListingBaseline) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledListingBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledListingBaselineManager moves scheduled listing baselines through their life cycle and keeps a
// journal of what it did.
type ScheduledListingBaselineManager struct {
	Store     ScheduledListingBaselineStore
	Validator *ScheduledListingBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledListingBaselineEngine
}

func (s *ScheduledListingBaselineManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledListingBaselineManager) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled listing baseline %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledListingBaselineStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ScheduledListingBaselineManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled listing baseline %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledListingBaselineStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ScheduledListingBaselineManager) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled listing baseline %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledListingBaselineManager) ReviewStale(cutoff int) int {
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

func NewScheduledListingBaselineManager(store ScheduledListingBaselineStore, clockValue clock.Clock) *ScheduledListingBaselineManager {
	return &ScheduledListingBaselineManager{
		Store:     store,
		Validator: DefaultScheduledListingBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledListingBaselineEngine(),
	}
}

func ScheduledListingBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeScheduledListingBaselineCode puts a scheduled listing baseline code in its canonical SLB- form.
func NormalizeScheduledListingBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SLB-") {
		return clean
	}
	return fmt.Sprintf("SLB-%v", strings.ReplaceAll(clean, " ", "-"))
}
