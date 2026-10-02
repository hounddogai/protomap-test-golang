package profile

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

// CappedCatalogFeedExceptionStatus where a capped catalog feed exception is in its life cycle.
type CappedCatalogFeedExceptionStatus string

const (
	CappedCatalogFeedExceptionStatusPlanned    CappedCatalogFeedExceptionStatus = "planned"
	CappedCatalogFeedExceptionStatusScheduled  CappedCatalogFeedExceptionStatus = "scheduled"
	CappedCatalogFeedExceptionStatusInProgress CappedCatalogFeedExceptionStatus = "in_progress"
	CappedCatalogFeedExceptionStatusCompleted  CappedCatalogFeedExceptionStatus = "completed"
	CappedCatalogFeedExceptionStatusCancelled  CappedCatalogFeedExceptionStatus = "cancelled"
)

// CappedCatalogFeedException is one capped catalog feed exception, with what the planners need to act on it.
type CappedCatalogFeedException struct {
	Code         string
	Label        string
	Ceiling      float64
	Name         string
	ExpiresAt    int
	Tags         []string
	Amount       float64
	ContactEmail string
	Status       CappedCatalogFeedExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedCatalogFeedException) IsTerminal() bool {
	switch c.Status {
	case CappedCatalogFeedExceptionStatusCancelled:
		return true
	}
	return false
}

func (c *CappedCatalogFeedException) CanMoveTo(next CappedCatalogFeedExceptionStatus) bool {
	switch c.Status {
	case CappedCatalogFeedExceptionStatusPlanned:
		switch next {
		case CappedCatalogFeedExceptionStatusScheduled:
			return true
		}
		return false
	case CappedCatalogFeedExceptionStatusScheduled:
		switch next {
		case CappedCatalogFeedExceptionStatusCompleted, CappedCatalogFeedExceptionStatusCancelled:
			return true
		}
		return false
	case CappedCatalogFeedExceptionStatusInProgress:
		switch next {
		case CappedCatalogFeedExceptionStatusCompleted, CappedCatalogFeedExceptionStatusCancelled:
			return true
		}
		return false
	case CappedCatalogFeedExceptionStatusCompleted:
		switch next {
		case CappedCatalogFeedExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CappedCatalogFeedException) MoveTo(next CappedCatalogFeedExceptionStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped catalog feed exception %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CappedCatalogFeedException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "capped catalog feed exception", c.Code)
}

func (c *CappedCatalogFeedException) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CappedCatalogFeedException) WeightedVolume() float64 {
	return math.Round((c.Amount+c.Ceiling)*100) / 100
}

func (c *CappedCatalogFeedException) Copy() *CappedCatalogFeedException {
	return &CappedCatalogFeedException{
		Code:         c.Code,
		Label:        c.Label,
		Ceiling:      c.Ceiling,
		Name:         c.Name,
		ExpiresAt:    c.ExpiresAt,
		Tags:         c.Tags,
		Amount:       c.Amount,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *CappedCatalogFeedException) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedCatalogFeedException starts a capped catalog feed exception in status planned.
func NewCappedCatalogFeedException(code string, label string) *CappedCatalogFeedException {
	return &CappedCatalogFeedException{
		Code:         code,
		Label:        label,
		Ceiling:      0.0,
		Name:         "",
		ExpiresAt:    0,
		Tags:         []string{},
		Amount:       0.0,
		ContactEmail: "",
		Status:       CappedCatalogFeedExceptionStatusPlanned,
	}
}

// CappedCatalogFeedExceptionRule is a rule a capped catalog feed exception must pass. Check returns its
// problems, or none.
type CappedCatalogFeedExceptionRule interface {
	Check(item *CappedCatalogFeedException) []string
}

type CappedCatalogFeedExceptionExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ CappedCatalogFeedExceptionRule = (*CappedCatalogFeedExceptionExpiresAtRangeRule)(nil)

func (c *CappedCatalogFeedExceptionExpiresAtRangeRule) Check(item *CappedCatalogFeedException) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, c.Max))
	}
	return problems
}

type CappedCatalogFeedExceptionContactEmailLengthRule struct {
	MaxLength int
}

var _ CappedCatalogFeedExceptionRule = (*CappedCatalogFeedExceptionContactEmailLengthRule)(nil)

func (c *CappedCatalogFeedExceptionContactEmailLengthRule) Check(item *CappedCatalogFeedException) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedCatalogFeedExceptionCodeLengthRule struct {
	MaxLength int
}

var _ CappedCatalogFeedExceptionRule = (*CappedCatalogFeedExceptionCodeLengthRule)(nil)

func (c *CappedCatalogFeedExceptionCodeLengthRule) Check(item *CappedCatalogFeedException) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedCatalogFeedExceptionRequiredCodeRule struct {
	Message string
}

var _ CappedCatalogFeedExceptionRule = (*CappedCatalogFeedExceptionRequiredCodeRule)(nil)

func (c *CappedCatalogFeedExceptionRequiredCodeRule) Check(item *CappedCatalogFeedException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedCatalogFeedExceptionAllowedCodeRule struct {
	Allowed []string
}

var _ CappedCatalogFeedExceptionRule = (*CappedCatalogFeedExceptionAllowedCodeRule)(nil)

func (c *CappedCatalogFeedExceptionAllowedCodeRule) Check(item *CappedCatalogFeedException) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type CappedCatalogFeedExceptionRequiredNameRule struct {
	Message string
}

var _ CappedCatalogFeedExceptionRule = (*CappedCatalogFeedExceptionRequiredNameRule)(nil)

func (c *CappedCatalogFeedExceptionRequiredNameRule) Check(item *CappedCatalogFeedException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedCatalogFeedExceptionValidator runs every rule of a capped catalog feed exception.
type CappedCatalogFeedExceptionValidator struct {
	Rules []CappedCatalogFeedExceptionRule
}

func (c *CappedCatalogFeedExceptionValidator) Validate(item *CappedCatalogFeedException) []string {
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

func (c *CappedCatalogFeedExceptionValidator) RequireValid(item *CappedCatalogFeedException) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedCatalogFeedExceptionValidator) ValidateAll(items []*CappedCatalogFeedException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedCatalogFeedExceptionValidator() *CappedCatalogFeedExceptionValidator {
	return &CappedCatalogFeedExceptionValidator{
		Rules: []CappedCatalogFeedExceptionRule{
			&CappedCatalogFeedExceptionExpiresAtRangeRule{Min: 32, Max: 120},
			&CappedCatalogFeedExceptionContactEmailLengthRule{MaxLength: 80},
			&CappedCatalogFeedExceptionCodeLengthRule{MaxLength: 80},
			&CappedCatalogFeedExceptionRequiredCodeRule{Message: "capped catalog feed exception needs an entry"},
			&CappedCatalogFeedExceptionAllowedCodeRule{Allowed: []string{"default", "batched"}},
			&CappedCatalogFeedExceptionRequiredNameRule{Message: "capped catalog feed exception needs an entry"},
		},
	}
}

// CappedCatalogFeedExceptionStore keeps capped catalog feed exceptions by code.
type CappedCatalogFeedExceptionStore interface {
	Find(code string) (*CappedCatalogFeedException, bool)
	Save(item *CappedCatalogFeedException)
	Remove(code string) bool
	List() []*CappedCatalogFeedException
}

// MemoryCappedCatalogFeedExceptionStore keeps records in memory, in the order they were first saved.
type MemoryCappedCatalogFeedExceptionStore struct {
	Items map[string]*CappedCatalogFeedException
	Order []string
}

var _ CappedCatalogFeedExceptionStore = (*MemoryCappedCatalogFeedExceptionStore)(nil)

func (m *MemoryCappedCatalogFeedExceptionStore) Find(code string) (*CappedCatalogFeedException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedCatalogFeedExceptionStore) Save(item *CappedCatalogFeedException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedCatalogFeedExceptionStore) Remove(code string) bool {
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

func (m *MemoryCappedCatalogFeedExceptionStore) List() []*CappedCatalogFeedException {
	out := []*CappedCatalogFeedException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedCatalogFeedExceptionStore() CappedCatalogFeedExceptionStore {
	return &MemoryCappedCatalogFeedExceptionStore{
		Items: map[string]*CappedCatalogFeedException{},
		Order: []string{},
	}
}

// CachedCappedCatalogFeedExceptionStore serves reads from a short-lived cache in front of another store.
type CachedCappedCatalogFeedExceptionStore struct {
	Inner  CappedCatalogFeedExceptionStore
	Cache  *cache.TTLCache[*CappedCatalogFeedException]
	Hits   int
	Misses int
}

var _ CappedCatalogFeedExceptionStore = (*CachedCappedCatalogFeedExceptionStore)(nil)

func (c *CachedCappedCatalogFeedExceptionStore) Find(code string) (*CappedCatalogFeedException, bool) {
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

func (c *CachedCappedCatalogFeedExceptionStore) Save(item *CappedCatalogFeedException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedCatalogFeedExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedCatalogFeedExceptionStore) List() []*CappedCatalogFeedException {
	return c.Inner.List()
}

func NewCachedCappedCatalogFeedExceptionStore(inner CappedCatalogFeedExceptionStore, ttl int, clockValue clock.Clock) CappedCatalogFeedExceptionStore {
	return &CachedCappedCatalogFeedExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedCatalogFeedException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedCatalogFeedExceptionQuery selects capped catalog feed exceptions. Empty fields match all.
type CappedCatalogFeedExceptionQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CappedCatalogFeedExceptionQuery) Matches(item *CappedCatalogFeedException) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedCatalogFeedExceptionQuery) Apply(items []*CappedCatalogFeedException) []*CappedCatalogFeedException {
	matched := collections.Filter(items, func(candidate *CappedCatalogFeedException) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedCatalogFeedExceptions(store CappedCatalogFeedExceptionStore, query *CappedCatalogFeedExceptionQuery) []*CappedCatalogFeedException {
	return query.Apply(store.List())
}

// CappedCatalogFeedExceptionAdjuster is one step of the capped catalog feed exception calculation.
type CappedCatalogFeedExceptionAdjuster interface {
	Describe() string
	Adjust(item *CappedCatalogFeedException, value float64) float64
}

type PercentCappedCatalogFeedExceptionAdjuster struct {
	Percent float64
}

var _ CappedCatalogFeedExceptionAdjuster = (*PercentCappedCatalogFeedExceptionAdjuster)(nil)

func (p *PercentCappedCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedCatalogFeedExceptionAdjuster) Adjust(item *CappedCatalogFeedException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CappedCatalogFeedExceptionCeilingOffsetAdjuster struct {
	Weight float64
}

var _ CappedCatalogFeedExceptionAdjuster = (*CappedCatalogFeedExceptionCeilingOffsetAdjuster)(nil)

func (c *CappedCatalogFeedExceptionCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", c.Weight)
}

func (c *CappedCatalogFeedExceptionCeilingOffsetAdjuster) Adjust(item *CappedCatalogFeedException, value float64) float64 {
	return value + item.Ceiling*c.Weight
}

type MinimumCappedCatalogFeedExceptionAdjuster struct {
	Minimum float64
}

var _ CappedCatalogFeedExceptionAdjuster = (*MinimumCappedCatalogFeedExceptionAdjuster)(nil)

func (m *MinimumCappedCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedCatalogFeedExceptionAdjuster) Adjust(item *CappedCatalogFeedException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCappedCatalogFeedExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedCatalogFeedExceptionAdjuster = (*FlaggedCappedCatalogFeedExceptionAdjuster)(nil)

func (f *FlaggedCappedCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedCatalogFeedExceptionAdjuster) Adjust(item *CappedCatalogFeedException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCappedCatalogFeedExceptionAdjuster struct {
	Step float64
}

var _ CappedCatalogFeedExceptionAdjuster = (*RoundingCappedCatalogFeedExceptionAdjuster)(nil)

func (r *RoundingCappedCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedCatalogFeedExceptionAdjuster) Adjust(item *CappedCatalogFeedException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelCappedCatalogFeedExceptionAdjuster struct {
	Factors map[string]float64
}

var _ CappedCatalogFeedExceptionAdjuster = (*LabelCappedCatalogFeedExceptionAdjuster)(nil)

func (l *LabelCappedCatalogFeedExceptionAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCappedCatalogFeedExceptionAdjuster) Adjust(item *CappedCatalogFeedException, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CappedCatalogFeedExceptionEngine runs the capped catalog feed exception steps in order and keeps a trace of
// each.
type CappedCatalogFeedExceptionEngine struct {
	Steps   []CappedCatalogFeedExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedCatalogFeedExceptionEngine) Evaluate(item *CappedCatalogFeedException) float64 {
	current := item.WeightedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedCatalogFeedExceptionEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedCatalogFeedExceptionEngine) EvaluateAll(items []*CappedCatalogFeedException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedCatalogFeedExceptionEngine(flagsValue *flags.Registry) *CappedCatalogFeedExceptionEngine {
	return &CappedCatalogFeedExceptionEngine{
		Steps: []CappedCatalogFeedExceptionAdjuster{
			&PercentCappedCatalogFeedExceptionAdjuster{Percent: 16.2},
			&CappedCatalogFeedExceptionCeilingOffsetAdjuster{Weight: 0.92},
			&MinimumCappedCatalogFeedExceptionAdjuster{Minimum: 30.5},
			&FlaggedCappedCatalogFeedExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-catalog-feed-exception-default",
				Percent: 7.4,
			},
			&RoundingCappedCatalogFeedExceptionAdjuster{Step: 0.1},
			&LabelCappedCatalogFeedExceptionAdjuster{Factors: map[string]float64{"north": 1.29}},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 79757.1,
	}
}

// CappedCatalogFeedExceptionView how screens and exports show a capped catalog feed exception.
type CappedCatalogFeedExceptionView struct {
	Code             string
	Label            string
	Ceiling          string
	Name             string
	ExpiresAt        string
	Amount           string
	ContactEmailText string
	StatusLabel      string
}

func ToCappedCatalogFeedExceptionView(item *CappedCatalogFeedException) *CappedCatalogFeedExceptionView {
	return &CappedCatalogFeedExceptionView{
		Code:             item.Code,
		Label:            item.Label,
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Name:             text.Truncate(item.Name, 120),
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		Amount:           strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ContactEmailText: item.ContactEmail,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCappedCatalogFeedExceptionViews(items []*CappedCatalogFeedException) []*CappedCatalogFeedExceptionView {
	views := []*CappedCatalogFeedExceptionView{}
	for _, item := range items {
		views = append(views, ToCappedCatalogFeedExceptionView(item))
	}
	return views
}

func SumCappedCatalogFeedExceptionView(view *CappedCatalogFeedExceptionView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedCeiling + float64(parsedExpiresAt) + parsedAmount, nil
}

// CappedCatalogFeedExceptionManager moves capped catalog feed exceptions through their life cycle and keeps a
// journal of what it did.
type CappedCatalogFeedExceptionManager struct {
	Store     CappedCatalogFeedExceptionStore
	Validator *CappedCatalogFeedExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedCatalogFeedExceptionEngine
}

func (c *CappedCatalogFeedExceptionManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedCatalogFeedExceptionManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped catalog feed exception %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedCatalogFeedExceptionStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CappedCatalogFeedExceptionManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped catalog feed exception %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedCatalogFeedExceptionStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CappedCatalogFeedExceptionManager) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped catalog feed exception %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedCatalogFeedExceptionManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewCappedCatalogFeedExceptionManager(store CappedCatalogFeedExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedCatalogFeedExceptionManager {
	return &CappedCatalogFeedExceptionManager{
		Store:     store,
		Validator: DefaultCappedCatalogFeedExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedCatalogFeedExceptionEngine(flagsValue),
	}
}

func CappedCatalogFeedExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.57
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func CappedCatalogFeedExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// CappedCatalogFeedExceptionBudgetFit counts how many amounts fit in a budget of 7580.0, in order.
func CappedCatalogFeedExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 7580.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCappedCatalogFeedException names the band a capped catalog feed exception score falls in.
func ClassifyCappedCatalogFeedException(score float64) string {
	if score < 6.5 {
		return "medium"
	}
	if score < 13.3 {
		return "high"
	}
	if score < 84.5 {
		return "low"
	}
	if score < 94.3 {
		return "critical"
	}
	return "elevated"
}
