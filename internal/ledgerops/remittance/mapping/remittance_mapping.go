// Package mapping holds the remittance mapping records of ledgerops's remittance work, and the rules, stores,
// and calculations around them.
package mapping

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

// RemittanceMappingStatus where a remittance mapping is in its life cycle.
type RemittanceMappingStatus string

const (
	RemittanceMappingStatusNew     RemittanceMappingStatus = "new"
	RemittanceMappingStatusQueued  RemittanceMappingStatus = "queued"
	RemittanceMappingStatusRunning RemittanceMappingStatus = "running"
	RemittanceMappingStatusDone    RemittanceMappingStatus = "done"
	RemittanceMappingStatusFailed  RemittanceMappingStatus = "failed"
)

// RemittanceMapping is a remittance mapping as the remittance team keeps it.
type RemittanceMapping struct {
	Code         string
	Label        string
	Category     string
	LeadTimeDays int
	Description  string
	PackSize     int
	Margin       float64
	ListPrice    float64
	Status       RemittanceMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceMapping) IsTerminal() bool {
	switch r.Status {
	case RemittanceMappingStatusFailed:
		return true
	}
	return false
}

func (r *RemittanceMapping) CanMoveTo(next RemittanceMappingStatus) bool {
	switch r.Status {
	case RemittanceMappingStatusNew:
		return next == RemittanceMappingStatusQueued || next == RemittanceMappingStatusDone
	case RemittanceMappingStatusQueued:
		switch next {
		case RemittanceMappingStatusDone, RemittanceMappingStatusFailed:
			return true
		}
		return false
	case RemittanceMappingStatusRunning:
		switch next {
		case RemittanceMappingStatusFailed:
			return true
		}
		return false
	case RemittanceMappingStatusDone:
		return next == RemittanceMappingStatusFailed
	}
	return false
}

func (r *RemittanceMapping) MoveTo(next RemittanceMappingStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance mapping %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RemittanceMapping) WeightedVolume() float64 {
	return math.Round((r.Margin+float64(r.PackSize))*100) / 100
}

func (r *RemittanceMapping) Copy() *RemittanceMapping {
	return &RemittanceMapping{
		Code:         r.Code,
		Label:        r.Label,
		Category:     r.Category,
		LeadTimeDays: r.LeadTimeDays,
		Description:  r.Description,
		PackSize:     r.PackSize,
		Margin:       r.Margin,
		ListPrice:    r.ListPrice,
		Status:       r.Status,
	}
}

func (r *RemittanceMapping) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRemittanceMapping starts a remittance mapping in status new.
func NewRemittanceMapping(code string, label string) *RemittanceMapping {
	return &RemittanceMapping{
		Code:         code,
		Label:        label,
		Category:     "",
		LeadTimeDays: 0,
		Description:  "",
		PackSize:     0,
		Margin:       0.0,
		ListPrice:    0.0,
		Status:       RemittanceMappingStatusNew,
	}
}

// RemittanceMappingRule is a rule a remittance mapping must pass. Check returns its problems, or none.
type RemittanceMappingRule interface {
	Check(item *RemittanceMapping) []string
}

type RemittanceMappingCategoryLengthRule struct {
	MaxLength int
}

var _ RemittanceMappingRule = (*RemittanceMappingCategoryLengthRule)(nil)

func (r *RemittanceMappingCategoryLengthRule) Check(item *RemittanceMapping) []string {
	size := len(item.Category)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceMappingRequiredLabelRule struct {
	Message string
}

var _ RemittanceMappingRule = (*RemittanceMappingRequiredLabelRule)(nil)

func (r *RemittanceMappingRequiredLabelRule) Check(item *RemittanceMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceMappingMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceMappingRule = (*RemittanceMappingMarginRangeRule)(nil)

func (r *RemittanceMappingMarginRangeRule) Check(item *RemittanceMapping) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceMappingAllowedCodeRule struct {
	Allowed []string
}

var _ RemittanceMappingRule = (*RemittanceMappingAllowedCodeRule)(nil)

func (r *RemittanceMappingAllowedCodeRule) Check(item *RemittanceMapping) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type RemittanceMappingPackSizeRangeRule struct {
	Min int
	Max int
}

var _ RemittanceMappingRule = (*RemittanceMappingPackSizeRangeRule)(nil)

func (r *RemittanceMappingPackSizeRangeRule) Check(item *RemittanceMapping) []string {
	value := item.PackSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceMappingRequiredCategoryRule struct {
	Message string
}

var _ RemittanceMappingRule = (*RemittanceMappingRequiredCategoryRule)(nil)

func (r *RemittanceMappingRequiredCategoryRule) Check(item *RemittanceMapping) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceMappingValidator runs every rule of a remittance mapping.
type RemittanceMappingValidator struct {
	Rules []RemittanceMappingRule
}

func (r *RemittanceMappingValidator) Validate(item *RemittanceMapping) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceMappingValidator) RequireValid(item *RemittanceMapping) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceMappingValidator) ValidateAll(items []*RemittanceMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceMappingValidator() *RemittanceMappingValidator {
	return &RemittanceMappingValidator{
		Rules: []RemittanceMappingRule{
			&RemittanceMappingCategoryLengthRule{MaxLength: 80},
			&RemittanceMappingRequiredLabelRule{Message: "remittance mapping needs this field"},
			&RemittanceMappingMarginRangeRule{Min: 3.3, Max: 3537.0},
			&RemittanceMappingAllowedCodeRule{Allowed: []string{"capped", "weighted"}},
			&RemittanceMappingPackSizeRangeRule{Min: 32, Max: 255},
			&RemittanceMappingRequiredCategoryRule{Message: "remittance mapping needs an entry"},
		},
	}
}

// RemittanceMappingStore keeps remittance mappings by code.
type RemittanceMappingStore interface {
	Find(code string) (*RemittanceMapping, bool)
	Save(item *RemittanceMapping)
	Remove(code string) bool
	List() []*RemittanceMapping
}

// MemoryRemittanceMappingStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceMappingStore struct {
	Items map[string]*RemittanceMapping
	Order []string
}

var _ RemittanceMappingStore = (*MemoryRemittanceMappingStore)(nil)

func (m *MemoryRemittanceMappingStore) Find(code string) (*RemittanceMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceMappingStore) Save(item *RemittanceMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceMappingStore) Remove(code string) bool {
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

func (m *MemoryRemittanceMappingStore) List() []*RemittanceMapping {
	out := []*RemittanceMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceMappingStore() RemittanceMappingStore {
	return &MemoryRemittanceMappingStore{Items: map[string]*RemittanceMapping{}, Order: []string{}}
}

// CachedRemittanceMappingStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceMappingStore struct {
	Inner  RemittanceMappingStore
	Cache  *cache.TTLCache[*RemittanceMapping]
	Hits   int
	Misses int
}

var _ RemittanceMappingStore = (*CachedRemittanceMappingStore)(nil)

func (c *CachedRemittanceMappingStore) Find(code string) (*RemittanceMapping, bool) {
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

func (c *CachedRemittanceMappingStore) Save(item *RemittanceMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceMappingStore) List() []*RemittanceMapping {
	return c.Inner.List()
}

func NewCachedRemittanceMappingStore(inner RemittanceMappingStore, ttl int, clockValue clock.Clock) RemittanceMappingStore {
	return &CachedRemittanceMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceMappingQuery selects remittance mappings. Empty fields match all.
type RemittanceMappingQuery struct {
	Category  string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (r *RemittanceMappingQuery) Matches(item *RemittanceMapping) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.Margin < r.MinMargin {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceMappingQuery) Apply(items []*RemittanceMapping) []*RemittanceMapping {
	matched := collections.Filter(items, func(candidate *RemittanceMapping) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceMappings(store RemittanceMappingStore, query *RemittanceMappingQuery) []*RemittanceMapping {
	return query.Apply(store.List())
}

// RemittanceMappingFactor is one step of the remittance mapping calculation.
type RemittanceMappingFactor interface {
	Describe() string
	Adjust(item *RemittanceMapping, value float64) float64
}

type TieredRemittanceMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceMappingFactor = (*TieredRemittanceMappingAdjuster)(nil)

func (trma *TieredRemittanceMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trma.Bounds))
}

func (trma *TieredRemittanceMappingAdjuster) Adjust(item *RemittanceMapping, value float64) float64 {
	for index := range len(trma.Bounds) {
		if value <= trma.Bounds[index] && index < len(trma.Rates) {
			return value * trma.Rates[index]
		}
	}
	return value
}

type RemittanceMappingMarginOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceMappingFactor = (*RemittanceMappingMarginOffsetAdjuster)(nil)

func (r *RemittanceMappingMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", r.Weight)
}

func (r *RemittanceMappingMarginOffsetAdjuster) Adjust(item *RemittanceMapping, value float64) float64 {
	return value + item.Margin*r.Weight
}

type MinimumRemittanceMappingAdjuster struct {
	Minimum float64
}

var _ RemittanceMappingFactor = (*MinimumRemittanceMappingAdjuster)(nil)

func (m *MinimumRemittanceMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceMappingAdjuster) Adjust(item *RemittanceMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RemittanceMappingEngine runs the remittance mapping steps in order and keeps a trace of each.
type RemittanceMappingEngine struct {
	Steps   []RemittanceMappingFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceMappingEngine) Evaluate(item *RemittanceMapping) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceMappingEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceMappingEngine) EvaluateAll(items []*RemittanceMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceMappingEngine() *RemittanceMappingEngine {
	return &RemittanceMappingEngine{
		Steps: []RemittanceMappingFactor{
			&TieredRemittanceMappingAdjuster{Bounds: []float64{6347.0, 7831.0}, Rates: []float64{0.84, 1.17}},
			&RemittanceMappingMarginOffsetAdjuster{Weight: 1.81},
			&MinimumRemittanceMappingAdjuster{Minimum: 37.8},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 99944.9,
	}
}

// RemittanceMappingView how screens and exports show a remittance mapping.
type RemittanceMappingView struct {
	Code          string
	Label         string
	Category      string
	LeadTimeDays  string
	Description   string
	PackSize      string
	MarginText    string
	ListPriceText string
	StatusLabel   string
}

func ToRemittanceMappingView(item *RemittanceMapping) *RemittanceMappingView {
	return &RemittanceMappingView{
		Code:          item.Code,
		Label:         item.Label,
		Category:      text.Truncate(item.Category, 64),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		Description:   item.Description,
		PackSize:      strconv.Itoa(item.PackSize),
		MarginText:    strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceMappingViews(items []*RemittanceMapping) []*RemittanceMappingView {
	views := []*RemittanceMappingView{}
	for _, item := range items {
		views = append(views, ToRemittanceMappingView(item))
	}
	return views
}

func SumRemittanceMappingView(view *RemittanceMappingView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedPackSize) + parsedMargin, nil
}

// RemittanceMappingCoordinator moves remittance mappings through their life cycle and keeps a journal of what
// it did.
type RemittanceMappingCoordinator struct {
	Store     RemittanceMappingStore
	Validator *RemittanceMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceMappingEngine
}

func (r *RemittanceMappingCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceMappingCoordinator) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance mapping %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceMappingStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RemittanceMappingCoordinator) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance mapping %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceMappingStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RemittanceMappingCoordinator) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance mapping %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceMappingCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceMappingCoordinator(store RemittanceMappingStore, clockValue clock.Clock) *RemittanceMappingCoordinator {
	return &RemittanceMappingCoordinator{
		Store:     store,
		Validator: DefaultRemittanceMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceMappingEngine(),
	}
}

func RemittanceMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyRemittanceMapping names the band a remittance mapping score falls in.
func ClassifyRemittanceMapping(score float64) string {
	if score < 3.7 {
		return "ok"
	}
	if score < 37.2 {
		return "watch"
	}
	return "critical"
}
