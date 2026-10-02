package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookManifestStatus where a lookbook manifest is in its life cycle.
type LookbookManifestStatus string

const (
	LookbookManifestStatusPlanned    LookbookManifestStatus = "planned"
	LookbookManifestStatusScheduled  LookbookManifestStatus = "scheduled"
	LookbookManifestStatusInProgress LookbookManifestStatus = "in_progress"
	LookbookManifestStatusCompleted  LookbookManifestStatus = "completed"
	LookbookManifestStatusCancelled  LookbookManifestStatus = "cancelled"
)

// LookbookManifest is the record of a lookbook manifest and its current status.
type LookbookManifest struct {
	Code         string
	Name         string
	Score        float64
	Channel      string
	ListPrice    float64
	SKU          string
	ContactEmail string
	Weight       float64
	WindowDays   int
	Pinned       bool
	Revision     int
	Status       LookbookManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookManifest) IsTerminal() bool {
	switch l.Status {
	case LookbookManifestStatusCancelled:
		return true
	}
	return false
}

func (l *LookbookManifest) CanMoveTo(next LookbookManifestStatus) bool {
	switch l.Status {
	case LookbookManifestStatusPlanned:
		switch next {
		case LookbookManifestStatusCancelled:
			return true
		}
		return false
	case LookbookManifestStatusScheduled:
		return next == LookbookManifestStatusInProgress || next == LookbookManifestStatusCancelled
	case LookbookManifestStatusInProgress:
		switch next {
		case LookbookManifestStatusCompleted:
			return true
		}
		return false
	case LookbookManifestStatusCompleted:
		switch next {
		case LookbookManifestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookManifest) MoveTo(next LookbookManifestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook manifest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LookbookManifest) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LookbookManifest) WeightedVolume() float64 {
	return math.Round((float64(l.WindowDays)+float64(l.Revision))*100) / 100
}

func (l *LookbookManifest) Copy() *LookbookManifest {
	return &LookbookManifest{
		Code:         l.Code,
		Name:         l.Name,
		Score:        l.Score,
		Channel:      l.Channel,
		ListPrice:    l.ListPrice,
		SKU:          l.SKU,
		ContactEmail: l.ContactEmail,
		Weight:       l.Weight,
		WindowDays:   l.WindowDays,
		Pinned:       l.Pinned,
		Revision:     l.Revision,
		Status:       l.Status,
	}
}

func (l *LookbookManifest) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLookbookManifest starts a lookbook manifest in status planned.
func NewLookbookManifest(code string, name string) *LookbookManifest {
	return &LookbookManifest{
		Code:         code,
		Name:         name,
		Score:        0.0,
		Channel:      "",
		ListPrice:    0.0,
		SKU:          "",
		ContactEmail: "",
		Weight:       0.0,
		WindowDays:   0,
		Pinned:       false,
		Revision:     0,
		Status:       LookbookManifestStatusPlanned,
	}
}

// LookbookManifestRule is a rule a lookbook manifest must pass. Check returns its problems, or none.
type LookbookManifestRule interface {
	Check(item *LookbookManifest) []string
}

type LookbookManifestAllowedNameRule struct {
	Allowed []string
}

var _ LookbookManifestRule = (*LookbookManifestAllowedNameRule)(nil)

func (l *LookbookManifestAllowedNameRule) Check(item *LookbookManifest) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type LookbookManifestNameLengthRule struct {
	MaxLength int
}

var _ LookbookManifestRule = (*LookbookManifestNameLengthRule)(nil)

func (l *LookbookManifestNameLengthRule) Check(item *LookbookManifest) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookManifestListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookManifestRule = (*LookbookManifestListPriceRangeRule)(nil)

func (l *LookbookManifestListPriceRangeRule) Check(item *LookbookManifest) []string {
	value := item.ListPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, l.Max))
	}
	return problems
}

// LookbookManifestValidator runs every rule of a lookbook manifest.
type LookbookManifestValidator struct {
	Rules []LookbookManifestRule
}

func (l *LookbookManifestValidator) Validate(item *LookbookManifest) []string {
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

func (l *LookbookManifestValidator) RequireValid(item *LookbookManifest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookManifestValidator) ValidateAll(items []*LookbookManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookManifestValidator() *LookbookManifestValidator {
	return &LookbookManifestValidator{
		Rules: []LookbookManifestRule{
			&LookbookManifestAllowedNameRule{Allowed: []string{"regional", "fallback", "seasonal"}},
			&LookbookManifestNameLengthRule{MaxLength: 120},
			&LookbookManifestListPriceRangeRule{Min: 3.2, Max: 1412.8},
		},
	}
}

// LookbookManifestStore keeps lookbook manifests by code.
type LookbookManifestStore interface {
	Find(code string) (*LookbookManifest, bool)
	Save(item *LookbookManifest)
	Remove(code string) bool
	List() []*LookbookManifest
}

// MemoryLookbookManifestStore keeps records in memory, in the order they were first saved.
type MemoryLookbookManifestStore struct {
	Items map[string]*LookbookManifest
	Order []string
}

var _ LookbookManifestStore = (*MemoryLookbookManifestStore)(nil)

func (m *MemoryLookbookManifestStore) Find(code string) (*LookbookManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookManifestStore) Save(item *LookbookManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookManifestStore) Remove(code string) bool {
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

func (m *MemoryLookbookManifestStore) List() []*LookbookManifest {
	out := []*LookbookManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookManifestStore() LookbookManifestStore {
	return &MemoryLookbookManifestStore{Items: map[string]*LookbookManifest{}, Order: []string{}}
}

// CachedLookbookManifestStore serves reads from a short-lived cache in front of another store.
type CachedLookbookManifestStore struct {
	Inner  LookbookManifestStore
	Cache  *cache.TTLCache[*LookbookManifest]
	Hits   int
	Misses int
}

var _ LookbookManifestStore = (*CachedLookbookManifestStore)(nil)

func (c *CachedLookbookManifestStore) Find(code string) (*LookbookManifest, bool) {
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

func (c *CachedLookbookManifestStore) Save(item *LookbookManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookManifestStore) List() []*LookbookManifest {
	return c.Inner.List()
}

func NewCachedLookbookManifestStore(inner LookbookManifestStore, ttl int, clockValue clock.Clock) LookbookManifestStore {
	return &CachedLookbookManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookManifestQuery selects lookbook manifests. Empty fields match all.
type LookbookManifestQuery struct {
	Channel     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (l *LookbookManifestQuery) Matches(item *LookbookManifest) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Revision < l.MinRevision {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookManifestQuery) Apply(items []*LookbookManifest) []*LookbookManifest {
	matched := collections.Filter(items, func(candidate *LookbookManifest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookManifests(store LookbookManifestStore, query *LookbookManifestQuery) []*LookbookManifest {
	return query.Apply(store.List())
}

// LookbookManifestModifier is one step of the lookbook manifest calculation.
type LookbookManifestModifier interface {
	Describe() string
	Adjust(item *LookbookManifest, value float64) float64
}

type RoundingLookbookManifestAdjuster struct {
	Step float64
}

var _ LookbookManifestModifier = (*RoundingLookbookManifestAdjuster)(nil)

func (r *RoundingLookbookManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookManifestAdjuster) Adjust(item *LookbookManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentLookbookManifestAdjuster struct {
	Percent float64
}

var _ LookbookManifestModifier = (*PercentLookbookManifestAdjuster)(nil)

func (p *PercentLookbookManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookManifestAdjuster) Adjust(item *LookbookManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLookbookManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookManifestModifier = (*FlaggedLookbookManifestAdjuster)(nil)

func (f *FlaggedLookbookManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookManifestAdjuster) Adjust(item *LookbookManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelLookbookManifestAdjuster struct {
	Factors map[string]float64
}

var _ LookbookManifestModifier = (*ChannelLookbookManifestAdjuster)(nil)

func (c *ChannelLookbookManifestAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelLookbookManifestAdjuster) Adjust(item *LookbookManifest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type LookbookManifestListPriceOffsetAdjuster struct {
	Weight float64
}

var _ LookbookManifestModifier = (*LookbookManifestListPriceOffsetAdjuster)(nil)

func (l *LookbookManifestListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", l.Weight)
}

func (l *LookbookManifestListPriceOffsetAdjuster) Adjust(item *LookbookManifest, value float64) float64 {
	return value + item.ListPrice*l.Weight
}

type MinimumLookbookManifestAdjuster struct {
	Minimum float64
}

var _ LookbookManifestModifier = (*MinimumLookbookManifestAdjuster)(nil)

func (m *MinimumLookbookManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookManifestAdjuster) Adjust(item *LookbookManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LookbookManifestEngine runs the lookbook manifest steps in order and keeps a trace of each.
type LookbookManifestEngine struct {
	Steps   []LookbookManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookManifestEngine) Price(item *LookbookManifest) float64 {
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

func (l *LookbookManifestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookManifestEngine) EvaluateAll(items []*LookbookManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLookbookManifestEngine(flagsValue *flags.Registry) *LookbookManifestEngine {
	return &LookbookManifestEngine{
		Steps: []LookbookManifestModifier{
			&RoundingLookbookManifestAdjuster{Step: 5.0},
			&PercentLookbookManifestAdjuster{Percent: 22.3},
			&FlaggedLookbookManifestAdjuster{Flags: flagsValue, Flag: "lookbook-manifest-tiered", Percent: 3.1},
			&ChannelLookbookManifestAdjuster{Factors: map[string]float64{"south": 1.21}},
			&LookbookManifestListPriceOffsetAdjuster{Weight: 0.99},
			&MinimumLookbookManifestAdjuster{Minimum: 13.1},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 2367.2,
	}
}

// LookbookManifestView how screens and exports show a lookbook manifest.
type LookbookManifestView struct {
	Code         string
	NameText     string
	Score        string
	ChannelText  string
	ListPrice    string
	SKUText      string
	ContactEmail string
	Weight       string
	WindowDays   string
	Pinned       string
	Revision     string
	StatusLabel  string
}

func ToLookbookManifestView(item *LookbookManifest) *LookbookManifestView {
	return &LookbookManifestView{
		Code:         item.Code,
		NameText:     text.Truncate(item.Name, 80),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		ChannelText:  item.Channel,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		SKUText:      item.SKU,
		ContactEmail: item.ContactEmail,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		WindowDays:   strconv.Itoa(item.WindowDays),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookManifestViews(items []*LookbookManifest) []*LookbookManifestView {
	views := []*LookbookManifestView{}
	for _, item := range items {
		views = append(views, ToLookbookManifestView(item))
	}
	return views
}

func SumLookbookManifestView(view *LookbookManifestView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedScore + parsedListPrice + parsedWeight, nil
}

// LookbookManifestService moves lookbook manifests through their life cycle and keeps a journal of what it
// did.
type LookbookManifestService struct {
	Store     LookbookManifestStore
	Validator *LookbookManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookManifestEngine
}

func (l *LookbookManifestService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookManifestService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook manifest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookManifestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *LookbookManifestService) Settle(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook manifest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookManifestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *LookbookManifestService) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook manifest %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookManifestService) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLookbookManifestService(store LookbookManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *LookbookManifestService {
	return &LookbookManifestService{
		Store:     store,
		Validator: DefaultLookbookManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookManifestEngine(flagsValue),
	}
}

func LookbookManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// NormalizeLookbookManifestCode puts a lookbook manifest code in its canonical LM- form.
func NormalizeLookbookManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LM-") {
		return clean
	}
	return fmt.Sprintf("LM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeLookbookManifest runs the default retry policy against a probe that succeeds late.
func ProbeLookbookManifest() int {
	policy := retry.DefaultPolicy("lookbook-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LookbookManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.19
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
