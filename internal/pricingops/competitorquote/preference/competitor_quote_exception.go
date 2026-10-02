package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteExceptionStatus where a competitor quote exception is in its life cycle.
type CompetitorQuoteExceptionStatus string

const (
	CompetitorQuoteExceptionStatusRequested CompetitorQuoteExceptionStatus = "requested"
	CompetitorQuoteExceptionStatusGranted   CompetitorQuoteExceptionStatus = "granted"
	CompetitorQuoteExceptionStatusRevoked   CompetitorQuoteExceptionStatus = "revoked"
	CompetitorQuoteExceptionStatusExpired   CompetitorQuoteExceptionStatus = "expired"
)

// CompetitorQuoteException is one competitor quote exception, with what the planners need to act on it.
type CompetitorQuoteException struct {
	Code     string
	Label    string
	Pinned   bool
	Weight   float64
	Quantity int
	Locale   string
	Ratio    float64
	Status   CompetitorQuoteExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteException) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteExceptionStatusExpired:
		return true
	}
	return false
}

func (c *CompetitorQuoteException) CanMoveTo(next CompetitorQuoteExceptionStatus) bool {
	switch c.Status {
	case CompetitorQuoteExceptionStatusRequested:
		switch next {
		case CompetitorQuoteExceptionStatusGranted:
			return true
		}
		return false
	case CompetitorQuoteExceptionStatusGranted:
		return next == CompetitorQuoteExceptionStatusExpired
	case CompetitorQuoteExceptionStatusRevoked:
		switch next {
		case CompetitorQuoteExceptionStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteException) MoveTo(next CompetitorQuoteExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "competitor quote exception", c.Code)
}

func (c *CompetitorQuoteException) AdjustedLoad() float64 {
	return math.Round((float64(c.Quantity)-c.Ratio)*100) / 100
}

func (c *CompetitorQuoteException) Copy() *CompetitorQuoteException {
	return &CompetitorQuoteException{
		Code:     c.Code,
		Label:    c.Label,
		Pinned:   c.Pinned,
		Weight:   c.Weight,
		Quantity: c.Quantity,
		Locale:   c.Locale,
		Ratio:    c.Ratio,
		Status:   c.Status,
	}
}

func (c *CompetitorQuoteException) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCompetitorQuoteException starts a competitor quote exception in status requested.
func NewCompetitorQuoteException(code string, label string) *CompetitorQuoteException {
	return &CompetitorQuoteException{
		Code:     code,
		Label:    label,
		Pinned:   false,
		Weight:   0.0,
		Quantity: 0,
		Locale:   "",
		Ratio:    0.0,
		Status:   CompetitorQuoteExceptionStatusRequested,
	}
}

// CompetitorQuoteExceptionRule is a rule a competitor quote exception must pass. Check returns its problems,
// or none.
type CompetitorQuoteExceptionRule interface {
	Check(item *CompetitorQuoteException) []string
}

type CompetitorQuoteExceptionPinnedGuardRule struct {
	Limit float64
}

var _ CompetitorQuoteExceptionRule = (*CompetitorQuoteExceptionPinnedGuardRule)(nil)

func (c *CompetitorQuoteExceptionPinnedGuardRule) Check(item *CompetitorQuoteException) []string {
	if item.Pinned && item.Weight > c.Limit {
		return []string{fmt.Sprintf("weight %v exceeds %v while pinned", item.Weight, c.Limit)}
	}
	return []string{}
}

type CompetitorQuoteExceptionQuantityRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteExceptionRule = (*CompetitorQuoteExceptionQuantityRangeRule)(nil)

func (c *CompetitorQuoteExceptionQuantityRangeRule) Check(item *CompetitorQuoteException) []string {
	value := item.Quantity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteExceptionWeightRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteExceptionRule = (*CompetitorQuoteExceptionWeightRangeRule)(nil)

func (c *CompetitorQuoteExceptionWeightRangeRule) Check(item *CompetitorQuoteException) []string {
	value := item.Weight
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteExceptionAllowedLabelRule struct {
	Allowed []string
}

var _ CompetitorQuoteExceptionRule = (*CompetitorQuoteExceptionAllowedLabelRule)(nil)

func (c *CompetitorQuoteExceptionAllowedLabelRule) Check(item *CompetitorQuoteException) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is inconsistent", item.Label)}
	}
	return []string{}
}

type CompetitorQuoteExceptionCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteExceptionRule = (*CompetitorQuoteExceptionCodeLengthRule)(nil)

func (c *CompetitorQuoteExceptionCodeLengthRule) Check(item *CompetitorQuoteException) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CompetitorQuoteExceptionValidator runs every rule of a competitor quote exception.
type CompetitorQuoteExceptionValidator struct {
	Rules []CompetitorQuoteExceptionRule
}

func (c *CompetitorQuoteExceptionValidator) Validate(item *CompetitorQuoteException) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteExceptionValidator) RequireValid(item *CompetitorQuoteException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteExceptionValidator) ValidateAll(items []*CompetitorQuoteException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteExceptionValidator() *CompetitorQuoteExceptionValidator {
	return &CompetitorQuoteExceptionValidator{
		Rules: []CompetitorQuoteExceptionRule{
			&CompetitorQuoteExceptionPinnedGuardRule{Limit: 5.5},
			&CompetitorQuoteExceptionQuantityRangeRule{Min: 16, Max: 80},
			&CompetitorQuoteExceptionWeightRangeRule{Min: 7.1, Max: 4939.1},
			&CompetitorQuoteExceptionAllowedLabelRule{Allowed: []string{"capped", "default", "primary"}},
			&CompetitorQuoteExceptionCodeLengthRule{MaxLength: 255},
		},
	}
}

// CompetitorQuoteExceptionStore keeps competitor quote exceptions by code.
type CompetitorQuoteExceptionStore interface {
	Find(code string) (*CompetitorQuoteException, bool)
	Save(item *CompetitorQuoteException)
	Remove(code string) bool
	List() []*CompetitorQuoteException
}

// MemoryCompetitorQuoteExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteExceptionStore struct {
	Items map[string]*CompetitorQuoteException
	Order []string
}

var _ CompetitorQuoteExceptionStore = (*MemoryCompetitorQuoteExceptionStore)(nil)

func (m *MemoryCompetitorQuoteExceptionStore) Find(code string) (*CompetitorQuoteException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteExceptionStore) Save(item *CompetitorQuoteException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteExceptionStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteExceptionStore) List() []*CompetitorQuoteException {
	out := []*CompetitorQuoteException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteExceptionStore() CompetitorQuoteExceptionStore {
	return &MemoryCompetitorQuoteExceptionStore{
		Items: map[string]*CompetitorQuoteException{},
		Order: []string{},
	}
}

// CachedCompetitorQuoteExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteExceptionStore struct {
	Inner  CompetitorQuoteExceptionStore
	Cache  *cache.TTLCache[*CompetitorQuoteException]
	Hits   int
	Misses int
}

var _ CompetitorQuoteExceptionStore = (*CachedCompetitorQuoteExceptionStore)(nil)

func (c *CachedCompetitorQuoteExceptionStore) Find(code string) (*CompetitorQuoteException, bool) {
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

func (c *CachedCompetitorQuoteExceptionStore) Save(item *CompetitorQuoteException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteExceptionStore) List() []*CompetitorQuoteException {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteExceptionStore(inner CompetitorQuoteExceptionStore, ttl int, clockValue clock.Clock) CompetitorQuoteExceptionStore {
	return &CachedCompetitorQuoteExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteExceptionQuery selects competitor quote exceptions. Empty fields match all.
type CompetitorQuoteExceptionQuery struct {
	Locale   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (c *CompetitorQuoteExceptionQuery) Matches(item *CompetitorQuoteException) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.Ratio < c.MinRatio {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteExceptionQuery) Apply(items []*CompetitorQuoteException) []*CompetitorQuoteException {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteExceptions(store CompetitorQuoteExceptionStore, query *CompetitorQuoteExceptionQuery) []*CompetitorQuoteException {
	return query.Apply(store.List())
}

// CompetitorQuoteExceptionStep is one step of the competitor quote exception calculation.
type CompetitorQuoteExceptionStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteException, value float64) float64
}

type CapCompetitorQuoteExceptionAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteExceptionStep = (*CapCompetitorQuoteExceptionAdjuster)(nil)

func (c *CapCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteExceptionAdjuster) Adjust(item *CompetitorQuoteException, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleCompetitorQuoteExceptionAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteExceptionStep = (*LocaleCompetitorQuoteExceptionAdjuster)(nil)

func (l *LocaleCompetitorQuoteExceptionAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleCompetitorQuoteExceptionAdjuster) Adjust(item *CompetitorQuoteException, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedCompetitorQuoteExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteExceptionStep = (*FlaggedCompetitorQuoteExceptionAdjuster)(nil)

func (f *FlaggedCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteExceptionAdjuster) Adjust(item *CompetitorQuoteException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CompetitorQuoteExceptionWeightOffsetAdjuster struct {
	Weight float64
}

var _ CompetitorQuoteExceptionStep = (*CompetitorQuoteExceptionWeightOffsetAdjuster)(nil)

func (c *CompetitorQuoteExceptionWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", c.Weight)
}

func (c *CompetitorQuoteExceptionWeightOffsetAdjuster) Adjust(item *CompetitorQuoteException, value float64) float64 {
	return value + item.Weight*c.Weight
}

type TieredCompetitorQuoteExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteExceptionStep = (*TieredCompetitorQuoteExceptionAdjuster)(nil)

func (tcqea *TieredCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqea.Bounds))
}

func (tcqea *TieredCompetitorQuoteExceptionAdjuster) Adjust(item *CompetitorQuoteException, value float64) float64 {
	for index := range len(tcqea.Bounds) {
		if value <= tcqea.Bounds[index] && index < len(tcqea.Rates) {
			return value * tcqea.Rates[index]
		}
	}
	return value
}

type MinimumCompetitorQuoteExceptionAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteExceptionStep = (*MinimumCompetitorQuoteExceptionAdjuster)(nil)

func (m *MinimumCompetitorQuoteExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteExceptionAdjuster) Adjust(item *CompetitorQuoteException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CompetitorQuoteExceptionEngine runs the competitor quote exception steps in order and keeps a trace of
// each.
type CompetitorQuoteExceptionEngine struct {
	Steps   []CompetitorQuoteExceptionStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteExceptionEngine) Run(item *CompetitorQuoteException) float64 {
	current := item.AdjustedLoad()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteExceptionEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteExceptionEngine) EvaluateAll(items []*CompetitorQuoteException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteExceptionEngine(flagsValue *flags.Registry) *CompetitorQuoteExceptionEngine {
	return &CompetitorQuoteExceptionEngine{
		Steps: []CompetitorQuoteExceptionStep{
			&CapCompetitorQuoteExceptionAdjuster{Cap: 14922.0},
			&LocaleCompetitorQuoteExceptionAdjuster{Factors: map[string]float64{"south": 1.0}},
			&FlaggedCompetitorQuoteExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-exception-global",
				Percent: 6.4,
			},
			&CompetitorQuoteExceptionWeightOffsetAdjuster{Weight: 1.29},
			&TieredCompetitorQuoteExceptionAdjuster{
				Bounds: []float64{627.0, 3413.0, 6428.0},
				Rates:  []float64{1.03, 1.0, 1.03},
			},
			&MinimumCompetitorQuoteExceptionAdjuster{Minimum: 1.9},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 9303.9,
	}
}

// CompetitorQuoteExceptionManager moves competitor quote exceptions through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteExceptionManager struct {
	Store     CompetitorQuoteExceptionStore
	Validator *CompetitorQuoteExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CompetitorQuoteExceptionEngine
}

func (c *CompetitorQuoteExceptionManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteExceptionManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote exception %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteExceptionStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CompetitorQuoteExceptionManager) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote exception %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteExceptionStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteExceptionManager) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("competitor quote exception %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CompetitorQuoteExceptionManager) Scan(cutoff int) int {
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

func NewCompetitorQuoteExceptionManager(store CompetitorQuoteExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *CompetitorQuoteExceptionManager {
	return &CompetitorQuoteExceptionManager{
		Store:     store,
		Validator: DefaultCompetitorQuoteExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCompetitorQuoteExceptionEngine(flagsValue),
	}
}

func CompetitorQuoteExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeCompetitorQuoteExceptionCode puts a competitor quote exception code in its canonical CQE- form.
func NormalizeCompetitorQuoteExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQE-") {
		return clean
	}
	return fmt.Sprintf("CQE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCompetitorQuoteException names the band a competitor quote exception score falls in.
func ClassifyCompetitorQuoteException(score float64) string {
	if score < 7.5 {
		return "minimal"
	}
	if score < 8.0 {
		return "medium"
	}
	if score < 31.9 {
		return "low"
	}
	if score < 41.8 {
		return "high"
	}
	return "watch"
}
