package group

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

// FacingProfileStatus where a facing profile is in its life cycle.
type FacingProfileStatus string

const (
	FacingProfileStatusCreated   FacingProfileStatus = "created"
	FacingProfileStatusValidated FacingProfileStatus = "validated"
	FacingProfileStatusPublished FacingProfileStatus = "published"
	FacingProfileStatusRetired   FacingProfileStatus = "retired"
)

// FacingProfile is a facing profile. Its code is unique within a tenant.
type FacingProfile struct {
	Code       string
	Label      string
	Unit       string
	GraceDays  int
	Cost       float64
	BasketSize int
	Category   string
	Locale     string
	Status     FacingProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingProfile) IsTerminal() bool {
	switch f.Status {
	case FacingProfileStatusRetired:
		return true
	}
	return false
}

func (f *FacingProfile) CanMoveTo(next FacingProfileStatus) bool {
	switch f.Status {
	case FacingProfileStatusCreated:
		return next == FacingProfileStatusPublished || next == FacingProfileStatusRetired
	case FacingProfileStatusValidated:
		return next == FacingProfileStatusRetired
	case FacingProfileStatusPublished:
		switch next {
		case FacingProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FacingProfile) MoveTo(next FacingProfileStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing profile %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingProfile) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FacingProfile) EffectiveLoad() float64 {
	return math.Round(f.Cost*float64(f.GraceDays)*100) / 100
}

func (f *FacingProfile) Copy() *FacingProfile {
	return &FacingProfile{
		Code:       f.Code,
		Label:      f.Label,
		Unit:       f.Unit,
		GraceDays:  f.GraceDays,
		Cost:       f.Cost,
		BasketSize: f.BasketSize,
		Category:   f.Category,
		Locale:     f.Locale,
		Status:     f.Status,
	}
}

func (f *FacingProfile) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFacingProfile starts a facing profile in status created.
func NewFacingProfile(code string, label string) *FacingProfile {
	return &FacingProfile{
		Code:       code,
		Label:      label,
		Unit:       "",
		GraceDays:  0,
		Cost:       0.0,
		BasketSize: 0,
		Category:   "",
		Locale:     "",
		Status:     FacingProfileStatusCreated,
	}
}

// FacingProfileRule is a rule a facing profile must pass. Check returns its problems, or none.
type FacingProfileRule interface {
	Check(item *FacingProfile) []string
}

type FacingProfileRequiredLabelRule struct {
	Message string
}

var _ FacingProfileRule = (*FacingProfileRequiredLabelRule)(nil)

func (f *FacingProfileRequiredLabelRule) Check(item *FacingProfile) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingProfileBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ FacingProfileRule = (*FacingProfileBasketSizeRangeRule)(nil)

func (f *FacingProfileBasketSizeRangeRule) Check(item *FacingProfile) []string {
	value := item.BasketSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingProfileGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ FacingProfileRule = (*FacingProfileGraceDaysRangeRule)(nil)

func (f *FacingProfileGraceDaysRangeRule) Check(item *FacingProfile) []string {
	value := item.GraceDays
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// FacingProfileValidator runs every rule of a facing profile.
type FacingProfileValidator struct {
	Rules []FacingProfileRule
}

func (f *FacingProfileValidator) Validate(item *FacingProfile) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingProfileValidator) RequireValid(item *FacingProfile) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingProfileValidator) ValidateAll(items []*FacingProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingProfileValidator() *FacingProfileValidator {
	return &FacingProfileValidator{
		Rules: []FacingProfileRule{
			&FacingProfileRequiredLabelRule{Message: "facing profile needs an entry"},
			&FacingProfileBasketSizeRangeRule{Min: 64, Max: 3600},
			&FacingProfileGraceDaysRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// FacingProfileStore keeps facing profiles by code.
type FacingProfileStore interface {
	Find(code string) (*FacingProfile, bool)
	Save(item *FacingProfile)
	Remove(code string) bool
	List() []*FacingProfile
}

// MemoryFacingProfileStore keeps records in memory, in the order they were first saved.
type MemoryFacingProfileStore struct {
	Items map[string]*FacingProfile
	Order []string
}

var _ FacingProfileStore = (*MemoryFacingProfileStore)(nil)

func (m *MemoryFacingProfileStore) Find(code string) (*FacingProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingProfileStore) Save(item *FacingProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingProfileStore) Remove(code string) bool {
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

func (m *MemoryFacingProfileStore) List() []*FacingProfile {
	out := []*FacingProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingProfileStore() FacingProfileStore {
	return &MemoryFacingProfileStore{Items: map[string]*FacingProfile{}, Order: []string{}}
}

// CachedFacingProfileStore serves reads from a short-lived cache in front of another store.
type CachedFacingProfileStore struct {
	Inner  FacingProfileStore
	Cache  *cache.TTLCache[*FacingProfile]
	Hits   int
	Misses int
}

var _ FacingProfileStore = (*CachedFacingProfileStore)(nil)

func (c *CachedFacingProfileStore) Find(code string) (*FacingProfile, bool) {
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

func (c *CachedFacingProfileStore) Save(item *FacingProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingProfileStore) List() []*FacingProfile {
	return c.Inner.List()
}

func NewCachedFacingProfileStore(inner FacingProfileStore, ttl int, clockValue clock.Clock) FacingProfileStore {
	return &CachedFacingProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingProfileQuery selects facing profiles. Empty fields match all.
type FacingProfileQuery struct {
	Unit          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (f *FacingProfileQuery) Matches(item *FacingProfile) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.BasketSize < f.MinBasketSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingProfileQuery) Apply(items []*FacingProfile) []*FacingProfile {
	matched := collections.Filter(items, func(candidate *FacingProfile) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingProfiles(store FacingProfileStore, query *FacingProfileQuery) []*FacingProfile {
	return query.Apply(store.List())
}

// FacingProfileStep is one step of the facing profile calculation.
type FacingProfileStep interface {
	Describe() string
	Adjust(item *FacingProfile, value float64) float64
}

type TieredFacingProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingProfileStep = (*TieredFacingProfileAdjuster)(nil)

func (tfpa *TieredFacingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfpa.Bounds))
}

func (tfpa *TieredFacingProfileAdjuster) Adjust(item *FacingProfile, value float64) float64 {
	for index := range len(tfpa.Bounds) {
		if value <= tfpa.Bounds[index] && index < len(tfpa.Rates) {
			return value * tfpa.Rates[index]
		}
	}
	return value
}

type PercentFacingProfileAdjuster struct {
	Percent float64
}

var _ FacingProfileStep = (*PercentFacingProfileAdjuster)(nil)

func (p *PercentFacingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingProfileAdjuster) Adjust(item *FacingProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapFacingProfileAdjuster struct {
	Cap float64
}

var _ FacingProfileStep = (*CapFacingProfileAdjuster)(nil)

func (c *CapFacingProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingProfileAdjuster) Adjust(item *FacingProfile, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFacingProfileAdjuster struct {
	Step float64
}

var _ FacingProfileStep = (*RoundingFacingProfileAdjuster)(nil)

func (r *RoundingFacingProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingProfileAdjuster) Adjust(item *FacingProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitFacingProfileAdjuster struct {
	Factors map[string]float64
}

var _ FacingProfileStep = (*UnitFacingProfileAdjuster)(nil)

func (u *UnitFacingProfileAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitFacingProfileAdjuster) Adjust(item *FacingProfile, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFacingProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingProfileStep = (*FlaggedFacingProfileAdjuster)(nil)

func (f *FlaggedFacingProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingProfileAdjuster) Adjust(item *FacingProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FacingProfileEngine runs the facing profile steps in order and keeps a trace of each.
type FacingProfileEngine struct {
	Steps   []FacingProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingProfileEngine) Compute(item *FacingProfile) float64 {
	current := item.EffectiveLoad()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FacingProfileEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingProfileEngine) EvaluateAll(items []*FacingProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingProfileEngine(flagsValue *flags.Registry) *FacingProfileEngine {
	return &FacingProfileEngine{
		Steps: []FacingProfileStep{
			&TieredFacingProfileAdjuster{
				Bounds: []float64{3435.0, 4067.0, 6126.0},
				Rates:  []float64{0.93, 1.09, 1.06},
			},
			&PercentFacingProfileAdjuster{Percent: -2.2},
			&CapFacingProfileAdjuster{Cap: 42852.0},
			&RoundingFacingProfileAdjuster{Step: 0.05},
			&UnitFacingProfileAdjuster{Factors: map[string]float64{"west": 1.2, "north": 1.3, "retail": 0.85}},
			&FlaggedFacingProfileAdjuster{Flags: flagsValue, Flag: "facing-profile-manual", Percent: -9.3},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 27079.1,
	}
}

// FacingProfileView how screens and exports show a facing profile.
type FacingProfileView struct {
	CodeText      string
	LabelText     string
	UnitText      string
	GraceDaysText string
	Cost          string
	BasketSize    string
	Category      string
	Locale        string
	StatusLabel   string
}

func ToFacingProfileView(item *FacingProfile) *FacingProfileView {
	return &FacingProfileView{
		CodeText:      item.Code,
		LabelText:     text.Truncate(item.Label, 80),
		UnitText:      item.Unit,
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		BasketSize:    strconv.Itoa(item.BasketSize),
		Category:      item.Category,
		Locale:        item.Locale,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFacingProfileViews(items []*FacingProfile) []*FacingProfileView {
	views := []*FacingProfileView{}
	for _, item := range items {
		views = append(views, ToFacingProfileView(item))
	}
	return views
}

func SumFacingProfileView(view *FacingProfileView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedGraceDays) + parsedCost + float64(parsedBasketSize), nil
}

// FacingProfileReport totals of facing profiles by unit.
type FacingProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingProfileReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingProfileReport(title string, items []*FacingProfile, clockValue clock.Clock) *FacingProfileReport {
	groups := collections.GroupBy(items, func(entry *FacingProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingProfile) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingProfileService moves facing profiles through their life cycle and keeps a journal of what it did.
type FacingProfileService struct {
	Store     FacingProfileStore
	Validator *FacingProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingProfileEngine
}

func (f *FacingProfileService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingProfileService) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing profile %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingProfileStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *FacingProfileService) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing profile %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingProfileStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *FacingProfileService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing profile %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingProfileService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingProfileService(store FacingProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingProfileService {
	return &FacingProfileService{
		Store:     store,
		Validator: DefaultFacingProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingProfileEngine(flagsValue),
	}
}

// FacingProfileBudgetFit counts how many amounts fit in a budget of 95001.0, in order.
func FacingProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95001.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func FacingProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func FacingProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeFacingProfileCode puts a facing profile code in its canonical FP- form.
func NormalizeFacingProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FP-") {
		return clean
	}
	return fmt.Sprintf("FP-%v", strings.ReplaceAll(clean, " ", "-"))
}
