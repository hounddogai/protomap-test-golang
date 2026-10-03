package cycle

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

// GlobalRangeReviewAssignmentStatus where a global range review assignment is in its life cycle.
type GlobalRangeReviewAssignmentStatus string

const (
	GlobalRangeReviewAssignmentStatusCreated   GlobalRangeReviewAssignmentStatus = "created"
	GlobalRangeReviewAssignmentStatusValidated GlobalRangeReviewAssignmentStatus = "validated"
	GlobalRangeReviewAssignmentStatusPublished GlobalRangeReviewAssignmentStatus = "published"
	GlobalRangeReviewAssignmentStatusRetired   GlobalRangeReviewAssignmentStatus = "retired"
)

// GlobalRangeReviewAssignment is the record of a global range review assignment and its current status.
type GlobalRangeReviewAssignment struct {
	Code        string
	Name        string
	StoreID     string
	Title       string
	Description string
	Tags        []string
	Discount    float64
	Limit       int
	Status      GlobalRangeReviewAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalRangeReviewAssignment) IsTerminal() bool {
	switch g.Status {
	case GlobalRangeReviewAssignmentStatusRetired:
		return true
	}
	return false
}

func (g *GlobalRangeReviewAssignment) CanMoveTo(next GlobalRangeReviewAssignmentStatus) bool {
	switch g.Status {
	case GlobalRangeReviewAssignmentStatusCreated:
		switch next {
		case GlobalRangeReviewAssignmentStatusValidated:
			return true
		}
		return false
	case GlobalRangeReviewAssignmentStatusValidated:
		switch next {
		case GlobalRangeReviewAssignmentStatusPublished:
			return true
		}
		return false
	case GlobalRangeReviewAssignmentStatusPublished:
		return next == GlobalRangeReviewAssignmentStatusRetired
	}
	return false
}

func (g *GlobalRangeReviewAssignment) MoveTo(next GlobalRangeReviewAssignmentStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global range review assignment %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalRangeReviewAssignment) Label() string {
	return fmt.Sprintf("%v (%v)", g.Code, g.Name)
}

func (g *GlobalRangeReviewAssignment) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalRangeReviewAssignment) EffectiveExposure() float64 {
	return math.Round((float64(g.Limit)-g.Discount)*100) / 100
}

func (g *GlobalRangeReviewAssignment) Copy() *GlobalRangeReviewAssignment {
	return &GlobalRangeReviewAssignment{
		Code:        g.Code,
		Name:        g.Name,
		StoreID:     g.StoreID,
		Title:       g.Title,
		Description: g.Description,
		Tags:        g.Tags,
		Discount:    g.Discount,
		Limit:       g.Limit,
		Status:      g.Status,
	}
}

func (g *GlobalRangeReviewAssignment) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalRangeReviewAssignment starts a global range review assignment in status created.
func NewGlobalRangeReviewAssignment(code string, name string) *GlobalRangeReviewAssignment {
	return &GlobalRangeReviewAssignment{
		Code:        code,
		Name:        name,
		StoreID:     "",
		Title:       "",
		Description: "",
		Tags:        []string{},
		Discount:    0.0,
		Limit:       0,
		Status:      GlobalRangeReviewAssignmentStatusCreated,
	}
}

// GlobalRangeReviewAssignmentRule is a rule a global range review assignment must pass. Check returns its
// problems, or none.
type GlobalRangeReviewAssignmentRule interface {
	Check(item *GlobalRangeReviewAssignment) []string
}

type GlobalRangeReviewAssignmentRequiredTitleRule struct {
	Message string
}

var _ GlobalRangeReviewAssignmentRule = (*GlobalRangeReviewAssignmentRequiredTitleRule)(nil)

func (g *GlobalRangeReviewAssignmentRequiredTitleRule) Check(item *GlobalRangeReviewAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalRangeReviewAssignmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ GlobalRangeReviewAssignmentRule = (*GlobalRangeReviewAssignmentTagsLimitRule)(nil)

func (g *GlobalRangeReviewAssignmentTagsLimitRule) Check(item *GlobalRangeReviewAssignment) []string {
	problems := []string{}
	if len(item.Tags) > g.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), g.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(g.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type GlobalRangeReviewAssignmentRequiredNameRule struct {
	Message string
}

var _ GlobalRangeReviewAssignmentRule = (*GlobalRangeReviewAssignmentRequiredNameRule)(nil)

func (g *GlobalRangeReviewAssignmentRequiredNameRule) Check(item *GlobalRangeReviewAssignment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalRangeReviewAssignmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalRangeReviewAssignmentRule = (*GlobalRangeReviewAssignmentDiscountRangeRule)(nil)

func (g *GlobalRangeReviewAssignmentDiscountRangeRule) Check(item *GlobalRangeReviewAssignment) []string {
	value := item.Discount
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalRangeReviewAssignmentValidator runs every rule of a global range review assignment.
type GlobalRangeReviewAssignmentValidator struct {
	Rules []GlobalRangeReviewAssignmentRule
}

func (g *GlobalRangeReviewAssignmentValidator) Validate(item *GlobalRangeReviewAssignment) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalRangeReviewAssignmentValidator) RequireValid(item *GlobalRangeReviewAssignment) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalRangeReviewAssignmentValidator) ValidateAll(items []*GlobalRangeReviewAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalRangeReviewAssignmentValidator() *GlobalRangeReviewAssignmentValidator {
	return &GlobalRangeReviewAssignmentValidator{
		Rules: []GlobalRangeReviewAssignmentRule{
			&GlobalRangeReviewAssignmentRequiredTitleRule{
				Message: "global range review assignment needs a value",
			},
			&GlobalRangeReviewAssignmentTagsLimitRule{MaxCount: 120, Banned: []string{"global"}},
			&GlobalRangeReviewAssignmentRequiredNameRule{
				Message: "global range review assignment needs this field",
			},
			&GlobalRangeReviewAssignmentDiscountRangeRule{Min: 10.0, Max: 4936.8},
		},
	}
}

// GlobalRangeReviewAssignmentStore keeps global range review assignments by code.
type GlobalRangeReviewAssignmentStore interface {
	Find(code string) (*GlobalRangeReviewAssignment, bool)
	Save(item *GlobalRangeReviewAssignment)
	Remove(code string) bool
	List() []*GlobalRangeReviewAssignment
}

// MemoryGlobalRangeReviewAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryGlobalRangeReviewAssignmentStore struct {
	Items map[string]*GlobalRangeReviewAssignment
	Order []string
}

var _ GlobalRangeReviewAssignmentStore = (*MemoryGlobalRangeReviewAssignmentStore)(nil)

func (m *MemoryGlobalRangeReviewAssignmentStore) Find(code string) (*GlobalRangeReviewAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalRangeReviewAssignmentStore) Save(item *GlobalRangeReviewAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalRangeReviewAssignmentStore) Remove(code string) bool {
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

func (m *MemoryGlobalRangeReviewAssignmentStore) List() []*GlobalRangeReviewAssignment {
	out := []*GlobalRangeReviewAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalRangeReviewAssignmentStore() GlobalRangeReviewAssignmentStore {
	return &MemoryGlobalRangeReviewAssignmentStore{
		Items: map[string]*GlobalRangeReviewAssignment{},
		Order: []string{},
	}
}

// CachedGlobalRangeReviewAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedGlobalRangeReviewAssignmentStore struct {
	Inner  GlobalRangeReviewAssignmentStore
	Cache  *cache.TTLCache[*GlobalRangeReviewAssignment]
	Hits   int
	Misses int
}

var _ GlobalRangeReviewAssignmentStore = (*CachedGlobalRangeReviewAssignmentStore)(nil)

func (c *CachedGlobalRangeReviewAssignmentStore) Find(code string) (*GlobalRangeReviewAssignment, bool) {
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

func (c *CachedGlobalRangeReviewAssignmentStore) Save(item *GlobalRangeReviewAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalRangeReviewAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalRangeReviewAssignmentStore) List() []*GlobalRangeReviewAssignment {
	return c.Inner.List()
}

func NewCachedGlobalRangeReviewAssignmentStore(inner GlobalRangeReviewAssignmentStore, ttl int, clockValue clock.Clock) GlobalRangeReviewAssignmentStore {
	return &CachedGlobalRangeReviewAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalRangeReviewAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalRangeReviewAssignmentQuery selects global range review assignments. Empty fields match all.
type GlobalRangeReviewAssignmentQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (g *GlobalRangeReviewAssignmentQuery) Matches(item *GlobalRangeReviewAssignment) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Discount < g.MinDiscount {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalRangeReviewAssignmentQuery) Apply(items []*GlobalRangeReviewAssignment) []*GlobalRangeReviewAssignment {
	matched := collections.Filter(items, func(candidate *GlobalRangeReviewAssignment) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalRangeReviewAssignments(store GlobalRangeReviewAssignmentStore, query *GlobalRangeReviewAssignmentQuery) []*GlobalRangeReviewAssignment {
	return query.Apply(store.List())
}

// GlobalRangeReviewAssignmentAdjuster is one step of the global range review assignment calculation.
type GlobalRangeReviewAssignmentAdjuster interface {
	Describe() string
	Adjust(item *GlobalRangeReviewAssignment, value float64) float64
}

type MinimumGlobalRangeReviewAssignmentAdjuster struct {
	Minimum float64
}

var _ GlobalRangeReviewAssignmentAdjuster = (*MinimumGlobalRangeReviewAssignmentAdjuster)(nil)

func (m *MinimumGlobalRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalRangeReviewAssignmentAdjuster) Adjust(item *GlobalRangeReviewAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type GlobalRangeReviewAssignmentDiscountOffsetAdjuster struct {
	Weight float64
}

var _ GlobalRangeReviewAssignmentAdjuster = (*GlobalRangeReviewAssignmentDiscountOffsetAdjuster)(nil)

func (g *GlobalRangeReviewAssignmentDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", g.Weight)
}

func (g *GlobalRangeReviewAssignmentDiscountOffsetAdjuster) Adjust(item *GlobalRangeReviewAssignment, value float64) float64 {
	return value + item.Discount*g.Weight
}

type CapGlobalRangeReviewAssignmentAdjuster struct {
	Cap float64
}

var _ GlobalRangeReviewAssignmentAdjuster = (*CapGlobalRangeReviewAssignmentAdjuster)(nil)

func (c *CapGlobalRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalRangeReviewAssignmentAdjuster) Adjust(item *GlobalRangeReviewAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentGlobalRangeReviewAssignmentAdjuster struct {
	Percent float64
}

var _ GlobalRangeReviewAssignmentAdjuster = (*PercentGlobalRangeReviewAssignmentAdjuster)(nil)

func (p *PercentGlobalRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalRangeReviewAssignmentAdjuster) Adjust(item *GlobalRangeReviewAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingGlobalRangeReviewAssignmentAdjuster struct {
	Step float64
}

var _ GlobalRangeReviewAssignmentAdjuster = (*RoundingGlobalRangeReviewAssignmentAdjuster)(nil)

func (r *RoundingGlobalRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalRangeReviewAssignmentAdjuster) Adjust(item *GlobalRangeReviewAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedGlobalRangeReviewAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalRangeReviewAssignmentAdjuster = (*FlaggedGlobalRangeReviewAssignmentAdjuster)(nil)

func (f *FlaggedGlobalRangeReviewAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalRangeReviewAssignmentAdjuster) Adjust(item *GlobalRangeReviewAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalRangeReviewAssignmentEngine runs the global range review assignment steps in order and keeps a trace
// of each.
type GlobalRangeReviewAssignmentEngine struct {
	Steps   []GlobalRangeReviewAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalRangeReviewAssignmentEngine) Compute(item *GlobalRangeReviewAssignment) float64 {
	current := item.EffectiveExposure()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalRangeReviewAssignmentEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalRangeReviewAssignmentEngine) EvaluateAll(items []*GlobalRangeReviewAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalRangeReviewAssignmentEngine(flagsValue *flags.Registry) *GlobalRangeReviewAssignmentEngine {
	return &GlobalRangeReviewAssignmentEngine{
		Steps: []GlobalRangeReviewAssignmentAdjuster{
			&MinimumGlobalRangeReviewAssignmentAdjuster{Minimum: 31.1},
			&GlobalRangeReviewAssignmentDiscountOffsetAdjuster{Weight: 1.51},
			&CapGlobalRangeReviewAssignmentAdjuster{Cap: 22158.0},
			&PercentGlobalRangeReviewAssignmentAdjuster{Percent: -2.7},
			&RoundingGlobalRangeReviewAssignmentAdjuster{Step: 1.0},
			&FlaggedGlobalRangeReviewAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "global-range-review-assignment-capped",
				Percent: 1.5,
			},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 97306.6,
	}
}

// GlobalRangeReviewAssignmentView how screens and exports show a global range review assignment.
type GlobalRangeReviewAssignmentView struct {
	Code         string
	Name         string
	StoreIDText  string
	Title        string
	Description  string
	DiscountText string
	Limit        string
	StatusLabel  string
}

func ToGlobalRangeReviewAssignmentView(item *GlobalRangeReviewAssignment) *GlobalRangeReviewAssignmentView {
	return &GlobalRangeReviewAssignmentView{
		Code:         item.Code,
		Name:         item.Name,
		StoreIDText:  item.StoreID,
		Title:        item.Title,
		Description:  item.Description,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Limit:        strconv.Itoa(item.Limit),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalRangeReviewAssignmentViews(items []*GlobalRangeReviewAssignment) []*GlobalRangeReviewAssignmentView {
	views := []*GlobalRangeReviewAssignmentView{}
	for _, item := range items {
		views = append(views, ToGlobalRangeReviewAssignmentView(item))
	}
	return views
}

func SumGlobalRangeReviewAssignmentView(view *GlobalRangeReviewAssignmentView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedDiscount + float64(parsedLimit), nil
}

// GlobalRangeReviewAssignmentService moves global range review assignments through their life cycle and keeps
// a journal of what it did.
type GlobalRangeReviewAssignmentService struct {
	Store     GlobalRangeReviewAssignmentStore
	Validator *GlobalRangeReviewAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalRangeReviewAssignmentEngine
}

func (g *GlobalRangeReviewAssignmentService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalRangeReviewAssignmentService) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global range review assignment %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalRangeReviewAssignmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (g *GlobalRangeReviewAssignmentService) Finish(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global range review assignment %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalRangeReviewAssignmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (g *GlobalRangeReviewAssignmentService) Evaluate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global range review assignment %v not found", code)
	}
	result := g.Engine.Compute(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalRangeReviewAssignmentService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalRangeReviewAssignmentService(store GlobalRangeReviewAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *GlobalRangeReviewAssignmentService {
	return &GlobalRangeReviewAssignmentService{
		Store:     store,
		Validator: DefaultGlobalRangeReviewAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalRangeReviewAssignmentEngine(flagsValue),
	}
}

func MergeGlobalRangeReviewAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func GlobalRangeReviewAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.29
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalRangeReviewAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
