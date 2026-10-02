package segment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneProfileStatus where a price zone profile is in its life cycle.
type PriceZoneProfileStatus string

const (
	PriceZoneProfileStatusNew     PriceZoneProfileStatus = "new"
	PriceZoneProfileStatusQueued  PriceZoneProfileStatus = "queued"
	PriceZoneProfileStatusRunning PriceZoneProfileStatus = "running"
	PriceZoneProfileStatusDone    PriceZoneProfileStatus = "done"
	PriceZoneProfileStatusFailed  PriceZoneProfileStatus = "failed"
)

// PriceZoneProfile is one price zone profile, with what the planners need to act on it.
type PriceZoneProfile struct {
	Code    string
	Title   string
	OwnerID string
	Tags    []string
	Brand   string
	Visible bool
	Rate    float64
	Status  PriceZoneProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneProfile) IsTerminal() bool {
	switch p.Status {
	case PriceZoneProfileStatusFailed:
		return true
	}
	return false
}

func (p *PriceZoneProfile) CanMoveTo(next PriceZoneProfileStatus) bool {
	switch p.Status {
	case PriceZoneProfileStatusNew:
		return next == PriceZoneProfileStatusRunning || next == PriceZoneProfileStatusFailed
	case PriceZoneProfileStatusQueued:
		switch next {
		case PriceZoneProfileStatusRunning, PriceZoneProfileStatusDone:
			return true
		}
		return false
	case PriceZoneProfileStatusRunning:
		switch next {
		case PriceZoneProfileStatusDone:
			return true
		}
		return false
	case PriceZoneProfileStatusDone:
		return next == PriceZoneProfileStatusFailed
	}
	return false
}

func (p *PriceZoneProfile) MoveTo(next PriceZoneProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneProfile) Label() string {
	return fmt.Sprintf("%v %v", "price zone profile", p.Code)
}

func (p *PriceZoneProfile) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceZoneProfile) MeasuredValue() float64 {
	return p.Rate
}

func (p *PriceZoneProfile) Copy() *PriceZoneProfile {
	return &PriceZoneProfile{
		Code:    p.Code,
		Title:   p.Title,
		OwnerID: p.OwnerID,
		Tags:    p.Tags,
		Brand:   p.Brand,
		Visible: p.Visible,
		Rate:    p.Rate,
		Status:  p.Status,
	}
}

func (p *PriceZoneProfile) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceZoneProfile starts a price zone profile in status new.
func NewPriceZoneProfile(code string, title string) *PriceZoneProfile {
	return &PriceZoneProfile{
		Code:    code,
		Title:   title,
		OwnerID: "",
		Tags:    []string{},
		Brand:   "",
		Visible: false,
		Rate:    0.0,
		Status:  PriceZoneProfileStatusNew,
	}
}

// PriceZoneProfileRule is a rule a price zone profile must pass. Check returns its problems, or none.
type PriceZoneProfileRule interface {
	Check(item *PriceZoneProfile) []string
}

type PriceZoneProfileTitleLengthRule struct {
	MaxLength int
}

var _ PriceZoneProfileRule = (*PriceZoneProfileTitleLengthRule)(nil)

func (p *PriceZoneProfileTitleLengthRule) Check(item *PriceZoneProfile) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneProfileRequiredBrandRule struct {
	Message string
}

var _ PriceZoneProfileRule = (*PriceZoneProfileRequiredBrandRule)(nil)

func (p *PriceZoneProfileRequiredBrandRule) Check(item *PriceZoneProfile) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneProfileRateRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneProfileRule = (*PriceZoneProfileRateRangeRule)(nil)

func (p *PriceZoneProfileRateRangeRule) Check(item *PriceZoneProfile) []string {
	value := item.Rate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceZoneProfileAllowedOwnerIDRule struct {
	Allowed []string
}

var _ PriceZoneProfileRule = (*PriceZoneProfileAllowedOwnerIDRule)(nil)

func (p *PriceZoneProfileAllowedOwnerIDRule) Check(item *PriceZoneProfile) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is above maximum", item.OwnerID)}
	}
	return []string{}
}

// PriceZoneProfileValidator runs every rule of a price zone profile.
type PriceZoneProfileValidator struct {
	Rules []PriceZoneProfileRule
}

func (p *PriceZoneProfileValidator) Validate(item *PriceZoneProfile) []string {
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

func (p *PriceZoneProfileValidator) RequireValid(item *PriceZoneProfile) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneProfileValidator) ValidateAll(items []*PriceZoneProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneProfileValidator() *PriceZoneProfileValidator {
	return &PriceZoneProfileValidator{
		Rules: []PriceZoneProfileRule{
			&PriceZoneProfileTitleLengthRule{MaxLength: 3600},
			&PriceZoneProfileRequiredBrandRule{Message: "price zone profile needs an entry"},
			&PriceZoneProfileRateRangeRule{Min: 6.3, Max: 1740.0},
			&PriceZoneProfileAllowedOwnerIDRule{Allowed: []string{"batched", "weighted"}},
		},
	}
}

// PriceZoneProfileStore keeps price zone profiles by code.
type PriceZoneProfileStore interface {
	Find(code string) (*PriceZoneProfile, bool)
	Save(item *PriceZoneProfile)
	Remove(code string) bool
	List() []*PriceZoneProfile
}

// MemoryPriceZoneProfileStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneProfileStore struct {
	Items map[string]*PriceZoneProfile
	Order []string
}

var _ PriceZoneProfileStore = (*MemoryPriceZoneProfileStore)(nil)

func (m *MemoryPriceZoneProfileStore) Find(code string) (*PriceZoneProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneProfileStore) Save(item *PriceZoneProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneProfileStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneProfileStore) List() []*PriceZoneProfile {
	out := []*PriceZoneProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneProfileStore() PriceZoneProfileStore {
	return &MemoryPriceZoneProfileStore{Items: map[string]*PriceZoneProfile{}, Order: []string{}}
}

// CachedPriceZoneProfileStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneProfileStore struct {
	Inner  PriceZoneProfileStore
	Cache  *cache.TTLCache[*PriceZoneProfile]
	Hits   int
	Misses int
}

var _ PriceZoneProfileStore = (*CachedPriceZoneProfileStore)(nil)

func (c *CachedPriceZoneProfileStore) Find(code string) (*PriceZoneProfile, bool) {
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

func (c *CachedPriceZoneProfileStore) Save(item *PriceZoneProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneProfileStore) List() []*PriceZoneProfile {
	return c.Inner.List()
}

func NewCachedPriceZoneProfileStore(inner PriceZoneProfileStore, ttl int, clockValue clock.Clock) PriceZoneProfileStore {
	return &CachedPriceZoneProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneProfileQuery selects price zone profiles. Empty fields match all.
type PriceZoneProfileQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PriceZoneProfileQuery) Matches(item *PriceZoneProfile) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneProfileQuery) Apply(items []*PriceZoneProfile) []*PriceZoneProfile {
	matched := collections.Filter(items, func(candidate *PriceZoneProfile) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneProfiles(store PriceZoneProfileStore, query *PriceZoneProfileQuery) []*PriceZoneProfile {
	return query.Apply(store.List())
}

// PriceZoneProfileModifier is one step of the price zone profile calculation.
type PriceZoneProfileModifier interface {
	Describe() string
	Adjust(item *PriceZoneProfile, value float64) float64
}

type RoundingPriceZoneProfileAdjuster struct {
	Step float64
}

var _ PriceZoneProfileModifier = (*RoundingPriceZoneProfileAdjuster)(nil)

func (r *RoundingPriceZoneProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneProfileAdjuster) Adjust(item *PriceZoneProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPriceZoneProfileAdjuster struct {
	Minimum float64
}

var _ PriceZoneProfileModifier = (*MinimumPriceZoneProfileAdjuster)(nil)

func (m *MinimumPriceZoneProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneProfileAdjuster) Adjust(item *PriceZoneProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPriceZoneProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneProfileModifier = (*TieredPriceZoneProfileAdjuster)(nil)

func (tpzpa *TieredPriceZoneProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzpa.Bounds))
}

func (tpzpa *TieredPriceZoneProfileAdjuster) Adjust(item *PriceZoneProfile, value float64) float64 {
	for index := range len(tpzpa.Bounds) {
		if value <= tpzpa.Bounds[index] && index < len(tpzpa.Rates) {
			return value * tpzpa.Rates[index]
		}
	}
	return value
}

type TitlePriceZoneProfileAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneProfileModifier = (*TitlePriceZoneProfileAdjuster)(nil)

func (tpzpa *TitlePriceZoneProfileAdjuster) Describe() string {
	return "by title"
}

func (tpzpa *TitlePriceZoneProfileAdjuster) Adjust(item *PriceZoneProfile, value float64) float64 {
	factor, ok := tpzpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPriceZoneProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneProfileModifier = (*FlaggedPriceZoneProfileAdjuster)(nil)

func (f *FlaggedPriceZoneProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneProfileAdjuster) Adjust(item *PriceZoneProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PriceZoneProfileEngine runs the price zone profile steps in order and keeps a trace of each.
type PriceZoneProfileEngine struct {
	Steps   []PriceZoneProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneProfileEngine) Compute(item *PriceZoneProfile) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceZoneProfileEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneProfileEngine) EvaluateAll(items []*PriceZoneProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneProfileEngine(flagsValue *flags.Registry) *PriceZoneProfileEngine {
	return &PriceZoneProfileEngine{
		Steps: []PriceZoneProfileModifier{
			&RoundingPriceZoneProfileAdjuster{Step: 0.05},
			&MinimumPriceZoneProfileAdjuster{Minimum: 49.5},
			&TieredPriceZoneProfileAdjuster{
				Bounds: []float64{121.0, 1463.0, 6353.0},
				Rates:  []float64{0.88, 1.16, 0.93},
			},
			&TitlePriceZoneProfileAdjuster{Factors: map[string]float64{"retail": 1.01}},
			&FlaggedPriceZoneProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "price-zone-profile-seasonal",
				Percent: 7.3,
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 11642.5,
	}
}

// PriceZoneProfileView how screens and exports show a price zone profile.
type PriceZoneProfileView struct {
	Code        string
	Title       string
	OwnerID     string
	Brand       string
	Visible     string
	Rate        string
	StatusLabel string
}

func ToPriceZoneProfileView(item *PriceZoneProfile) *PriceZoneProfileView {
	return &PriceZoneProfileView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 80),
		OwnerID:     text.Truncate(item.OwnerID, 80),
		Brand:       item.Brand,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneProfileViews(items []*PriceZoneProfile) []*PriceZoneProfileView {
	views := []*PriceZoneProfileView{}
	for _, item := range items {
		views = append(views, ToPriceZoneProfileView(item))
	}
	return views
}

func SumPriceZoneProfileView(view *PriceZoneProfileView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedRate, nil
}

// PriceZoneProfileDesk moves price zone profiles through their life cycle and keeps a journal of what it did.
type PriceZoneProfileDesk struct {
	Store     PriceZoneProfileStore
	Validator *PriceZoneProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneProfileEngine
}

func (p *PriceZoneProfileDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneProfileDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone profile %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneProfileStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PriceZoneProfileDesk) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone profile %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneProfileStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PriceZoneProfileDesk) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone profile %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneProfileDesk) Sweep(cutoff int) int {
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

func NewPriceZoneProfileDesk(store PriceZoneProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceZoneProfileDesk {
	return &PriceZoneProfileDesk{
		Store:     store,
		Validator: DefaultPriceZoneProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneProfileEngine(flagsValue),
	}
}

// PriceZoneProfileBudgetFit counts how many amounts fit in a budget of 82109.0, in order.
func PriceZoneProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82109.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PriceZoneProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.15
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PriceZoneProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
