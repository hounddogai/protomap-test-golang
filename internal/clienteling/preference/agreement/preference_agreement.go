// Package agreement holds the preference agreement records of clienteling's preference work, and the rules,
// stores, and calculations around them.
package agreement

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

// PreferenceAgreementStatus where a preference agreement is in its life cycle.
type PreferenceAgreementStatus string

const (
	PreferenceAgreementStatusRequested PreferenceAgreementStatus = "requested"
	PreferenceAgreementStatusGranted   PreferenceAgreementStatus = "granted"
	PreferenceAgreementStatusRevoked   PreferenceAgreementStatus = "revoked"
	PreferenceAgreementStatusExpired   PreferenceAgreementStatus = "expired"
)

// PreferenceAgreement is a preference agreement as the preference team keeps it.
type PreferenceAgreement struct {
	Code       string
	Title      string
	Sequence   int
	Label      string
	Category   string
	Budget     float64
	UnitPrice  float64
	Segment    string
	Visible    bool
	Discount   float64
	MarginRate float64
	Status     PreferenceAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceAgreement) IsTerminal() bool {
	switch p.Status {
	case PreferenceAgreementStatusExpired:
		return true
	}
	return false
}

func (p *PreferenceAgreement) CanMoveTo(next PreferenceAgreementStatus) bool {
	switch p.Status {
	case PreferenceAgreementStatusRequested:
		return next == PreferenceAgreementStatusRevoked || next == PreferenceAgreementStatusExpired
	case PreferenceAgreementStatusGranted:
		return next == PreferenceAgreementStatusExpired
	case PreferenceAgreementStatusRevoked:
		return next == PreferenceAgreementStatusExpired
	}
	return false
}

func (p *PreferenceAgreement) MoveTo(next PreferenceAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PreferenceAgreement) WeightedExposure() float64 {
	return math.Round((p.MarginRate+p.Discount)*100) / 100
}

func (p *PreferenceAgreement) Copy() *PreferenceAgreement {
	return &PreferenceAgreement{
		Code:       p.Code,
		Title:      p.Title,
		Sequence:   p.Sequence,
		Label:      p.Label,
		Category:   p.Category,
		Budget:     p.Budget,
		UnitPrice:  p.UnitPrice,
		Segment:    p.Segment,
		Visible:    p.Visible,
		Discount:   p.Discount,
		MarginRate: p.MarginRate,
		Status:     p.Status,
	}
}

func (p *PreferenceAgreement) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPreferenceAgreement starts a preference agreement in status requested.
func NewPreferenceAgreement(code string, title string) *PreferenceAgreement {
	return &PreferenceAgreement{
		Code:       code,
		Title:      title,
		Sequence:   0,
		Label:      "",
		Category:   "",
		Budget:     0.0,
		UnitPrice:  0.0,
		Segment:    "",
		Visible:    false,
		Discount:   0.0,
		MarginRate: 0.0,
		Status:     PreferenceAgreementStatusRequested,
	}
}

// PreferenceAgreementRule is a rule a preference agreement must pass. Check returns its problems, or none.
type PreferenceAgreementRule interface {
	Check(item *PreferenceAgreement) []string
}

type PreferenceAgreementRequiredCategoryRule struct {
	Message string
}

var _ PreferenceAgreementRule = (*PreferenceAgreementRequiredCategoryRule)(nil)

func (p *PreferenceAgreementRequiredCategoryRule) Check(item *PreferenceAgreement) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceAgreementCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceAgreementRule = (*PreferenceAgreementCodeLengthRule)(nil)

func (p *PreferenceAgreementCodeLengthRule) Check(item *PreferenceAgreement) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceAgreementSequenceRangeRule struct {
	Min int
	Max int
}

var _ PreferenceAgreementRule = (*PreferenceAgreementSequenceRangeRule)(nil)

func (p *PreferenceAgreementSequenceRangeRule) Check(item *PreferenceAgreement) []string {
	value := item.Sequence
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceAgreementCodePrefixRule struct {
	Prefix string
}

var _ PreferenceAgreementRule = (*PreferenceAgreementCodePrefixRule)(nil)

func (p *PreferenceAgreementCodePrefixRule) Check(item *PreferenceAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PreferenceAgreementTitleLengthRule struct {
	MaxLength int
}

var _ PreferenceAgreementRule = (*PreferenceAgreementTitleLengthRule)(nil)

func (p *PreferenceAgreementTitleLengthRule) Check(item *PreferenceAgreement) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceAgreementValidator runs every rule of a preference agreement.
type PreferenceAgreementValidator struct {
	Rules []PreferenceAgreementRule
}

func (p *PreferenceAgreementValidator) Validate(item *PreferenceAgreement) []string {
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

func (p *PreferenceAgreementValidator) RequireValid(item *PreferenceAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceAgreementValidator) ValidateAll(items []*PreferenceAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceAgreementValidator() *PreferenceAgreementValidator {
	return &PreferenceAgreementValidator{
		Rules: []PreferenceAgreementRule{
			&PreferenceAgreementRequiredCategoryRule{Message: "preference agreement needs an entry"},
			&PreferenceAgreementCodeLengthRule{MaxLength: 16},
			&PreferenceAgreementSequenceRangeRule{Min: 32, Max: 86400},
			&PreferenceAgreementCodePrefixRule{Prefix: "OPS"},
			&PreferenceAgreementTitleLengthRule{MaxLength: 32},
		},
	}
}

// PreferenceAgreementStore keeps preference agreements by code.
type PreferenceAgreementStore interface {
	Find(code string) (*PreferenceAgreement, bool)
	Save(item *PreferenceAgreement)
	Remove(code string) bool
	List() []*PreferenceAgreement
}

// MemoryPreferenceAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceAgreementStore struct {
	Items map[string]*PreferenceAgreement
	Order []string
}

var _ PreferenceAgreementStore = (*MemoryPreferenceAgreementStore)(nil)

func (m *MemoryPreferenceAgreementStore) Find(code string) (*PreferenceAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceAgreementStore) Save(item *PreferenceAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceAgreementStore) Remove(code string) bool {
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

func (m *MemoryPreferenceAgreementStore) List() []*PreferenceAgreement {
	out := []*PreferenceAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceAgreementStore() PreferenceAgreementStore {
	return &MemoryPreferenceAgreementStore{Items: map[string]*PreferenceAgreement{}, Order: []string{}}
}

// CachedPreferenceAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceAgreementStore struct {
	Inner  PreferenceAgreementStore
	Cache  *cache.TTLCache[*PreferenceAgreement]
	Hits   int
	Misses int
}

var _ PreferenceAgreementStore = (*CachedPreferenceAgreementStore)(nil)

func (c *CachedPreferenceAgreementStore) Find(code string) (*PreferenceAgreement, bool) {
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

func (c *CachedPreferenceAgreementStore) Save(item *PreferenceAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceAgreementStore) List() []*PreferenceAgreement {
	return c.Inner.List()
}

func NewCachedPreferenceAgreementStore(inner PreferenceAgreementStore, ttl int, clockValue clock.Clock) PreferenceAgreementStore {
	return &CachedPreferenceAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceAgreementQuery selects preference agreements. Empty fields match all.
type PreferenceAgreementQuery struct {
	Category      string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PreferenceAgreementQuery) Matches(item *PreferenceAgreement) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceAgreementQuery) Apply(items []*PreferenceAgreement) []*PreferenceAgreement {
	matched := collections.Filter(items, func(candidate *PreferenceAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceAgreements(store PreferenceAgreementStore, query *PreferenceAgreementQuery) []*PreferenceAgreement {
	return query.Apply(store.List())
}

// PreferenceAgreementModifier is one step of the preference agreement calculation.
type PreferenceAgreementModifier interface {
	Describe() string
	Adjust(item *PreferenceAgreement, value float64) float64
}

type CapPreferenceAgreementAdjuster struct {
	Cap float64
}

var _ PreferenceAgreementModifier = (*CapPreferenceAgreementAdjuster)(nil)

func (c *CapPreferenceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceAgreementAdjuster) Adjust(item *PreferenceAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPreferenceAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceAgreementModifier = (*FlaggedPreferenceAgreementAdjuster)(nil)

func (f *FlaggedPreferenceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceAgreementAdjuster) Adjust(item *PreferenceAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPreferenceAgreementAdjuster struct {
	Step float64
}

var _ PreferenceAgreementModifier = (*RoundingPreferenceAgreementAdjuster)(nil)

func (r *RoundingPreferenceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPreferenceAgreementAdjuster) Adjust(item *PreferenceAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPreferenceAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceAgreementModifier = (*TieredPreferenceAgreementAdjuster)(nil)

func (tpaa *TieredPreferenceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpaa.Bounds))
}

func (tpaa *TieredPreferenceAgreementAdjuster) Adjust(item *PreferenceAgreement, value float64) float64 {
	for index := range len(tpaa.Bounds) {
		if value <= tpaa.Bounds[index] && index < len(tpaa.Rates) {
			return value * tpaa.Rates[index]
		}
	}
	return value
}

type MinimumPreferenceAgreementAdjuster struct {
	Minimum float64
}

var _ PreferenceAgreementModifier = (*MinimumPreferenceAgreementAdjuster)(nil)

func (m *MinimumPreferenceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPreferenceAgreementAdjuster) Adjust(item *PreferenceAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PreferenceAgreementEngine runs the preference agreement steps in order and keeps a trace of each.
type PreferenceAgreementEngine struct {
	Steps   []PreferenceAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceAgreementEngine) Run(item *PreferenceAgreement) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PreferenceAgreementEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceAgreementEngine) EvaluateAll(items []*PreferenceAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPreferenceAgreementEngine(flagsValue *flags.Registry) *PreferenceAgreementEngine {
	return &PreferenceAgreementEngine{
		Steps: []PreferenceAgreementModifier{
			&CapPreferenceAgreementAdjuster{Cap: 47807.0},
			&FlaggedPreferenceAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-agreement-default",
				Percent: -6.9,
			},
			&RoundingPreferenceAgreementAdjuster{Step: 1.0},
			&TieredPreferenceAgreementAdjuster{Bounds: []float64{5450.0, 7969.0}, Rates: []float64{1.04, 1.18}},
			&MinimumPreferenceAgreementAdjuster{Minimum: 28.4},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 73277.3,
	}
}

// PreferenceAgreementView how screens and exports show a preference agreement.
type PreferenceAgreementView struct {
	Code         string
	Title        string
	Sequence     string
	Label        string
	Category     string
	Budget       string
	UnitPrice    string
	SegmentText  string
	Visible      string
	DiscountText string
	MarginRate   string
	StatusLabel  string
}

func ToPreferenceAgreementView(item *PreferenceAgreement) *PreferenceAgreementView {
	return &PreferenceAgreementView{
		Code:         item.Code,
		Title:        item.Title,
		Sequence:     strconv.Itoa(item.Sequence),
		Label:        item.Label,
		Category:     item.Category,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		SegmentText:  item.Segment,
		Visible:      fmt.Sprintf("%v", item.Visible),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceAgreementViews(items []*PreferenceAgreement) []*PreferenceAgreementView {
	views := []*PreferenceAgreementView{}
	for _, item := range items {
		views = append(views, ToPreferenceAgreementView(item))
	}
	return views
}

func SumPreferenceAgreementView(view *PreferenceAgreementView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedSequence) + parsedBudget + parsedUnitPrice, nil
}

// PreferenceAgreementManager moves preference agreements through their life cycle and keeps a journal of what
// it did.
type PreferenceAgreementManager struct {
	Store     PreferenceAgreementStore
	Validator *PreferenceAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferenceAgreementEngine
}

func (p *PreferenceAgreementManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceAgreementManager) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference agreement %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceAgreementStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PreferenceAgreementManager) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference agreement %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceAgreementStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PreferenceAgreementManager) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference agreement %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferenceAgreementManager) Sweep(cutoff int) int {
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

func NewPreferenceAgreementManager(store PreferenceAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *PreferenceAgreementManager {
	return &PreferenceAgreementManager{
		Store:     store,
		Validator: DefaultPreferenceAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferenceAgreementEngine(flagsValue),
	}
}

// PreferenceAgreementBudgetFit counts how many amounts fit in a budget of 90913.0, in order.
func PreferenceAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90913.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePreferenceAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
