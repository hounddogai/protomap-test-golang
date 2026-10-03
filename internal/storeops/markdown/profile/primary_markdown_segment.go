package profile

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

// PrimaryMarkdownSegmentStatus where a primary markdown segment is in its life cycle.
type PrimaryMarkdownSegmentStatus string

const (
	PrimaryMarkdownSegmentStatusCreated   PrimaryMarkdownSegmentStatus = "created"
	PrimaryMarkdownSegmentStatusValidated PrimaryMarkdownSegmentStatus = "validated"
	PrimaryMarkdownSegmentStatusPublished PrimaryMarkdownSegmentStatus = "published"
	PrimaryMarkdownSegmentStatusRetired   PrimaryMarkdownSegmentStatus = "retired"
)

// PrimaryMarkdownSegment is one primary markdown segment, with what the planners need to act on it.
type PrimaryMarkdownSegment struct {
	Code         string
	Title        string
	Currency     string
	Pinned       bool
	Checksum     string
	Budget       float64
	ContactEmail string
	Active       bool
	GraceDays    int
	Status       PrimaryMarkdownSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryMarkdownSegment) IsTerminal() bool {
	switch p.Status {
	case PrimaryMarkdownSegmentStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryMarkdownSegment) CanMoveTo(next PrimaryMarkdownSegmentStatus) bool {
	switch p.Status {
	case PrimaryMarkdownSegmentStatusCreated:
		return next == PrimaryMarkdownSegmentStatusPublished || next == PrimaryMarkdownSegmentStatusRetired
	case PrimaryMarkdownSegmentStatusValidated:
		switch next {
		case PrimaryMarkdownSegmentStatusPublished, PrimaryMarkdownSegmentStatusRetired:
			return true
		}
		return false
	case PrimaryMarkdownSegmentStatusPublished:
		switch next {
		case PrimaryMarkdownSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryMarkdownSegment) MoveTo(next PrimaryMarkdownSegmentStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary markdown segment %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryMarkdownSegment) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PrimaryMarkdownSegment) AdjustedVolume() float64 {
	return math.Round(p.Budget*float64(p.GraceDays)*100) / 100
}

func (p *PrimaryMarkdownSegment) Copy() *PrimaryMarkdownSegment {
	return &PrimaryMarkdownSegment{
		Code:         p.Code,
		Title:        p.Title,
		Currency:     p.Currency,
		Pinned:       p.Pinned,
		Checksum:     p.Checksum,
		Budget:       p.Budget,
		ContactEmail: p.ContactEmail,
		Active:       p.Active,
		GraceDays:    p.GraceDays,
		Status:       p.Status,
	}
}

func (p *PrimaryMarkdownSegment) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryMarkdownSegment starts a primary markdown segment in status created.
func NewPrimaryMarkdownSegment(code string, title string) *PrimaryMarkdownSegment {
	return &PrimaryMarkdownSegment{
		Code:         code,
		Title:        title,
		Currency:     "",
		Pinned:       false,
		Checksum:     "",
		Budget:       0.0,
		ContactEmail: "",
		Active:       false,
		GraceDays:    0,
		Status:       PrimaryMarkdownSegmentStatusCreated,
	}
}

// PrimaryMarkdownSegmentRule is a rule a primary markdown segment must pass. Check returns its problems, or
// none.
type PrimaryMarkdownSegmentRule interface {
	Check(item *PrimaryMarkdownSegment) []string
}

type PrimaryMarkdownSegmentTitleLengthRule struct {
	MaxLength int
}

var _ PrimaryMarkdownSegmentRule = (*PrimaryMarkdownSegmentTitleLengthRule)(nil)

func (p *PrimaryMarkdownSegmentTitleLengthRule) Check(item *PrimaryMarkdownSegment) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryMarkdownSegmentRequiredTitleRule struct {
	Message string
}

var _ PrimaryMarkdownSegmentRule = (*PrimaryMarkdownSegmentRequiredTitleRule)(nil)

func (p *PrimaryMarkdownSegmentRequiredTitleRule) Check(item *PrimaryMarkdownSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryMarkdownSegmentCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryMarkdownSegmentRule = (*PrimaryMarkdownSegmentCodeLengthRule)(nil)

func (p *PrimaryMarkdownSegmentCodeLengthRule) Check(item *PrimaryMarkdownSegment) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryMarkdownSegmentAllowedContactEmailRule struct {
	Allowed []string
}

var _ PrimaryMarkdownSegmentRule = (*PrimaryMarkdownSegmentAllowedContactEmailRule)(nil)

func (p *PrimaryMarkdownSegmentAllowedContactEmailRule) Check(item *PrimaryMarkdownSegment) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is blocked", item.ContactEmail)}
	}
	return []string{}
}

type PrimaryMarkdownSegmentCodePrefixRule struct {
	Prefix string
}

var _ PrimaryMarkdownSegmentRule = (*PrimaryMarkdownSegmentCodePrefixRule)(nil)

func (p *PrimaryMarkdownSegmentCodePrefixRule) Check(item *PrimaryMarkdownSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryMarkdownSegmentRequiredCurrencyRule struct {
	Message string
}

var _ PrimaryMarkdownSegmentRule = (*PrimaryMarkdownSegmentRequiredCurrencyRule)(nil)

func (p *PrimaryMarkdownSegmentRequiredCurrencyRule) Check(item *PrimaryMarkdownSegment) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryMarkdownSegmentValidator runs every rule of a primary markdown segment.
type PrimaryMarkdownSegmentValidator struct {
	Rules []PrimaryMarkdownSegmentRule
}

func (p *PrimaryMarkdownSegmentValidator) Validate(item *PrimaryMarkdownSegment) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryMarkdownSegmentValidator) RequireValid(item *PrimaryMarkdownSegment) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryMarkdownSegmentValidator) ValidateAll(items []*PrimaryMarkdownSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryMarkdownSegmentValidator() *PrimaryMarkdownSegmentValidator {
	return &PrimaryMarkdownSegmentValidator{
		Rules: []PrimaryMarkdownSegmentRule{
			&PrimaryMarkdownSegmentTitleLengthRule{MaxLength: 80},
			&PrimaryMarkdownSegmentRequiredTitleRule{Message: "primary markdown segment needs this field"},
			&PrimaryMarkdownSegmentCodeLengthRule{MaxLength: 1000},
			&PrimaryMarkdownSegmentAllowedContactEmailRule{Allowed: []string{"pending", "batched"}},
			&PrimaryMarkdownSegmentCodePrefixRule{Prefix: "Q"},
			&PrimaryMarkdownSegmentRequiredCurrencyRule{Message: "primary markdown segment needs a value"},
		},
	}
}

// PrimaryMarkdownSegmentStore keeps primary markdown segments by code.
type PrimaryMarkdownSegmentStore interface {
	Find(code string) (*PrimaryMarkdownSegment, bool)
	Save(item *PrimaryMarkdownSegment)
	Remove(code string) bool
	List() []*PrimaryMarkdownSegment
}

// MemoryPrimaryMarkdownSegmentStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryMarkdownSegmentStore struct {
	Items map[string]*PrimaryMarkdownSegment
	Order []string
}

var _ PrimaryMarkdownSegmentStore = (*MemoryPrimaryMarkdownSegmentStore)(nil)

func (m *MemoryPrimaryMarkdownSegmentStore) Find(code string) (*PrimaryMarkdownSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryMarkdownSegmentStore) Save(item *PrimaryMarkdownSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryMarkdownSegmentStore) Remove(code string) bool {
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

func (m *MemoryPrimaryMarkdownSegmentStore) List() []*PrimaryMarkdownSegment {
	out := []*PrimaryMarkdownSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryMarkdownSegmentStore() PrimaryMarkdownSegmentStore {
	return &MemoryPrimaryMarkdownSegmentStore{Items: map[string]*PrimaryMarkdownSegment{}, Order: []string{}}
}

// CachedPrimaryMarkdownSegmentStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryMarkdownSegmentStore struct {
	Inner  PrimaryMarkdownSegmentStore
	Cache  *cache.TTLCache[*PrimaryMarkdownSegment]
	Hits   int
	Misses int
}

var _ PrimaryMarkdownSegmentStore = (*CachedPrimaryMarkdownSegmentStore)(nil)

func (c *CachedPrimaryMarkdownSegmentStore) Find(code string) (*PrimaryMarkdownSegment, bool) {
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

func (c *CachedPrimaryMarkdownSegmentStore) Save(item *PrimaryMarkdownSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryMarkdownSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryMarkdownSegmentStore) List() []*PrimaryMarkdownSegment {
	return c.Inner.List()
}

func NewCachedPrimaryMarkdownSegmentStore(inner PrimaryMarkdownSegmentStore, ttl int, clockValue clock.Clock) PrimaryMarkdownSegmentStore {
	return &CachedPrimaryMarkdownSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryMarkdownSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryMarkdownSegmentQuery selects primary markdown segments. Empty fields match all.
type PrimaryMarkdownSegmentQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PrimaryMarkdownSegmentQuery) Matches(item *PrimaryMarkdownSegment) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryMarkdownSegmentQuery) Apply(items []*PrimaryMarkdownSegment) []*PrimaryMarkdownSegment {
	matched := collections.Filter(items, func(candidate *PrimaryMarkdownSegment) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryMarkdownSegments(store PrimaryMarkdownSegmentStore, query *PrimaryMarkdownSegmentQuery) []*PrimaryMarkdownSegment {
	return query.Apply(store.List())
}

// PrimaryMarkdownSegmentAdjuster is one step of the primary markdown segment calculation.
type PrimaryMarkdownSegmentAdjuster interface {
	Describe() string
	Adjust(item *PrimaryMarkdownSegment, value float64) float64
}

type PrimaryMarkdownSegmentGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryMarkdownSegmentAdjuster = (*PrimaryMarkdownSegmentGraceDaysOffsetAdjuster)(nil)

func (p *PrimaryMarkdownSegmentGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", p.Weight)
}

func (p *PrimaryMarkdownSegmentGraceDaysOffsetAdjuster) Adjust(item *PrimaryMarkdownSegment, value float64) float64 {
	return value + float64(item.GraceDays)*p.Weight
}

type MinimumPrimaryMarkdownSegmentAdjuster struct {
	Minimum float64
}

var _ PrimaryMarkdownSegmentAdjuster = (*MinimumPrimaryMarkdownSegmentAdjuster)(nil)

func (m *MinimumPrimaryMarkdownSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryMarkdownSegmentAdjuster) Adjust(item *PrimaryMarkdownSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPrimaryMarkdownSegmentAdjuster struct {
	Step float64
}

var _ PrimaryMarkdownSegmentAdjuster = (*RoundingPrimaryMarkdownSegmentAdjuster)(nil)

func (r *RoundingPrimaryMarkdownSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryMarkdownSegmentAdjuster) Adjust(item *PrimaryMarkdownSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PrimaryMarkdownSegmentEngine runs the primary markdown segment steps in order and keeps a trace of each.
type PrimaryMarkdownSegmentEngine struct {
	Steps   []PrimaryMarkdownSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryMarkdownSegmentEngine) Price(item *PrimaryMarkdownSegment) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryMarkdownSegmentEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryMarkdownSegmentEngine) EvaluateAll(items []*PrimaryMarkdownSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryMarkdownSegmentEngine() *PrimaryMarkdownSegmentEngine {
	return &PrimaryMarkdownSegmentEngine{
		Steps: []PrimaryMarkdownSegmentAdjuster{
			&PrimaryMarkdownSegmentGraceDaysOffsetAdjuster{Weight: 0.78},
			&MinimumPrimaryMarkdownSegmentAdjuster{Minimum: 24.0},
			&RoundingPrimaryMarkdownSegmentAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 68236.6,
	}
}

// PrimaryMarkdownSegmentView how screens and exports show a primary markdown segment.
type PrimaryMarkdownSegmentView struct {
	Code         string
	Title        string
	CurrencyText string
	PinnedText   string
	Checksum     string
	Budget       string
	ContactEmail string
	Active       string
	GraceDays    string
	StatusLabel  string
}

func ToPrimaryMarkdownSegmentView(item *PrimaryMarkdownSegment) *PrimaryMarkdownSegmentView {
	return &PrimaryMarkdownSegmentView{
		Code:         item.Code,
		Title:        item.Title,
		CurrencyText: item.Currency,
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		Checksum:     item.Checksum,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		Active:       fmt.Sprintf("%v", item.Active),
		GraceDays:    strconv.Itoa(item.GraceDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryMarkdownSegmentViews(items []*PrimaryMarkdownSegment) []*PrimaryMarkdownSegmentView {
	views := []*PrimaryMarkdownSegmentView{}
	for _, item := range items {
		views = append(views, ToPrimaryMarkdownSegmentView(item))
	}
	return views
}

func SumPrimaryMarkdownSegmentView(view *PrimaryMarkdownSegmentView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedBudget + float64(parsedGraceDays), nil
}

// PrimaryMarkdownSegmentWorkflow moves primary markdown segments through their life cycle and keeps a journal
// of what it did.
type PrimaryMarkdownSegmentWorkflow struct {
	Store     PrimaryMarkdownSegmentStore
	Validator *PrimaryMarkdownSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryMarkdownSegmentEngine
}

func (p *PrimaryMarkdownSegmentWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryMarkdownSegmentWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary markdown segment %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryMarkdownSegmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryMarkdownSegmentWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary markdown segment %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryMarkdownSegmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryMarkdownSegmentWorkflow) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary markdown segment %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryMarkdownSegmentWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryMarkdownSegmentWorkflow(store PrimaryMarkdownSegmentStore, clockValue clock.Clock) *PrimaryMarkdownSegmentWorkflow {
	return &PrimaryMarkdownSegmentWorkflow{
		Store:     store,
		Validator: DefaultPrimaryMarkdownSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryMarkdownSegmentEngine(),
	}
}

func MergePrimaryMarkdownSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PrimaryMarkdownSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
