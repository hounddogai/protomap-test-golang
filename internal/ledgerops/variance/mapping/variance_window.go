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

// VarianceWindowStatus where a variance window is in its life cycle.
type VarianceWindowStatus string

const (
	VarianceWindowStatusCreated   VarianceWindowStatus = "created"
	VarianceWindowStatusValidated VarianceWindowStatus = "validated"
	VarianceWindowStatusPublished VarianceWindowStatus = "published"
	VarianceWindowStatusRetired   VarianceWindowStatus = "retired"
)

// VarianceWindow is a variance window. Its code is unique within a tenant.
type VarianceWindow struct {
	Code     string
	Name     string
	Pinned   bool
	Region   string
	Amount   float64
	Weight   float64
	Aisle    string
	Ceiling  float64
	Category string
	Currency string
	Status   VarianceWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceWindow) IsTerminal() bool {
	switch v.Status {
	case VarianceWindowStatusRetired:
		return true
	}
	return false
}

func (v *VarianceWindow) CanMoveTo(next VarianceWindowStatus) bool {
	switch v.Status {
	case VarianceWindowStatusCreated:
		return next == VarianceWindowStatusPublished
	case VarianceWindowStatusValidated:
		switch next {
		case VarianceWindowStatusPublished, VarianceWindowStatusRetired:
			return true
		}
		return false
	case VarianceWindowStatusPublished:
		switch next {
		case VarianceWindowStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceWindow) MoveTo(next VarianceWindowStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance window %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceWindow) Label() string {
	return fmt.Sprintf("%v %v", "variance window", v.Code)
}

func (v *VarianceWindow) AdjustedLoad() float64 {
	return math.Round((v.Weight-v.Amount)*100) / 100
}

func (v *VarianceWindow) Copy() *VarianceWindow {
	return &VarianceWindow{
		Code:     v.Code,
		Name:     v.Name,
		Pinned:   v.Pinned,
		Region:   v.Region,
		Amount:   v.Amount,
		Weight:   v.Weight,
		Aisle:    v.Aisle,
		Ceiling:  v.Ceiling,
		Category: v.Category,
		Currency: v.Currency,
		Status:   v.Status,
	}
}

func (v *VarianceWindow) GroupKey() string {
	return text.Normalize(v.Region)
}

// NewVarianceWindow starts a variance window in status created.
func NewVarianceWindow(code string, name string) *VarianceWindow {
	return &VarianceWindow{
		Code:     code,
		Name:     name,
		Pinned:   false,
		Region:   "",
		Amount:   0.0,
		Weight:   0.0,
		Aisle:    "",
		Ceiling:  0.0,
		Category: "",
		Currency: "",
		Status:   VarianceWindowStatusCreated,
	}
}

// VarianceWindowRule is a rule a variance window must pass. Check returns its problems, or none.
type VarianceWindowRule interface {
	Check(item *VarianceWindow) []string
}

type VarianceWindowWeightRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceWindowRule = (*VarianceWindowWeightRangeRule)(nil)

func (v *VarianceWindowWeightRangeRule) Check(item *VarianceWindow) []string {
	value := item.Weight
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceWindowRequiredRegionRule struct {
	Message string
}

var _ VarianceWindowRule = (*VarianceWindowRequiredRegionRule)(nil)

func (v *VarianceWindowRequiredRegionRule) Check(item *VarianceWindow) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceWindowAisleLengthRule struct {
	MaxLength int
}

var _ VarianceWindowRule = (*VarianceWindowAisleLengthRule)(nil)

func (v *VarianceWindowAisleLengthRule) Check(item *VarianceWindow) []string {
	size := len(item.Aisle)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceWindowCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceWindowRule = (*VarianceWindowCeilingRangeRule)(nil)

func (v *VarianceWindowCeilingRangeRule) Check(item *VarianceWindow) []string {
	value := item.Ceiling
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceWindowNameLengthRule struct {
	MaxLength int
}

var _ VarianceWindowRule = (*VarianceWindowNameLengthRule)(nil)

func (v *VarianceWindowNameLengthRule) Check(item *VarianceWindow) []string {
	size := len(item.Name)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceWindowRequiredAisleRule struct {
	Message string
}

var _ VarianceWindowRule = (*VarianceWindowRequiredAisleRule)(nil)

func (v *VarianceWindowRequiredAisleRule) Check(item *VarianceWindow) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{v.Message}
	}
	return []string{}
}

// VarianceWindowValidator runs every rule of a variance window.
type VarianceWindowValidator struct {
	Rules []VarianceWindowRule
}

func (v *VarianceWindowValidator) Validate(item *VarianceWindow) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceWindowValidator) RequireValid(item *VarianceWindow) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceWindowValidator) ValidateAll(items []*VarianceWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceWindowValidator() *VarianceWindowValidator {
	return &VarianceWindowValidator{
		Rules: []VarianceWindowRule{
			&VarianceWindowWeightRangeRule{Min: 7.5, Max: 829.0},
			&VarianceWindowRequiredRegionRule{Message: "variance window needs an entry"},
			&VarianceWindowAisleLengthRule{MaxLength: 32},
			&VarianceWindowCeilingRangeRule{Min: 5.1, Max: 737.2},
			&VarianceWindowNameLengthRule{MaxLength: 3600},
			&VarianceWindowRequiredAisleRule{Message: "variance window needs a value"},
		},
	}
}

// VarianceWindowStore keeps variance windows by code.
type VarianceWindowStore interface {
	Find(code string) (*VarianceWindow, bool)
	Save(item *VarianceWindow)
	Remove(code string) bool
	List() []*VarianceWindow
}

// MemoryVarianceWindowStore keeps records in memory, in the order they were first saved.
type MemoryVarianceWindowStore struct {
	Items map[string]*VarianceWindow
	Order []string
}

var _ VarianceWindowStore = (*MemoryVarianceWindowStore)(nil)

func (m *MemoryVarianceWindowStore) Find(code string) (*VarianceWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceWindowStore) Save(item *VarianceWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceWindowStore) Remove(code string) bool {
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

func (m *MemoryVarianceWindowStore) List() []*VarianceWindow {
	out := []*VarianceWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceWindowStore() VarianceWindowStore {
	return &MemoryVarianceWindowStore{Items: map[string]*VarianceWindow{}, Order: []string{}}
}

// CachedVarianceWindowStore serves reads from a short-lived cache in front of another store.
type CachedVarianceWindowStore struct {
	Inner  VarianceWindowStore
	Cache  *cache.TTLCache[*VarianceWindow]
	Hits   int
	Misses int
}

var _ VarianceWindowStore = (*CachedVarianceWindowStore)(nil)

func (c *CachedVarianceWindowStore) Find(code string) (*VarianceWindow, bool) {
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

func (c *CachedVarianceWindowStore) Save(item *VarianceWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceWindowStore) List() []*VarianceWindow {
	return c.Inner.List()
}

func NewCachedVarianceWindowStore(inner VarianceWindowStore, ttl int, clockValue clock.Clock) VarianceWindowStore {
	return &CachedVarianceWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceWindow](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceWindowQuery selects variance windows. Empty fields match all.
type VarianceWindowQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (v *VarianceWindowQuery) Matches(item *VarianceWindow) bool {
	if v.Region != "" && text.Normalize(item.Region) != text.Normalize(v.Region) {
		return false
	}
	if item.Amount < v.MinAmount {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceWindowQuery) Apply(items []*VarianceWindow) []*VarianceWindow {
	matched := collections.Filter(items, func(candidate *VarianceWindow) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceWindows(store VarianceWindowStore, query *VarianceWindowQuery) []*VarianceWindow {
	return query.Apply(store.List())
}

// VarianceWindowView how screens and exports show a variance window.
type VarianceWindowView struct {
	Code         string
	Name         string
	Pinned       string
	Region       string
	Amount       string
	Weight       string
	Aisle        string
	Ceiling      string
	Category     string
	CurrencyText string
	StatusLabel  string
}

func ToVarianceWindowView(item *VarianceWindow) *VarianceWindowView {
	return &VarianceWindowView{
		Code:         text.Truncate(item.Code, 40),
		Name:         item.Name,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Region:       item.Region,
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Aisle:        item.Aisle,
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Category:     item.Category,
		CurrencyText: text.Truncate(item.Currency, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceWindowViews(items []*VarianceWindow) []*VarianceWindowView {
	views := []*VarianceWindowView{}
	for _, item := range items {
		views = append(views, ToVarianceWindowView(item))
	}
	return views
}

func SumVarianceWindowView(view *VarianceWindowView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedAmount + parsedWeight + parsedCeiling, nil
}

// VarianceWindowWorkflow moves variance windows through their life cycle and keeps a journal of what it did.
type VarianceWindowWorkflow struct {
	Store     VarianceWindowStore
	Validator *VarianceWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceWindowWorkflow) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceWindowWorkflow) Advance(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance window %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceWindowStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (v *VarianceWindowWorkflow) Close(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance window %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceWindowStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (v *VarianceWindowWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceWindowWorkflow(store VarianceWindowStore, clockValue clock.Clock) *VarianceWindowWorkflow {
	return &VarianceWindowWorkflow{
		Store:     store,
		Validator: DefaultVarianceWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeVarianceWindowCode puts a variance window code in its canonical VW- form.
func NormalizeVarianceWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VW-") {
		return clean
	}
	return fmt.Sprintf("VW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func VarianceWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func VarianceWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
