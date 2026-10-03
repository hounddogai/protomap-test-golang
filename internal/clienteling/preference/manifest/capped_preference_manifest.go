package manifest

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

// CappedPreferenceManifestStatus where a capped preference manifest is in its life cycle.
type CappedPreferenceManifestStatus string

const (
	CappedPreferenceManifestStatusNew     CappedPreferenceManifestStatus = "new"
	CappedPreferenceManifestStatusQueued  CappedPreferenceManifestStatus = "queued"
	CappedPreferenceManifestStatusRunning CappedPreferenceManifestStatus = "running"
	CappedPreferenceManifestStatusDone    CappedPreferenceManifestStatus = "done"
	CappedPreferenceManifestStatusFailed  CappedPreferenceManifestStatus = "failed"
)

// CappedPreferenceManifest is the record of a capped preference manifest and its current status.
type CappedPreferenceManifest struct {
	Code         string
	Title        string
	Discount     float64
	ContactEmail string
	Aisle        string
	Status       CappedPreferenceManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPreferenceManifest) IsTerminal() bool {
	switch c.Status {
	case CappedPreferenceManifestStatusFailed:
		return true
	}
	return false
}

func (c *CappedPreferenceManifest) CanMoveTo(next CappedPreferenceManifestStatus) bool {
	switch c.Status {
	case CappedPreferenceManifestStatusNew:
		switch next {
		case CappedPreferenceManifestStatusQueued, CappedPreferenceManifestStatusRunning:
			return true
		}
		return false
	case CappedPreferenceManifestStatusQueued:
		return next == CappedPreferenceManifestStatusFailed
	case CappedPreferenceManifestStatusRunning:
		switch next {
		case CappedPreferenceManifestStatusDone, CappedPreferenceManifestStatusFailed:
			return true
		}
		return false
	case CappedPreferenceManifestStatusDone:
		switch next {
		case CappedPreferenceManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedPreferenceManifest) MoveTo(next CappedPreferenceManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped preference manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedPreferenceManifest) Label() string {
	return fmt.Sprintf("%v %v", "capped preference manifest", c.Code)
}

func (c *CappedPreferenceManifest) MeasuredValue() float64 {
	return c.Discount
}

func (c *CappedPreferenceManifest) Copy() *CappedPreferenceManifest {
	return &CappedPreferenceManifest{
		Code:         c.Code,
		Title:        c.Title,
		Discount:     c.Discount,
		ContactEmail: c.ContactEmail,
		Aisle:        c.Aisle,
		Status:       c.Status,
	}
}

func (c *CappedPreferenceManifest) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedPreferenceManifest starts a capped preference manifest in status new.
func NewCappedPreferenceManifest(code string, title string) *CappedPreferenceManifest {
	return &CappedPreferenceManifest{
		Code:         code,
		Title:        title,
		Discount:     0.0,
		ContactEmail: "",
		Aisle:        "",
		Status:       CappedPreferenceManifestStatusNew,
	}
}

// CappedPreferenceManifestRule is a rule a capped preference manifest must pass. Check returns its problems,
// or none.
type CappedPreferenceManifestRule interface {
	Check(item *CappedPreferenceManifest) []string
}

type CappedPreferenceManifestCodeLengthRule struct {
	MaxLength int
}

var _ CappedPreferenceManifestRule = (*CappedPreferenceManifestCodeLengthRule)(nil)

func (c *CappedPreferenceManifestCodeLengthRule) Check(item *CappedPreferenceManifest) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedPreferenceManifestRequiredCodeRule struct {
	Message string
}

var _ CappedPreferenceManifestRule = (*CappedPreferenceManifestRequiredCodeRule)(nil)

func (c *CappedPreferenceManifestRequiredCodeRule) Check(item *CappedPreferenceManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPreferenceManifestDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ CappedPreferenceManifestRule = (*CappedPreferenceManifestDiscountRangeRule)(nil)

func (c *CappedPreferenceManifestDiscountRangeRule) Check(item *CappedPreferenceManifest) []string {
	value := item.Discount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedPreferenceManifestCodePrefixRule struct {
	Prefix string
}

var _ CappedPreferenceManifestRule = (*CappedPreferenceManifestCodePrefixRule)(nil)

func (c *CappedPreferenceManifestCodePrefixRule) Check(item *CappedPreferenceManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedPreferenceManifestRequiredAisleRule struct {
	Message string
}

var _ CappedPreferenceManifestRule = (*CappedPreferenceManifestRequiredAisleRule)(nil)

func (c *CappedPreferenceManifestRequiredAisleRule) Check(item *CappedPreferenceManifest) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedPreferenceManifestValidator runs every rule of a capped preference manifest.
type CappedPreferenceManifestValidator struct {
	Rules []CappedPreferenceManifestRule
}

func (c *CappedPreferenceManifestValidator) Validate(item *CappedPreferenceManifest) []string {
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

func (c *CappedPreferenceManifestValidator) RequireValid(item *CappedPreferenceManifest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPreferenceManifestValidator) ValidateAll(items []*CappedPreferenceManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPreferenceManifestValidator() *CappedPreferenceManifestValidator {
	return &CappedPreferenceManifestValidator{
		Rules: []CappedPreferenceManifestRule{
			&CappedPreferenceManifestCodeLengthRule{MaxLength: 16},
			&CappedPreferenceManifestRequiredCodeRule{Message: "capped preference manifest needs this field"},
			&CappedPreferenceManifestDiscountRangeRule{Min: 7.2, Max: 1653.6},
			&CappedPreferenceManifestCodePrefixRule{Prefix: "X"},
			&CappedPreferenceManifestRequiredAisleRule{Message: "capped preference manifest needs this field"},
		},
	}
}

// CappedPreferenceManifestStore keeps capped preference manifests by code.
type CappedPreferenceManifestStore interface {
	Find(code string) (*CappedPreferenceManifest, bool)
	Save(item *CappedPreferenceManifest)
	Remove(code string) bool
	List() []*CappedPreferenceManifest
}

// MemoryCappedPreferenceManifestStore keeps records in memory, in the order they were first saved.
type MemoryCappedPreferenceManifestStore struct {
	Items map[string]*CappedPreferenceManifest
	Order []string
}

var _ CappedPreferenceManifestStore = (*MemoryCappedPreferenceManifestStore)(nil)

func (m *MemoryCappedPreferenceManifestStore) Find(code string) (*CappedPreferenceManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPreferenceManifestStore) Save(item *CappedPreferenceManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPreferenceManifestStore) Remove(code string) bool {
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

func (m *MemoryCappedPreferenceManifestStore) List() []*CappedPreferenceManifest {
	out := []*CappedPreferenceManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPreferenceManifestStore() CappedPreferenceManifestStore {
	return &MemoryCappedPreferenceManifestStore{
		Items: map[string]*CappedPreferenceManifest{},
		Order: []string{},
	}
}

// CachedCappedPreferenceManifestStore serves reads from a short-lived cache in front of another store.
type CachedCappedPreferenceManifestStore struct {
	Inner  CappedPreferenceManifestStore
	Cache  *cache.TTLCache[*CappedPreferenceManifest]
	Hits   int
	Misses int
}

var _ CappedPreferenceManifestStore = (*CachedCappedPreferenceManifestStore)(nil)

func (c *CachedCappedPreferenceManifestStore) Find(code string) (*CappedPreferenceManifest, bool) {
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

func (c *CachedCappedPreferenceManifestStore) Save(item *CappedPreferenceManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPreferenceManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPreferenceManifestStore) List() []*CappedPreferenceManifest {
	return c.Inner.List()
}

func NewCachedCappedPreferenceManifestStore(inner CappedPreferenceManifestStore, ttl int, clockValue clock.Clock) CappedPreferenceManifestStore {
	return &CachedCappedPreferenceManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPreferenceManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPreferenceManifestQuery selects capped preference manifests. Empty fields match all.
type CappedPreferenceManifestQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CappedPreferenceManifestQuery) Matches(item *CappedPreferenceManifest) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPreferenceManifestQuery) Apply(items []*CappedPreferenceManifest) []*CappedPreferenceManifest {
	matched := collections.Filter(items, func(candidate *CappedPreferenceManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPreferenceManifests(store CappedPreferenceManifestStore, query *CappedPreferenceManifestQuery) []*CappedPreferenceManifest {
	return query.Apply(store.List())
}

// CappedPreferenceManifestModifier is one step of the capped preference manifest calculation.
type CappedPreferenceManifestModifier interface {
	Describe() string
	Adjust(item *CappedPreferenceManifest, value float64) float64
}

type TitleCappedPreferenceManifestAdjuster struct {
	Factors map[string]float64
}

var _ CappedPreferenceManifestModifier = (*TitleCappedPreferenceManifestAdjuster)(nil)

func (tcpma *TitleCappedPreferenceManifestAdjuster) Describe() string {
	return "by title"
}

func (tcpma *TitleCappedPreferenceManifestAdjuster) Adjust(item *CappedPreferenceManifest, value float64) float64 {
	factor, ok := tcpma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedCappedPreferenceManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedPreferenceManifestModifier = (*FlaggedCappedPreferenceManifestAdjuster)(nil)

func (f *FlaggedCappedPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedPreferenceManifestAdjuster) Adjust(item *CappedPreferenceManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCappedPreferenceManifestAdjuster struct {
	Step float64
}

var _ CappedPreferenceManifestModifier = (*RoundingCappedPreferenceManifestAdjuster)(nil)

func (r *RoundingCappedPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedPreferenceManifestAdjuster) Adjust(item *CappedPreferenceManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCappedPreferenceManifestAdjuster struct {
	Minimum float64
}

var _ CappedPreferenceManifestModifier = (*MinimumCappedPreferenceManifestAdjuster)(nil)

func (m *MinimumCappedPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedPreferenceManifestAdjuster) Adjust(item *CappedPreferenceManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedPreferenceManifestEngine runs the capped preference manifest steps in order and keeps a trace of
// each.
type CappedPreferenceManifestEngine struct {
	Steps   []CappedPreferenceManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedPreferenceManifestEngine) Run(item *CappedPreferenceManifest) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedPreferenceManifestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedPreferenceManifestEngine) EvaluateAll(items []*CappedPreferenceManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCappedPreferenceManifestEngine(flagsValue *flags.Registry) *CappedPreferenceManifestEngine {
	return &CappedPreferenceManifestEngine{
		Steps: []CappedPreferenceManifestModifier{
			&TitleCappedPreferenceManifestAdjuster{Factors: map[string]float64{"south": 0.91, "east": 0.74}},
			&FlaggedCappedPreferenceManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-preference-manifest-primary",
				Percent: -1.8,
			},
			&RoundingCappedPreferenceManifestAdjuster{Step: 0.25},
			&MinimumCappedPreferenceManifestAdjuster{Minimum: 23.3},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 2820.7,
	}
}

// CappedPreferenceManifestView how screens and exports show a capped preference manifest.
type CappedPreferenceManifestView struct {
	CodeText     string
	Title        string
	Discount     string
	ContactEmail string
	Aisle        string
	StatusLabel  string
}

func ToCappedPreferenceManifestView(item *CappedPreferenceManifest) *CappedPreferenceManifestView {
	return &CappedPreferenceManifestView{
		CodeText:     item.Code,
		Title:        text.Truncate(item.Title, 40),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		Aisle:        item.Aisle,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedPreferenceManifestViews(items []*CappedPreferenceManifest) []*CappedPreferenceManifestView {
	views := []*CappedPreferenceManifestView{}
	for _, item := range items {
		views = append(views, ToCappedPreferenceManifestView(item))
	}
	return views
}

func SumCappedPreferenceManifestView(view *CappedPreferenceManifestView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// CappedPreferenceManifestWorkflow moves capped preference manifests through their life cycle and keeps a
// journal of what it did.
type CappedPreferenceManifestWorkflow struct {
	Store     CappedPreferenceManifestStore
	Validator *CappedPreferenceManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedPreferenceManifestEngine
}

func (c *CappedPreferenceManifestWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedPreferenceManifestWorkflow) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped preference manifest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedPreferenceManifestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CappedPreferenceManifestWorkflow) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped preference manifest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedPreferenceManifestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CappedPreferenceManifestWorkflow) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped preference manifest %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedPreferenceManifestWorkflow) ReviewStale(cutoff int) int {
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

func NewCappedPreferenceManifestWorkflow(store CappedPreferenceManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedPreferenceManifestWorkflow {
	return &CappedPreferenceManifestWorkflow{
		Store:     store,
		Validator: DefaultCappedPreferenceManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedPreferenceManifestEngine(flagsValue),
	}
}

// ClassifyCappedPreferenceManifest names the band a capped preference manifest score falls in.
func ClassifyCappedPreferenceManifest(score float64) string {
	if score < 18.1 {
		return "ok"
	}
	if score < 45.1 {
		return "minimal"
	}
	if score < 56.6 {
		return "critical"
	}
	if score < 65.9 {
		return "high"
	}
	return "medium"
}

func CappedPreferenceManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
