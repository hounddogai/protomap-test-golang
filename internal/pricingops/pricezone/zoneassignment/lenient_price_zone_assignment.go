// Package zoneassignment holds the lenient price zone assignment records of pricingops's price zone work, and
// the rules, stores, and calculations around them.
package zoneassignment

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

// LenientPriceZoneAssignmentStatus where a lenient price zone assignment is in its life cycle.
type LenientPriceZoneAssignmentStatus string

const (
	LenientPriceZoneAssignmentStatusCreated   LenientPriceZoneAssignmentStatus = "created"
	LenientPriceZoneAssignmentStatusValidated LenientPriceZoneAssignmentStatus = "validated"
	LenientPriceZoneAssignmentStatusPublished LenientPriceZoneAssignmentStatus = "published"
	LenientPriceZoneAssignmentStatusRetired   LenientPriceZoneAssignmentStatus = "retired"
)

// LenientPriceZoneAssignment is one lenient price zone assignment, with what the planners need to act on it.
type LenientPriceZoneAssignment struct {
	Code      string
	Label     string
	Active    bool
	Phone     string
	Ratio     float64
	StartsAt  int
	Rate      float64
	Sequence  int
	Limit     int
	PromoCode string
	Status    LenientPriceZoneAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientPriceZoneAssignment) IsTerminal() bool {
	switch l.Status {
	case LenientPriceZoneAssignmentStatusRetired:
		return true
	}
	return false
}

func (l *LenientPriceZoneAssignment) CanMoveTo(next LenientPriceZoneAssignmentStatus) bool {
	switch l.Status {
	case LenientPriceZoneAssignmentStatusCreated:
		switch next {
		case LenientPriceZoneAssignmentStatusValidated, LenientPriceZoneAssignmentStatusRetired:
			return true
		}
		return false
	case LenientPriceZoneAssignmentStatusValidated:
		switch next {
		case LenientPriceZoneAssignmentStatusPublished, LenientPriceZoneAssignmentStatusRetired:
			return true
		}
		return false
	case LenientPriceZoneAssignmentStatusPublished:
		return next == LenientPriceZoneAssignmentStatusRetired
	}
	return false
}

func (l *LenientPriceZoneAssignment) MoveTo(next LenientPriceZoneAssignmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient price zone assignment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientPriceZoneAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LenientPriceZoneAssignment) WeightedVolume() float64 {
	return math.Round(float64(l.Sequence)*float64(l.Limit)*100) / 100
}

func (l *LenientPriceZoneAssignment) Copy() *LenientPriceZoneAssignment {
	return &LenientPriceZoneAssignment{
		Code:      l.Code,
		Label:     l.Label,
		Active:    l.Active,
		Phone:     l.Phone,
		Ratio:     l.Ratio,
		StartsAt:  l.StartsAt,
		Rate:      l.Rate,
		Sequence:  l.Sequence,
		Limit:     l.Limit,
		PromoCode: l.PromoCode,
		Status:    l.Status,
	}
}

func (l *LenientPriceZoneAssignment) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientPriceZoneAssignment starts a lenient price zone assignment in status created.
func NewLenientPriceZoneAssignment(code string, label string) *LenientPriceZoneAssignment {
	return &LenientPriceZoneAssignment{
		Code:      code,
		Label:     label,
		Active:    false,
		Phone:     "",
		Ratio:     0.0,
		StartsAt:  0,
		Rate:      0.0,
		Sequence:  0,
		Limit:     0,
		PromoCode: "",
		Status:    LenientPriceZoneAssignmentStatusCreated,
	}
}

// LenientPriceZoneAssignmentRule is a rule a lenient price zone assignment must pass. Check returns its
// problems, or none.
type LenientPriceZoneAssignmentRule interface {
	Check(item *LenientPriceZoneAssignment) []string
}

type LenientPriceZoneAssignmentLabelLengthRule struct {
	MaxLength int
}

var _ LenientPriceZoneAssignmentRule = (*LenientPriceZoneAssignmentLabelLengthRule)(nil)

func (l *LenientPriceZoneAssignmentLabelLengthRule) Check(item *LenientPriceZoneAssignment) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceZoneAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ LenientPriceZoneAssignmentRule = (*LenientPriceZoneAssignmentCodeLengthRule)(nil)

func (l *LenientPriceZoneAssignmentCodeLengthRule) Check(item *LenientPriceZoneAssignment) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientPriceZoneAssignmentRequiredPhoneRule struct {
	Message string
}

var _ LenientPriceZoneAssignmentRule = (*LenientPriceZoneAssignmentRequiredPhoneRule)(nil)

func (l *LenientPriceZoneAssignmentRequiredPhoneRule) Check(item *LenientPriceZoneAssignment) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientPriceZoneAssignmentRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientPriceZoneAssignmentRule = (*LenientPriceZoneAssignmentRateRangeRule)(nil)

func (l *LenientPriceZoneAssignmentRateRangeRule) Check(item *LenientPriceZoneAssignment) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

// LenientPriceZoneAssignmentValidator runs every rule of a lenient price zone assignment.
type LenientPriceZoneAssignmentValidator struct {
	Rules []LenientPriceZoneAssignmentRule
}

func (l *LenientPriceZoneAssignmentValidator) Validate(item *LenientPriceZoneAssignment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientPriceZoneAssignmentValidator) RequireValid(item *LenientPriceZoneAssignment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientPriceZoneAssignmentValidator) ValidateAll(items []*LenientPriceZoneAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientPriceZoneAssignmentValidator() *LenientPriceZoneAssignmentValidator {
	return &LenientPriceZoneAssignmentValidator{
		Rules: []LenientPriceZoneAssignmentRule{
			&LenientPriceZoneAssignmentLabelLengthRule{MaxLength: 16},
			&LenientPriceZoneAssignmentCodeLengthRule{MaxLength: 3600},
			&LenientPriceZoneAssignmentRequiredPhoneRule{
				Message: "lenient price zone assignment needs this field",
			},
			&LenientPriceZoneAssignmentRateRangeRule{Min: 5.1, Max: 1526.7},
		},
	}
}

// LenientPriceZoneAssignmentStore keeps lenient price zone assignments by code.
type LenientPriceZoneAssignmentStore interface {
	Find(code string) (*LenientPriceZoneAssignment, bool)
	Save(item *LenientPriceZoneAssignment)
	Remove(code string) bool
	List() []*LenientPriceZoneAssignment
}

// MemoryLenientPriceZoneAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryLenientPriceZoneAssignmentStore struct {
	Items map[string]*LenientPriceZoneAssignment
	Order []string
}

var _ LenientPriceZoneAssignmentStore = (*MemoryLenientPriceZoneAssignmentStore)(nil)

func (m *MemoryLenientPriceZoneAssignmentStore) Find(code string) (*LenientPriceZoneAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientPriceZoneAssignmentStore) Save(item *LenientPriceZoneAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientPriceZoneAssignmentStore) Remove(code string) bool {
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

func (m *MemoryLenientPriceZoneAssignmentStore) List() []*LenientPriceZoneAssignment {
	out := []*LenientPriceZoneAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientPriceZoneAssignmentStore() LenientPriceZoneAssignmentStore {
	return &MemoryLenientPriceZoneAssignmentStore{
		Items: map[string]*LenientPriceZoneAssignment{},
		Order: []string{},
	}
}

// CachedLenientPriceZoneAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedLenientPriceZoneAssignmentStore struct {
	Inner  LenientPriceZoneAssignmentStore
	Cache  *cache.TTLCache[*LenientPriceZoneAssignment]
	Hits   int
	Misses int
}

var _ LenientPriceZoneAssignmentStore = (*CachedLenientPriceZoneAssignmentStore)(nil)

func (c *CachedLenientPriceZoneAssignmentStore) Find(code string) (*LenientPriceZoneAssignment, bool) {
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

func (c *CachedLenientPriceZoneAssignmentStore) Save(item *LenientPriceZoneAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientPriceZoneAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientPriceZoneAssignmentStore) List() []*LenientPriceZoneAssignment {
	return c.Inner.List()
}

func NewCachedLenientPriceZoneAssignmentStore(inner LenientPriceZoneAssignmentStore, ttl int, clockValue clock.Clock) LenientPriceZoneAssignmentStore {
	return &CachedLenientPriceZoneAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientPriceZoneAssignment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientPriceZoneAssignmentQuery selects lenient price zone assignments. Empty fields match all.
type LenientPriceZoneAssignmentQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (l *LenientPriceZoneAssignmentQuery) Matches(item *LenientPriceZoneAssignment) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Limit < l.MinLimit {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientPriceZoneAssignmentQuery) Apply(items []*LenientPriceZoneAssignment) []*LenientPriceZoneAssignment {
	matched := collections.Filter(items, func(candidate *LenientPriceZoneAssignment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientPriceZoneAssignments(store LenientPriceZoneAssignmentStore, query *LenientPriceZoneAssignmentQuery) []*LenientPriceZoneAssignment {
	return query.Apply(store.List())
}

// LenientPriceZoneAssignmentStep is one step of the lenient price zone assignment calculation.
type LenientPriceZoneAssignmentStep interface {
	Describe() string
	Adjust(item *LenientPriceZoneAssignment, value float64) float64
}

type FlaggedLenientPriceZoneAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientPriceZoneAssignmentStep = (*FlaggedLenientPriceZoneAssignmentAdjuster)(nil)

func (f *FlaggedLenientPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientPriceZoneAssignmentAdjuster) Adjust(item *LenientPriceZoneAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentLenientPriceZoneAssignmentAdjuster struct {
	Percent float64
}

var _ LenientPriceZoneAssignmentStep = (*PercentLenientPriceZoneAssignmentAdjuster)(nil)

func (p *PercentLenientPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientPriceZoneAssignmentAdjuster) Adjust(item *LenientPriceZoneAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLenientPriceZoneAssignmentAdjuster struct {
	Step float64
}

var _ LenientPriceZoneAssignmentStep = (*RoundingLenientPriceZoneAssignmentAdjuster)(nil)

func (r *RoundingLenientPriceZoneAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientPriceZoneAssignmentAdjuster) Adjust(item *LenientPriceZoneAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LenientPriceZoneAssignmentEngine runs the lenient price zone assignment steps in order and keeps a trace of
// each.
type LenientPriceZoneAssignmentEngine struct {
	Steps   []LenientPriceZoneAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientPriceZoneAssignmentEngine) Evaluate(item *LenientPriceZoneAssignment) float64 {
	current := item.WeightedVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientPriceZoneAssignmentEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientPriceZoneAssignmentEngine) EvaluateAll(items []*LenientPriceZoneAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLenientPriceZoneAssignmentEngine(flagsValue *flags.Registry) *LenientPriceZoneAssignmentEngine {
	return &LenientPriceZoneAssignmentEngine{
		Steps: []LenientPriceZoneAssignmentStep{
			&FlaggedLenientPriceZoneAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-price-zone-assignment-regional",
				Percent: -6.7,
			},
			&PercentLenientPriceZoneAssignmentAdjuster{Percent: -23.1},
			&RoundingLenientPriceZoneAssignmentAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 69877.2,
	}
}

// LenientPriceZoneAssignmentView how screens and exports show a lenient price zone assignment.
type LenientPriceZoneAssignmentView struct {
	CodeText      string
	Label         string
	Active        string
	Phone         string
	RatioText     string
	StartsAt      string
	Rate          string
	SequenceText  string
	Limit         string
	PromoCodeText string
	StatusLabel   string
}

func ToLenientPriceZoneAssignmentView(item *LenientPriceZoneAssignment) *LenientPriceZoneAssignmentView {
	return &LenientPriceZoneAssignmentView{
		CodeText:      item.Code,
		Label:         text.Truncate(item.Label, 80),
		Active:        fmt.Sprintf("%v", item.Active),
		Phone:         item.Phone,
		RatioText:     strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StartsAt:      strconv.Itoa(item.StartsAt),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		SequenceText:  strconv.Itoa(item.Sequence),
		Limit:         strconv.Itoa(item.Limit),
		PromoCodeText: text.Truncate(item.PromoCode, 120),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLenientPriceZoneAssignmentViews(items []*LenientPriceZoneAssignment) []*LenientPriceZoneAssignmentView {
	views := []*LenientPriceZoneAssignmentView{}
	for _, item := range items {
		views = append(views, ToLenientPriceZoneAssignmentView(item))
	}
	return views
}

func SumLenientPriceZoneAssignmentView(view *LenientPriceZoneAssignmentView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedRatio + float64(parsedStartsAt) + parsedRate, nil
}

// LenientPriceZoneAssignmentCoordinator moves lenient price zone assignments through their life cycle and
// keeps a journal of what it did.
type LenientPriceZoneAssignmentCoordinator struct {
	Store     LenientPriceZoneAssignmentStore
	Validator *LenientPriceZoneAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientPriceZoneAssignmentEngine
}

func (l *LenientPriceZoneAssignmentCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientPriceZoneAssignmentCoordinator) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient price zone assignment %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientPriceZoneAssignmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LenientPriceZoneAssignmentCoordinator) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient price zone assignment %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientPriceZoneAssignmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LenientPriceZoneAssignmentCoordinator) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient price zone assignment %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientPriceZoneAssignmentCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientPriceZoneAssignmentCoordinator(store LenientPriceZoneAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *LenientPriceZoneAssignmentCoordinator {
	return &LenientPriceZoneAssignmentCoordinator{
		Store:     store,
		Validator: DefaultLenientPriceZoneAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientPriceZoneAssignmentEngine(flagsValue),
	}
}

func LenientPriceZoneAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.23
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeLenientPriceZoneAssignmentCode puts a lenient price zone assignment code in its canonical LPZA-
// form.
func NormalizeLenientPriceZoneAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LPZA-") {
		return clean
	}
	return fmt.Sprintf("LPZA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyLenientPriceZoneAssignment names the band a lenient price zone assignment score falls in.
func ClassifyLenientPriceZoneAssignment(score float64) string {
	if score < 1.0 {
		return "high"
	}
	if score < 69.2 {
		return "elevated"
	}
	if score < 72.6 {
		return "ok"
	}
	if score < 74.7 {
		return "minimal"
	}
	return "critical"
}
