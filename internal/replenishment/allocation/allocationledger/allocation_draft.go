package allocationledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationDraftStatus where a allocation draft is in its life cycle.
type AllocationDraftStatus string

const (
	AllocationDraftStatusDraft     AllocationDraftStatus = "draft"
	AllocationDraftStatusPending   AllocationDraftStatus = "pending"
	AllocationDraftStatusActive    AllocationDraftStatus = "active"
	AllocationDraftStatusSuspended AllocationDraftStatus = "suspended"
	AllocationDraftStatusClosed    AllocationDraftStatus = "closed"
)

// AllocationDraft is a allocation draft as the allocation team keeps it.
type AllocationDraft struct {
	Code         string
	Name         string
	VendorID     string
	Tags         []string
	Sequence     int
	DiscountRate float64
	ContactEmail string
	Score        float64
	UnitPrice    float64
	Country      string
	Status       AllocationDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationDraft) IsTerminal() bool {
	switch a.Status {
	case AllocationDraftStatusClosed:
		return true
	}
	return false
}

func (a *AllocationDraft) CanMoveTo(next AllocationDraftStatus) bool {
	switch a.Status {
	case AllocationDraftStatusDraft:
		return next == AllocationDraftStatusPending
	case AllocationDraftStatusPending:
		return next == AllocationDraftStatusClosed
	case AllocationDraftStatusActive:
		switch next {
		case AllocationDraftStatusClosed:
			return true
		}
		return false
	case AllocationDraftStatusSuspended:
		return next == AllocationDraftStatusClosed
	}
	return false
}

func (a *AllocationDraft) MoveTo(next AllocationDraftStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation draft %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationDraft) Label() string {
	return fmt.Sprintf("%v %v", "allocation draft", a.Code)
}

func (a *AllocationDraft) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AllocationDraft) EffectiveLoad() float64 {
	return math.Round(a.DiscountRate*a.Score*100) / 100
}

func (a *AllocationDraft) Copy() *AllocationDraft {
	return &AllocationDraft{
		Code:         a.Code,
		Name:         a.Name,
		VendorID:     a.VendorID,
		Tags:         a.Tags,
		Sequence:     a.Sequence,
		DiscountRate: a.DiscountRate,
		ContactEmail: a.ContactEmail,
		Score:        a.Score,
		UnitPrice:    a.UnitPrice,
		Country:      a.Country,
		Status:       a.Status,
	}
}

func (a *AllocationDraft) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAllocationDraft starts a allocation draft in status draft.
func NewAllocationDraft(code string, name string) *AllocationDraft {
	return &AllocationDraft{
		Code:         code,
		Name:         name,
		VendorID:     "",
		Tags:         []string{},
		Sequence:     0,
		DiscountRate: 0.0,
		ContactEmail: "",
		Score:        0.0,
		UnitPrice:    0.0,
		Country:      "",
		Status:       AllocationDraftStatusDraft,
	}
}

// AllocationDraftRule is a rule a allocation draft must pass. Check returns its problems, or none.
type AllocationDraftRule interface {
	Check(item *AllocationDraft) []string
}

type AllocationDraftRequiredCodeRule struct {
	Message string
}

var _ AllocationDraftRule = (*AllocationDraftRequiredCodeRule)(nil)

func (a *AllocationDraftRequiredCodeRule) Check(item *AllocationDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationDraftDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationDraftRule = (*AllocationDraftDiscountRateRangeRule)(nil)

func (a *AllocationDraftDiscountRateRangeRule) Check(item *AllocationDraft) []string {
	value := item.DiscountRate
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationDraftTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ AllocationDraftRule = (*AllocationDraftTagsLimitRule)(nil)

func (a *AllocationDraftTagsLimitRule) Check(item *AllocationDraft) []string {
	problems := []string{}
	if len(item.Tags) > a.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), a.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(a.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// AllocationDraftValidator runs every rule of a allocation draft.
type AllocationDraftValidator struct {
	Rules []AllocationDraftRule
}

func (a *AllocationDraftValidator) Validate(item *AllocationDraft) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationDraftValidator) RequireValid(item *AllocationDraft) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationDraftValidator) ValidateAll(items []*AllocationDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationDraftValidator() *AllocationDraftValidator {
	return &AllocationDraftValidator{
		Rules: []AllocationDraftRule{
			&AllocationDraftRequiredCodeRule{Message: "allocation draft needs a value"},
			&AllocationDraftDiscountRateRangeRule{Min: 2.3, Max: 1794.8},
			&AllocationDraftTagsLimitRule{MaxCount: 80, Banned: []string{"seasonal", "global", "rolling"}},
		},
	}
}

// AllocationDraftStore keeps allocation drafts by code.
type AllocationDraftStore interface {
	Find(code string) (*AllocationDraft, bool)
	Save(item *AllocationDraft)
	Remove(code string) bool
	List() []*AllocationDraft
}

// MemoryAllocationDraftStore keeps records in memory, in the order they were first saved.
type MemoryAllocationDraftStore struct {
	Items map[string]*AllocationDraft
	Order []string
}

var _ AllocationDraftStore = (*MemoryAllocationDraftStore)(nil)

func (m *MemoryAllocationDraftStore) Find(code string) (*AllocationDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationDraftStore) Save(item *AllocationDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationDraftStore) Remove(code string) bool {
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

func (m *MemoryAllocationDraftStore) List() []*AllocationDraft {
	out := []*AllocationDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationDraftStore() AllocationDraftStore {
	return &MemoryAllocationDraftStore{Items: map[string]*AllocationDraft{}, Order: []string{}}
}

// CachedAllocationDraftStore serves reads from a short-lived cache in front of another store.
type CachedAllocationDraftStore struct {
	Inner  AllocationDraftStore
	Cache  *cache.TTLCache[*AllocationDraft]
	Hits   int
	Misses int
}

var _ AllocationDraftStore = (*CachedAllocationDraftStore)(nil)

func (c *CachedAllocationDraftStore) Find(code string) (*AllocationDraft, bool) {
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

func (c *CachedAllocationDraftStore) Save(item *AllocationDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationDraftStore) List() []*AllocationDraft {
	return c.Inner.List()
}

func NewCachedAllocationDraftStore(inner AllocationDraftStore, ttl int, clockValue clock.Clock) AllocationDraftStore {
	return &CachedAllocationDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationDraftQuery selects allocation drafts. Empty fields match all.
type AllocationDraftQuery struct {
	Country  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (a *AllocationDraftQuery) Matches(item *AllocationDraft) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.Score < a.MinScore {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationDraftQuery) Apply(items []*AllocationDraft) []*AllocationDraft {
	matched := collections.Filter(items, func(candidate *AllocationDraft) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationDrafts(store AllocationDraftStore, query *AllocationDraftQuery) []*AllocationDraft {
	return query.Apply(store.List())
}

// AllocationDraftFactor is one step of the allocation draft calculation.
type AllocationDraftFactor interface {
	Describe() string
	Adjust(item *AllocationDraft, value float64) float64
}

type TieredAllocationDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationDraftFactor = (*TieredAllocationDraftAdjuster)(nil)

func (tada *TieredAllocationDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tada.Bounds))
}

func (tada *TieredAllocationDraftAdjuster) Adjust(item *AllocationDraft, value float64) float64 {
	for index := range len(tada.Bounds) {
		if value <= tada.Bounds[index] && index < len(tada.Rates) {
			return value * tada.Rates[index]
		}
	}
	return value
}

type MinimumAllocationDraftAdjuster struct {
	Minimum float64
}

var _ AllocationDraftFactor = (*MinimumAllocationDraftAdjuster)(nil)

func (m *MinimumAllocationDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationDraftAdjuster) Adjust(item *AllocationDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapAllocationDraftAdjuster struct {
	Cap float64
}

var _ AllocationDraftFactor = (*CapAllocationDraftAdjuster)(nil)

func (c *CapAllocationDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationDraftAdjuster) Adjust(item *AllocationDraft, value float64) float64 {
	return min(value, c.Cap)
}

// AllocationDraftEngine runs the allocation draft steps in order and keeps a trace of each.
type AllocationDraftEngine struct {
	Steps   []AllocationDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationDraftEngine) Run(item *AllocationDraft) float64 {
	current := item.EffectiveLoad()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationDraftEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationDraftEngine) EvaluateAll(items []*AllocationDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAllocationDraftEngine() *AllocationDraftEngine {
	return &AllocationDraftEngine{
		Steps: []AllocationDraftFactor{
			&TieredAllocationDraftAdjuster{Bounds: []float64{1464.0, 2859.0}, Rates: []float64{1.15, 0.94}},
			&MinimumAllocationDraftAdjuster{Minimum: 27.1},
			&CapAllocationDraftAdjuster{Cap: 18390.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 82258.2,
	}
}

// AllocationDraftView how screens and exports show a allocation draft.
type AllocationDraftView struct {
	Code             string
	Name             string
	VendorIDText     string
	Sequence         string
	DiscountRate     string
	ContactEmailText string
	ScoreText        string
	UnitPriceText    string
	CountryText      string
	StatusLabel      string
}

func ToAllocationDraftView(item *AllocationDraft) *AllocationDraftView {
	return &AllocationDraftView{
		Code:             item.Code,
		Name:             item.Name,
		VendorIDText:     item.VendorID,
		Sequence:         strconv.Itoa(item.Sequence),
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ContactEmailText: text.Truncate(item.ContactEmail, 80),
		ScoreText:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		UnitPriceText:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		CountryText:      item.Country,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationDraftViews(items []*AllocationDraft) []*AllocationDraftView {
	views := []*AllocationDraftView{}
	for _, item := range items {
		views = append(views, ToAllocationDraftView(item))
	}
	return views
}

func SumAllocationDraftView(view *AllocationDraftView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedSequence) + parsedDiscountRate + parsedScore, nil
}

// AllocationDraftWorkflow moves allocation drafts through their life cycle and keeps a journal of what it
// did.
type AllocationDraftWorkflow struct {
	Store     AllocationDraftStore
	Validator *AllocationDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationDraftEngine
}

func (a *AllocationDraftWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationDraftWorkflow) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation draft %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationDraftStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AllocationDraftWorkflow) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation draft %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationDraftStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AllocationDraftWorkflow) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation draft %v not found", code)
	}
	result := a.Engine.Run(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationDraftWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAllocationDraftWorkflow(store AllocationDraftStore, clockValue clock.Clock) *AllocationDraftWorkflow {
	return &AllocationDraftWorkflow{
		Store:     store,
		Validator: DefaultAllocationDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationDraftEngine(),
	}
}

// NormalizeAllocationDraftCode puts a allocation draft code in its canonical AD- form.
func NormalizeAllocationDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AD-") {
		return clean
	}
	return fmt.Sprintf("AD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAllocationDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AllocationDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyAllocationDraft names the band a allocation draft score falls in.
func ClassifyAllocationDraft(score float64) string {
	if score < 6.8 {
		return "watch"
	}
	if score < 11.9 {
		return "low"
	}
	if score < 55.8 {
		return "critical"
	}
	return "high"
}
