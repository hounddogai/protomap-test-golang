package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedPickupSlotExceptionStatus where a weighted pickup slot exception is in its life cycle.
type WeightedPickupSlotExceptionStatus string

const (
	WeightedPickupSlotExceptionStatusPlanned    WeightedPickupSlotExceptionStatus = "planned"
	WeightedPickupSlotExceptionStatusScheduled  WeightedPickupSlotExceptionStatus = "scheduled"
	WeightedPickupSlotExceptionStatusInProgress WeightedPickupSlotExceptionStatus = "in_progress"
	WeightedPickupSlotExceptionStatusCompleted  WeightedPickupSlotExceptionStatus = "completed"
	WeightedPickupSlotExceptionStatusCancelled  WeightedPickupSlotExceptionStatus = "cancelled"
)

// WeightedPickupSlotException is a weighted pickup slot exception. Its code is unique within a tenant.
type WeightedPickupSlotException struct {
	Code         string
	Title        string
	Locale       string
	Margin       float64
	FloorValue   float64
	Country      string
	ReorderPoint int
	CreatedAt    int
	Attributes   map[string]string
	Maximum      float64
	StartsAt     int
	Status       WeightedPickupSlotExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPickupSlotException) IsTerminal() bool {
	switch w.Status {
	case WeightedPickupSlotExceptionStatusCancelled:
		return true
	}
	return false
}

func (w *WeightedPickupSlotException) CanMoveTo(next WeightedPickupSlotExceptionStatus) bool {
	switch w.Status {
	case WeightedPickupSlotExceptionStatusPlanned:
		return next == WeightedPickupSlotExceptionStatusInProgress || next == WeightedPickupSlotExceptionStatusCancelled
	case WeightedPickupSlotExceptionStatusScheduled:
		return next == WeightedPickupSlotExceptionStatusInProgress || next == WeightedPickupSlotExceptionStatusCompleted
	case WeightedPickupSlotExceptionStatusInProgress:
		return next == WeightedPickupSlotExceptionStatusCompleted || next == WeightedPickupSlotExceptionStatusCancelled
	case WeightedPickupSlotExceptionStatusCompleted:
		switch next {
		case WeightedPickupSlotExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedPickupSlotException) MoveTo(next WeightedPickupSlotExceptionStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted pickup slot exception %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.CreatedAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedPickupSlotException) Label() string {
	return fmt.Sprintf("%v %v", "weighted pickup slot exception", w.Code)
}

func (w *WeightedPickupSlotException) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WeightedPickupSlotException) AdjustedVolume() float64 {
	return math.Round((float64(w.ReorderPoint)-w.Maximum)*100) / 100
}

func (w *WeightedPickupSlotException) Copy() *WeightedPickupSlotException {
	return &WeightedPickupSlotException{
		Code:         w.Code,
		Title:        w.Title,
		Locale:       w.Locale,
		Margin:       w.Margin,
		FloorValue:   w.FloorValue,
		Country:      w.Country,
		ReorderPoint: w.ReorderPoint,
		CreatedAt:    w.CreatedAt,
		Attributes:   w.Attributes,
		Maximum:      w.Maximum,
		StartsAt:     w.StartsAt,
		Status:       w.Status,
	}
}

func (w *WeightedPickupSlotException) GroupKey() string {
	return text.Normalize(w.Locale)
}

// NewWeightedPickupSlotException starts a weighted pickup slot exception in status planned.
func NewWeightedPickupSlotException(code string, title string) *WeightedPickupSlotException {
	return &WeightedPickupSlotException{
		Code:         code,
		Title:        title,
		Locale:       "",
		Margin:       0.0,
		FloorValue:   0.0,
		Country:      "",
		ReorderPoint: 0,
		CreatedAt:    0,
		Attributes:   map[string]string{},
		Maximum:      0.0,
		StartsAt:     0,
		Status:       WeightedPickupSlotExceptionStatusPlanned,
	}
}

// WeightedPickupSlotExceptionRule is a rule a weighted pickup slot exception must pass. Check returns its
// problems, or none.
type WeightedPickupSlotExceptionRule interface {
	Check(item *WeightedPickupSlotException) []string
}

type WeightedPickupSlotExceptionLocaleLengthRule struct {
	MaxLength int
}

var _ WeightedPickupSlotExceptionRule = (*WeightedPickupSlotExceptionLocaleLengthRule)(nil)

func (w *WeightedPickupSlotExceptionLocaleLengthRule) Check(item *WeightedPickupSlotException) []string {
	size := len(item.Locale)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedPickupSlotExceptionRequiredCodeRule struct {
	Message string
}

var _ WeightedPickupSlotExceptionRule = (*WeightedPickupSlotExceptionRequiredCodeRule)(nil)

func (w *WeightedPickupSlotExceptionRequiredCodeRule) Check(item *WeightedPickupSlotException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedPickupSlotExceptionRequiredTitleRule struct {
	Message string
}

var _ WeightedPickupSlotExceptionRule = (*WeightedPickupSlotExceptionRequiredTitleRule)(nil)

func (w *WeightedPickupSlotExceptionRequiredTitleRule) Check(item *WeightedPickupSlotException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedPickupSlotExceptionMarginRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedPickupSlotExceptionRule = (*WeightedPickupSlotExceptionMarginRangeRule)(nil)

func (w *WeightedPickupSlotExceptionMarginRangeRule) Check(item *WeightedPickupSlotException) []string {
	value := item.Margin
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedPickupSlotExceptionFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedPickupSlotExceptionRule = (*WeightedPickupSlotExceptionFloorValueRangeRule)(nil)

func (w *WeightedPickupSlotExceptionFloorValueRangeRule) Check(item *WeightedPickupSlotException) []string {
	value := item.FloorValue
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedPickupSlotExceptionCodeLengthRule struct {
	MaxLength int
}

var _ WeightedPickupSlotExceptionRule = (*WeightedPickupSlotExceptionCodeLengthRule)(nil)

func (w *WeightedPickupSlotExceptionCodeLengthRule) Check(item *WeightedPickupSlotException) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedPickupSlotExceptionValidator runs every rule of a weighted pickup slot exception.
type WeightedPickupSlotExceptionValidator struct {
	Rules []WeightedPickupSlotExceptionRule
}

func (w *WeightedPickupSlotExceptionValidator) Validate(item *WeightedPickupSlotException) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedPickupSlotExceptionValidator) RequireValid(item *WeightedPickupSlotException) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedPickupSlotExceptionValidator) ValidateAll(items []*WeightedPickupSlotException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedPickupSlotExceptionValidator() *WeightedPickupSlotExceptionValidator {
	return &WeightedPickupSlotExceptionValidator{
		Rules: []WeightedPickupSlotExceptionRule{
			&WeightedPickupSlotExceptionLocaleLengthRule{MaxLength: 255},
			&WeightedPickupSlotExceptionRequiredCodeRule{
				Message: "weighted pickup slot exception needs an entry",
			},
			&WeightedPickupSlotExceptionRequiredTitleRule{
				Message: "weighted pickup slot exception needs an entry",
			},
			&WeightedPickupSlotExceptionMarginRangeRule{Min: 0.7, Max: 2292.2},
			&WeightedPickupSlotExceptionFloorValueRangeRule{Min: 1.6, Max: 3690.5},
			&WeightedPickupSlotExceptionCodeLengthRule{MaxLength: 1000},
		},
	}
}

// WeightedPickupSlotExceptionStore keeps weighted pickup slot exceptions by code.
type WeightedPickupSlotExceptionStore interface {
	Find(code string) (*WeightedPickupSlotException, bool)
	Save(item *WeightedPickupSlotException)
	Remove(code string) bool
	List() []*WeightedPickupSlotException
}

// MemoryWeightedPickupSlotExceptionStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPickupSlotExceptionStore struct {
	Items map[string]*WeightedPickupSlotException
	Order []string
}

var _ WeightedPickupSlotExceptionStore = (*MemoryWeightedPickupSlotExceptionStore)(nil)

func (m *MemoryWeightedPickupSlotExceptionStore) Find(code string) (*WeightedPickupSlotException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPickupSlotExceptionStore) Save(item *WeightedPickupSlotException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPickupSlotExceptionStore) Remove(code string) bool {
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

func (m *MemoryWeightedPickupSlotExceptionStore) List() []*WeightedPickupSlotException {
	out := []*WeightedPickupSlotException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPickupSlotExceptionStore() WeightedPickupSlotExceptionStore {
	return &MemoryWeightedPickupSlotExceptionStore{
		Items: map[string]*WeightedPickupSlotException{},
		Order: []string{},
	}
}

// CachedWeightedPickupSlotExceptionStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPickupSlotExceptionStore struct {
	Inner  WeightedPickupSlotExceptionStore
	Cache  *cache.TTLCache[*WeightedPickupSlotException]
	Hits   int
	Misses int
}

var _ WeightedPickupSlotExceptionStore = (*CachedWeightedPickupSlotExceptionStore)(nil)

func (c *CachedWeightedPickupSlotExceptionStore) Find(code string) (*WeightedPickupSlotException, bool) {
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

func (c *CachedWeightedPickupSlotExceptionStore) Save(item *WeightedPickupSlotException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPickupSlotExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPickupSlotExceptionStore) List() []*WeightedPickupSlotException {
	return c.Inner.List()
}

func NewCachedWeightedPickupSlotExceptionStore(inner WeightedPickupSlotExceptionStore, ttl int, clockValue clock.Clock) WeightedPickupSlotExceptionStore {
	return &CachedWeightedPickupSlotExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPickupSlotException](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPickupSlotExceptionQuery selects weighted pickup slot exceptions. Empty fields match all.
type WeightedPickupSlotExceptionQuery struct {
	Locale       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (w *WeightedPickupSlotExceptionQuery) Matches(item *WeightedPickupSlotException) bool {
	if w.Locale != "" && text.Normalize(item.Locale) != text.Normalize(w.Locale) {
		return false
	}
	if item.CreatedAt < w.MinCreatedAt {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPickupSlotExceptionQuery) Apply(items []*WeightedPickupSlotException) []*WeightedPickupSlotException {
	matched := collections.Filter(items, func(candidate *WeightedPickupSlotException) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPickupSlotExceptions(store WeightedPickupSlotExceptionStore, query *WeightedPickupSlotExceptionQuery) []*WeightedPickupSlotException {
	return query.Apply(store.List())
}

// WeightedPickupSlotExceptionModifier is one step of the weighted pickup slot exception calculation.
type WeightedPickupSlotExceptionModifier interface {
	Describe() string
	Adjust(item *WeightedPickupSlotException, value float64) float64
}

type FlaggedWeightedPickupSlotExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedPickupSlotExceptionModifier = (*FlaggedWeightedPickupSlotExceptionAdjuster)(nil)

func (f *FlaggedWeightedPickupSlotExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedPickupSlotExceptionAdjuster) Adjust(item *WeightedPickupSlotException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumWeightedPickupSlotExceptionAdjuster struct {
	Minimum float64
}

var _ WeightedPickupSlotExceptionModifier = (*MinimumWeightedPickupSlotExceptionAdjuster)(nil)

func (m *MinimumWeightedPickupSlotExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedPickupSlotExceptionAdjuster) Adjust(item *WeightedPickupSlotException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LocaleWeightedPickupSlotExceptionAdjuster struct {
	Factors map[string]float64
}

var _ WeightedPickupSlotExceptionModifier = (*LocaleWeightedPickupSlotExceptionAdjuster)(nil)

func (l *LocaleWeightedPickupSlotExceptionAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleWeightedPickupSlotExceptionAdjuster) Adjust(item *WeightedPickupSlotException, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedPickupSlotExceptionEngine runs the weighted pickup slot exception steps in order and keeps a trace
// of each.
type WeightedPickupSlotExceptionEngine struct {
	Steps   []WeightedPickupSlotExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedPickupSlotExceptionEngine) Compute(item *WeightedPickupSlotException) float64 {
	current := item.AdjustedVolume()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedPickupSlotExceptionEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedPickupSlotExceptionEngine) EvaluateAll(items []*WeightedPickupSlotException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedPickupSlotExceptionEngine(flagsValue *flags.Registry) *WeightedPickupSlotExceptionEngine {
	return &WeightedPickupSlotExceptionEngine{
		Steps: []WeightedPickupSlotExceptionModifier{
			&FlaggedWeightedPickupSlotExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-pickup-slot-exception-adaptive",
				Percent: 5.6,
			},
			&MinimumWeightedPickupSlotExceptionAdjuster{Minimum: 21.9},
			&LocaleWeightedPickupSlotExceptionAdjuster{Factors: map[string]float64{"east": 0.71}},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 76972.0,
	}
}

// WeightedPickupSlotExceptionView how screens and exports show a weighted pickup slot exception.
type WeightedPickupSlotExceptionView struct {
	Code         string
	Title        string
	LocaleText   string
	Margin       string
	FloorValue   string
	Country      string
	ReorderPoint string
	CreatedAt    string
	MaximumText  string
	StartsAt     string
	StatusLabel  string
}

func ToWeightedPickupSlotExceptionView(item *WeightedPickupSlotException) *WeightedPickupSlotExceptionView {
	return &WeightedPickupSlotExceptionView{
		Code:         text.Truncate(item.Code, 64),
		Title:        text.Truncate(item.Title, 80),
		LocaleText:   text.Truncate(item.Locale, 40),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Country:      item.Country,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StartsAt:     strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedPickupSlotExceptionViews(items []*WeightedPickupSlotException) []*WeightedPickupSlotExceptionView {
	views := []*WeightedPickupSlotExceptionView{}
	for _, item := range items {
		views = append(views, ToWeightedPickupSlotExceptionView(item))
	}
	return views
}

func SumWeightedPickupSlotExceptionView(view *WeightedPickupSlotExceptionView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedMargin + parsedFloorValue + float64(parsedReorderPoint), nil
}

func WeightedPickupSlotExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.93
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// WeightedPickupSlotExceptionBudgetFit counts how many amounts fit in a budget of 7662.0, in order.
func WeightedPickupSlotExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7662.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func WeightedPickupSlotExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeWeightedPickupSlotExceptionCode puts a weighted pickup slot exception code in its canonical WPSE-
// form.
func NormalizeWeightedPickupSlotExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WPSE-") {
		return clean
	}
	return fmt.Sprintf("WPSE-%v", strings.ReplaceAll(clean, " ", "-"))
}
