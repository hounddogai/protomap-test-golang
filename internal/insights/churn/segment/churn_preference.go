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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnPreferenceStatus where a churn preference is in its life cycle.
type ChurnPreferenceStatus string

const (
	ChurnPreferenceStatusProposed  ChurnPreferenceStatus = "proposed"
	ChurnPreferenceStatusApproved  ChurnPreferenceStatus = "approved"
	ChurnPreferenceStatusRejected  ChurnPreferenceStatus = "rejected"
	ChurnPreferenceStatusWithdrawn ChurnPreferenceStatus = "withdrawn"
)

// ChurnPreference is a churn preference as the churn team keeps it.
type ChurnPreference struct {
	Code        string
	Label       string
	Description string
	Locale      string
	ListPrice   float64
	Checksum    string
	Approved    bool
	Visible     bool
	StoreID     string
	Sequence    int
	MarginRate  float64
	Status      ChurnPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnPreference) IsTerminal() bool {
	switch c.Status {
	case ChurnPreferenceStatusWithdrawn:
		return true
	}
	return false
}

func (c *ChurnPreference) CanMoveTo(next ChurnPreferenceStatus) bool {
	switch c.Status {
	case ChurnPreferenceStatusProposed:
		switch next {
		case ChurnPreferenceStatusApproved, ChurnPreferenceStatusRejected:
			return true
		}
		return false
	case ChurnPreferenceStatusApproved:
		switch next {
		case ChurnPreferenceStatusRejected, ChurnPreferenceStatusWithdrawn:
			return true
		}
		return false
	case ChurnPreferenceStatusRejected:
		return next == ChurnPreferenceStatusWithdrawn
	}
	return false
}

func (c *ChurnPreference) MoveTo(next ChurnPreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnPreference) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ChurnPreference) AdjustedVolume() float64 {
	return math.Round((c.MarginRate-c.ListPrice)*100) / 100
}

func (c *ChurnPreference) Copy() *ChurnPreference {
	return &ChurnPreference{
		Code:        c.Code,
		Label:       c.Label,
		Description: c.Description,
		Locale:      c.Locale,
		ListPrice:   c.ListPrice,
		Checksum:    c.Checksum,
		Approved:    c.Approved,
		Visible:     c.Visible,
		StoreID:     c.StoreID,
		Sequence:    c.Sequence,
		MarginRate:  c.MarginRate,
		Status:      c.Status,
	}
}

func (c *ChurnPreference) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewChurnPreference starts a churn preference in status proposed.
func NewChurnPreference(code string, label string) *ChurnPreference {
	return &ChurnPreference{
		Code:        code,
		Label:       label,
		Description: "",
		Locale:      "",
		ListPrice:   0.0,
		Checksum:    "",
		Approved:    false,
		Visible:     false,
		StoreID:     "",
		Sequence:    0,
		MarginRate:  0.0,
		Status:      ChurnPreferenceStatusProposed,
	}
}

// ChurnPreferenceRule is a rule a churn preference must pass. Check returns its problems, or none.
type ChurnPreferenceRule interface {
	Check(item *ChurnPreference) []string
}

type ChurnPreferenceListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnPreferenceRule = (*ChurnPreferenceListPriceRangeRule)(nil)

func (c *ChurnPreferenceListPriceRangeRule) Check(item *ChurnPreference) []string {
	value := item.ListPrice
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChurnPreferenceRequiredDescriptionRule struct {
	Message string
}

var _ ChurnPreferenceRule = (*ChurnPreferenceRequiredDescriptionRule)(nil)

func (c *ChurnPreferenceRequiredDescriptionRule) Check(item *ChurnPreference) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnPreferenceLocaleLengthRule struct {
	MaxLength int
}

var _ ChurnPreferenceRule = (*ChurnPreferenceLocaleLengthRule)(nil)

func (c *ChurnPreferenceLocaleLengthRule) Check(item *ChurnPreference) []string {
	size := len(item.Locale)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnPreferenceApprovedGuardRule struct {
	Limit float64
}

var _ ChurnPreferenceRule = (*ChurnPreferenceApprovedGuardRule)(nil)

func (c *ChurnPreferenceApprovedGuardRule) Check(item *ChurnPreference) []string {
	if item.Approved && item.ListPrice > c.Limit {
		return []string{fmt.Sprintf("list price %v exceeds %v while approved", item.ListPrice, c.Limit)}
	}
	return []string{}
}

// ChurnPreferenceValidator runs every rule of a churn preference.
type ChurnPreferenceValidator struct {
	Rules []ChurnPreferenceRule
}

func (c *ChurnPreferenceValidator) Validate(item *ChurnPreference) []string {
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

func (c *ChurnPreferenceValidator) RequireValid(item *ChurnPreference) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnPreferenceValidator) ValidateAll(items []*ChurnPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnPreferenceValidator() *ChurnPreferenceValidator {
	return &ChurnPreferenceValidator{
		Rules: []ChurnPreferenceRule{
			&ChurnPreferenceListPriceRangeRule{Min: 5.3, Max: 3242.8},
			&ChurnPreferenceRequiredDescriptionRule{Message: "churn preference needs this field"},
			&ChurnPreferenceLocaleLengthRule{MaxLength: 80},
			&ChurnPreferenceApprovedGuardRule{Limit: 1.0},
		},
	}
}

// ChurnPreferenceStore keeps churn preferences by code.
type ChurnPreferenceStore interface {
	Find(code string) (*ChurnPreference, bool)
	Save(item *ChurnPreference)
	Remove(code string) bool
	List() []*ChurnPreference
}

// MemoryChurnPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryChurnPreferenceStore struct {
	Items map[string]*ChurnPreference
	Order []string
}

var _ ChurnPreferenceStore = (*MemoryChurnPreferenceStore)(nil)

func (m *MemoryChurnPreferenceStore) Find(code string) (*ChurnPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnPreferenceStore) Save(item *ChurnPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnPreferenceStore) Remove(code string) bool {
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

func (m *MemoryChurnPreferenceStore) List() []*ChurnPreference {
	out := []*ChurnPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnPreferenceStore() ChurnPreferenceStore {
	return &MemoryChurnPreferenceStore{Items: map[string]*ChurnPreference{}, Order: []string{}}
}

// CachedChurnPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedChurnPreferenceStore struct {
	Inner  ChurnPreferenceStore
	Cache  *cache.TTLCache[*ChurnPreference]
	Hits   int
	Misses int
}

var _ ChurnPreferenceStore = (*CachedChurnPreferenceStore)(nil)

func (c *CachedChurnPreferenceStore) Find(code string) (*ChurnPreference, bool) {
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

func (c *CachedChurnPreferenceStore) Save(item *ChurnPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnPreferenceStore) List() []*ChurnPreference {
	return c.Inner.List()
}

func NewCachedChurnPreferenceStore(inner ChurnPreferenceStore, ttl int, clockValue clock.Clock) ChurnPreferenceStore {
	return &CachedChurnPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnPreferenceQuery selects churn preferences. Empty fields match all.
type ChurnPreferenceQuery struct {
	Locale      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (c *ChurnPreferenceQuery) Matches(item *ChurnPreference) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Sequence < c.MinSequence {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnPreferenceQuery) Apply(items []*ChurnPreference) []*ChurnPreference {
	matched := collections.Filter(items, func(candidate *ChurnPreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnPreferences(store ChurnPreferenceStore, query *ChurnPreferenceQuery) []*ChurnPreference {
	return query.Apply(store.List())
}

// ChurnPreferenceAdjuster is one step of the churn preference calculation.
type ChurnPreferenceAdjuster interface {
	Describe() string
	Adjust(item *ChurnPreference, value float64) float64
}

type PercentChurnPreferenceAdjuster struct {
	Percent float64
}

var _ ChurnPreferenceAdjuster = (*PercentChurnPreferenceAdjuster)(nil)

func (p *PercentChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnPreferenceAdjuster) Adjust(item *ChurnPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapChurnPreferenceAdjuster struct {
	Cap float64
}

var _ ChurnPreferenceAdjuster = (*CapChurnPreferenceAdjuster)(nil)

func (c *CapChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnPreferenceAdjuster) Adjust(item *ChurnPreference, value float64) float64 {
	return min(value, c.Cap)
}

type TieredChurnPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnPreferenceAdjuster = (*TieredChurnPreferenceAdjuster)(nil)

func (tcpa *TieredChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredChurnPreferenceAdjuster) Adjust(item *ChurnPreference, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type LocaleChurnPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ ChurnPreferenceAdjuster = (*LocaleChurnPreferenceAdjuster)(nil)

func (l *LocaleChurnPreferenceAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleChurnPreferenceAdjuster) Adjust(item *ChurnPreference, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumChurnPreferenceAdjuster struct {
	Minimum float64
}

var _ ChurnPreferenceAdjuster = (*MinimumChurnPreferenceAdjuster)(nil)

func (m *MinimumChurnPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnPreferenceAdjuster) Adjust(item *ChurnPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChurnPreferenceSequenceOffsetAdjuster struct {
	Weight float64
}

var _ ChurnPreferenceAdjuster = (*ChurnPreferenceSequenceOffsetAdjuster)(nil)

func (c *ChurnPreferenceSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", c.Weight)
}

func (c *ChurnPreferenceSequenceOffsetAdjuster) Adjust(item *ChurnPreference, value float64) float64 {
	return value + float64(item.Sequence)*c.Weight
}

// ChurnPreferenceEngine runs the churn preference steps in order and keeps a trace of each.
type ChurnPreferenceEngine struct {
	Steps   []ChurnPreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnPreferenceEngine) Compute(item *ChurnPreference) float64 {
	current := item.AdjustedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnPreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnPreferenceEngine) EvaluateAll(items []*ChurnPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChurnPreferenceEngine() *ChurnPreferenceEngine {
	return &ChurnPreferenceEngine{
		Steps: []ChurnPreferenceAdjuster{
			&PercentChurnPreferenceAdjuster{Percent: 9.7},
			&CapChurnPreferenceAdjuster{Cap: 6575.0},
			&TieredChurnPreferenceAdjuster{
				Bounds: []float64{1732.0, 4176.0, 7673.0, 7700.0},
				Rates:  []float64{1.1, 0.94, 0.81, 0.91},
			},
			&LocaleChurnPreferenceAdjuster{Factors: map[string]float64{"central": 1.01}},
			&MinimumChurnPreferenceAdjuster{Minimum: 8.2},
			&ChurnPreferenceSequenceOffsetAdjuster{Weight: 0.26},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 11082.9,
	}
}

// ChurnPreferenceView how screens and exports show a churn preference.
type ChurnPreferenceView struct {
	Code           string
	Label          string
	Description    string
	LocaleText     string
	ListPriceText  string
	Checksum       string
	Approved       string
	Visible        string
	StoreIDText    string
	SequenceText   string
	MarginRateText string
	StatusLabel    string
}

func ToChurnPreferenceView(item *ChurnPreference) *ChurnPreferenceView {
	return &ChurnPreferenceView{
		Code:           item.Code,
		Label:          item.Label,
		Description:    item.Description,
		LocaleText:     text.Truncate(item.Locale, 64),
		ListPriceText:  strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Checksum:       item.Checksum,
		Approved:       fmt.Sprintf("%v", item.Approved),
		Visible:        fmt.Sprintf("%v", item.Visible),
		StoreIDText:    text.Truncate(item.StoreID, 40),
		SequenceText:   strconv.Itoa(item.Sequence),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToChurnPreferenceViews(items []*ChurnPreference) []*ChurnPreferenceView {
	views := []*ChurnPreferenceView{}
	for _, item := range items {
		views = append(views, ToChurnPreferenceView(item))
	}
	return views
}

func SumChurnPreferenceView(view *ChurnPreferenceView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedListPrice + float64(parsedSequence) + parsedMarginRate, nil
}

// ChurnPreferenceDesk moves churn preferences through their life cycle and keeps a journal of what it did.
type ChurnPreferenceDesk struct {
	Store     ChurnPreferenceStore
	Validator *ChurnPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnPreferenceEngine
}

func (c *ChurnPreferenceDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnPreferenceDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn preference %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnPreferenceStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *ChurnPreferenceDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn preference %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnPreferenceStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *ChurnPreferenceDesk) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn preference %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnPreferenceDesk) Scan(cutoff int) int {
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

func NewChurnPreferenceDesk(store ChurnPreferenceStore, clockValue clock.Clock) *ChurnPreferenceDesk {
	return &ChurnPreferenceDesk{
		Store:     store,
		Validator: DefaultChurnPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnPreferenceEngine(),
	}
}

func MergeChurnPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChurnPreferenceBudgetFit counts how many amounts fit in a budget of 48928.0, in order.
func ChurnPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48928.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeChurnPreference runs the default retry policy against a probe that succeeds late.
func ProbeChurnPreference() int {
	policy := retry.DefaultPolicy("churn-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyChurnPreference names the band a churn preference score falls in.
func ClassifyChurnPreference(score float64) string {
	if score < 18.3 {
		return "minimal"
	}
	if score < 65.5 {
		return "elevated"
	}
	return "medium"
}
