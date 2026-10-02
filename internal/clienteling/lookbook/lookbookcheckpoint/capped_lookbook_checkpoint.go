// Package lookbookcheckpoint holds the capped lookbook checkpoint records of clienteling's lookbook work, and
// the rules, stores, and calculations around them.
package lookbookcheckpoint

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

// CappedLookbookCheckpointStatus where a capped lookbook checkpoint is in its life cycle.
type CappedLookbookCheckpointStatus string

const (
	CappedLookbookCheckpointStatusPlanned    CappedLookbookCheckpointStatus = "planned"
	CappedLookbookCheckpointStatusScheduled  CappedLookbookCheckpointStatus = "scheduled"
	CappedLookbookCheckpointStatusInProgress CappedLookbookCheckpointStatus = "in_progress"
	CappedLookbookCheckpointStatusCompleted  CappedLookbookCheckpointStatus = "completed"
	CappedLookbookCheckpointStatusCancelled  CappedLookbookCheckpointStatus = "cancelled"
)

// CappedLookbookCheckpoint is a capped lookbook checkpoint as the lookbook team keeps it.
type CappedLookbookCheckpoint struct {
	Code     string
	Title    string
	Score    float64
	SKU      string
	Archived bool
	Status   CappedLookbookCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedLookbookCheckpoint) IsTerminal() bool {
	switch c.Status {
	case CappedLookbookCheckpointStatusCancelled:
		return true
	}
	return false
}

func (c *CappedLookbookCheckpoint) CanMoveTo(next CappedLookbookCheckpointStatus) bool {
	switch c.Status {
	case CappedLookbookCheckpointStatusPlanned:
		switch next {
		case CappedLookbookCheckpointStatusCancelled:
			return true
		}
		return false
	case CappedLookbookCheckpointStatusScheduled:
		switch next {
		case CappedLookbookCheckpointStatusInProgress:
			return true
		}
		return false
	case CappedLookbookCheckpointStatusInProgress:
		switch next {
		case CappedLookbookCheckpointStatusCompleted:
			return true
		}
		return false
	case CappedLookbookCheckpointStatusCompleted:
		switch next {
		case CappedLookbookCheckpointStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CappedLookbookCheckpoint) MoveTo(next CappedLookbookCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped lookbook checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedLookbookCheckpoint) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CappedLookbookCheckpoint) MeasuredValue() float64 {
	return c.Score
}

func (c *CappedLookbookCheckpoint) Copy() *CappedLookbookCheckpoint {
	return &CappedLookbookCheckpoint{
		Code:     c.Code,
		Title:    c.Title,
		Score:    c.Score,
		SKU:      c.SKU,
		Archived: c.Archived,
		Status:   c.Status,
	}
}

func (c *CappedLookbookCheckpoint) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedLookbookCheckpoint starts a capped lookbook checkpoint in status planned.
func NewCappedLookbookCheckpoint(code string, title string) *CappedLookbookCheckpoint {
	return &CappedLookbookCheckpoint{
		Code:     code,
		Title:    title,
		Score:    0.0,
		SKU:      "",
		Archived: false,
		Status:   CappedLookbookCheckpointStatusPlanned,
	}
}

// CappedLookbookCheckpointRule is a rule a capped lookbook checkpoint must pass. Check returns its problems,
// or none.
type CappedLookbookCheckpointRule interface {
	Check(item *CappedLookbookCheckpoint) []string
}

type CappedLookbookCheckpointSKULengthRule struct {
	MaxLength int
}

var _ CappedLookbookCheckpointRule = (*CappedLookbookCheckpointSKULengthRule)(nil)

func (c *CappedLookbookCheckpointSKULengthRule) Check(item *CappedLookbookCheckpoint) []string {
	size := len(item.SKU)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedLookbookCheckpointArchivedGuardRule struct {
	Limit float64
}

var _ CappedLookbookCheckpointRule = (*CappedLookbookCheckpointArchivedGuardRule)(nil)

func (c *CappedLookbookCheckpointArchivedGuardRule) Check(item *CappedLookbookCheckpoint) []string {
	if item.Archived && item.Score > c.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while archived", item.Score, c.Limit)}
	}
	return []string{}
}

type CappedLookbookCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ CappedLookbookCheckpointRule = (*CappedLookbookCheckpointTitleLengthRule)(nil)

func (c *CappedLookbookCheckpointTitleLengthRule) Check(item *CappedLookbookCheckpoint) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedLookbookCheckpointRequiredSKURule struct {
	Message string
}

var _ CappedLookbookCheckpointRule = (*CappedLookbookCheckpointRequiredSKURule)(nil)

func (c *CappedLookbookCheckpointRequiredSKURule) Check(item *CappedLookbookCheckpoint) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedLookbookCheckpointValidator runs every rule of a capped lookbook checkpoint.
type CappedLookbookCheckpointValidator struct {
	Rules []CappedLookbookCheckpointRule
}

func (c *CappedLookbookCheckpointValidator) Validate(item *CappedLookbookCheckpoint) []string {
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

func (c *CappedLookbookCheckpointValidator) RequireValid(item *CappedLookbookCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedLookbookCheckpointValidator) ValidateAll(items []*CappedLookbookCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedLookbookCheckpointValidator() *CappedLookbookCheckpointValidator {
	return &CappedLookbookCheckpointValidator{
		Rules: []CappedLookbookCheckpointRule{
			&CappedLookbookCheckpointSKULengthRule{MaxLength: 64},
			&CappedLookbookCheckpointArchivedGuardRule{Limit: 4.0},
			&CappedLookbookCheckpointTitleLengthRule{MaxLength: 64},
			&CappedLookbookCheckpointRequiredSKURule{Message: "capped lookbook checkpoint needs an entry"},
		},
	}
}

// CappedLookbookCheckpointStore keeps capped lookbook checkpoints by code.
type CappedLookbookCheckpointStore interface {
	Find(code string) (*CappedLookbookCheckpoint, bool)
	Save(item *CappedLookbookCheckpoint)
	Remove(code string) bool
	List() []*CappedLookbookCheckpoint
}

// MemoryCappedLookbookCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryCappedLookbookCheckpointStore struct {
	Items map[string]*CappedLookbookCheckpoint
	Order []string
}

var _ CappedLookbookCheckpointStore = (*MemoryCappedLookbookCheckpointStore)(nil)

func (m *MemoryCappedLookbookCheckpointStore) Find(code string) (*CappedLookbookCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedLookbookCheckpointStore) Save(item *CappedLookbookCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedLookbookCheckpointStore) Remove(code string) bool {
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

func (m *MemoryCappedLookbookCheckpointStore) List() []*CappedLookbookCheckpoint {
	out := []*CappedLookbookCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedLookbookCheckpointStore() CappedLookbookCheckpointStore {
	return &MemoryCappedLookbookCheckpointStore{
		Items: map[string]*CappedLookbookCheckpoint{},
		Order: []string{},
	}
}

// CachedCappedLookbookCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedCappedLookbookCheckpointStore struct {
	Inner  CappedLookbookCheckpointStore
	Cache  *cache.TTLCache[*CappedLookbookCheckpoint]
	Hits   int
	Misses int
}

var _ CappedLookbookCheckpointStore = (*CachedCappedLookbookCheckpointStore)(nil)

func (c *CachedCappedLookbookCheckpointStore) Find(code string) (*CappedLookbookCheckpoint, bool) {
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

func (c *CachedCappedLookbookCheckpointStore) Save(item *CappedLookbookCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedLookbookCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedLookbookCheckpointStore) List() []*CappedLookbookCheckpoint {
	return c.Inner.List()
}

func NewCachedCappedLookbookCheckpointStore(inner CappedLookbookCheckpointStore, ttl int, clockValue clock.Clock) CappedLookbookCheckpointStore {
	return &CachedCappedLookbookCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedLookbookCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedLookbookCheckpointQuery selects capped lookbook checkpoints. Empty fields match all.
type CappedLookbookCheckpointQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (c *CappedLookbookCheckpointQuery) Matches(item *CappedLookbookCheckpoint) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Score < c.MinScore {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedLookbookCheckpointQuery) Apply(items []*CappedLookbookCheckpoint) []*CappedLookbookCheckpoint {
	matched := collections.Filter(items, func(candidate *CappedLookbookCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedLookbookCheckpoints(store CappedLookbookCheckpointStore, query *CappedLookbookCheckpointQuery) []*CappedLookbookCheckpoint {
	return query.Apply(store.List())
}

// CappedLookbookCheckpointFactor is one step of the capped lookbook checkpoint calculation.
type CappedLookbookCheckpointFactor interface {
	Describe() string
	Adjust(item *CappedLookbookCheckpoint, value float64) float64
}

type FlaggedCappedLookbookCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedLookbookCheckpointFactor = (*FlaggedCappedLookbookCheckpointAdjuster)(nil)

func (f *FlaggedCappedLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedLookbookCheckpointAdjuster) Adjust(item *CappedLookbookCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCappedLookbookCheckpointAdjuster struct {
	Cap float64
}

var _ CappedLookbookCheckpointFactor = (*CapCappedLookbookCheckpointAdjuster)(nil)

func (c *CapCappedLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedLookbookCheckpointAdjuster) Adjust(item *CappedLookbookCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCappedLookbookCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedLookbookCheckpointFactor = (*TieredCappedLookbookCheckpointAdjuster)(nil)

func (tclca *TieredCappedLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tclca.Bounds))
}

func (tclca *TieredCappedLookbookCheckpointAdjuster) Adjust(item *CappedLookbookCheckpoint, value float64) float64 {
	for index := range len(tclca.Bounds) {
		if value <= tclca.Bounds[index] && index < len(tclca.Rates) {
			return value * tclca.Rates[index]
		}
	}
	return value
}

type CappedLookbookCheckpointScoreOffsetAdjuster struct {
	Weight float64
}

var _ CappedLookbookCheckpointFactor = (*CappedLookbookCheckpointScoreOffsetAdjuster)(nil)

func (c *CappedLookbookCheckpointScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", c.Weight)
}

func (c *CappedLookbookCheckpointScoreOffsetAdjuster) Adjust(item *CappedLookbookCheckpoint, value float64) float64 {
	return value + item.Score*c.Weight
}

// CappedLookbookCheckpointEngine runs the capped lookbook checkpoint steps in order and keeps a trace of
// each.
type CappedLookbookCheckpointEngine struct {
	Steps   []CappedLookbookCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedLookbookCheckpointEngine) Evaluate(item *CappedLookbookCheckpoint) float64 {
	current := item.MeasuredValue()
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

func (c *CappedLookbookCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedLookbookCheckpointEngine) EvaluateAll(items []*CappedLookbookCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedLookbookCheckpointEngine(flagsValue *flags.Registry) *CappedLookbookCheckpointEngine {
	return &CappedLookbookCheckpointEngine{
		Steps: []CappedLookbookCheckpointFactor{
			&FlaggedCappedLookbookCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-lookbook-checkpoint-primary",
				Percent: 7.0,
			},
			&CapCappedLookbookCheckpointAdjuster{Cap: 28657.0},
			&TieredCappedLookbookCheckpointAdjuster{
				Bounds: []float64{5979.0, 7831.0},
				Rates:  []float64{0.95, 1.09},
			},
			&CappedLookbookCheckpointScoreOffsetAdjuster{Weight: 1.37},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 63603.8,
	}
}

// CappedLookbookCheckpointView how screens and exports show a capped lookbook checkpoint.
type CappedLookbookCheckpointView struct {
	CodeText     string
	Title        string
	ScoreText    string
	SKU          string
	ArchivedText string
	StatusLabel  string
}

func ToCappedLookbookCheckpointView(item *CappedLookbookCheckpoint) *CappedLookbookCheckpointView {
	return &CappedLookbookCheckpointView{
		CodeText:     text.Truncate(item.Code, 64),
		Title:        item.Title,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		SKU:          text.Truncate(item.SKU, 80),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedLookbookCheckpointViews(items []*CappedLookbookCheckpoint) []*CappedLookbookCheckpointView {
	views := []*CappedLookbookCheckpointView{}
	for _, item := range items {
		views = append(views, ToCappedLookbookCheckpointView(item))
	}
	return views
}

func SumCappedLookbookCheckpointView(view *CappedLookbookCheckpointView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// CappedLookbookCheckpointManager moves capped lookbook checkpoints through their life cycle and keeps a
// journal of what it did.
type CappedLookbookCheckpointManager struct {
	Store     CappedLookbookCheckpointStore
	Validator *CappedLookbookCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CappedLookbookCheckpointEngine
}

func (c *CappedLookbookCheckpointManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedLookbookCheckpointManager) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped lookbook checkpoint %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedLookbookCheckpointStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CappedLookbookCheckpointManager) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped lookbook checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedLookbookCheckpointStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CappedLookbookCheckpointManager) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("capped lookbook checkpoint %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CappedLookbookCheckpointManager) Sweep(cutoff int) int {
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

func NewCappedLookbookCheckpointManager(store CappedLookbookCheckpointStore, clockValue clock.Clock, flagsValue *flags.Registry) *CappedLookbookCheckpointManager {
	return &CappedLookbookCheckpointManager{
		Store:     store,
		Validator: DefaultCappedLookbookCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCappedLookbookCheckpointEngine(flagsValue),
	}
}

func CappedLookbookCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCappedLookbookCheckpoint names the band a capped lookbook checkpoint score falls in.
func ClassifyCappedLookbookCheckpoint(score float64) string {
	if score < 27.2 {
		return "elevated"
	}
	if score < 53.9 {
		return "critical"
	}
	return "watch"
}

// ProbeCappedLookbookCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeCappedLookbookCheckpoint() int {
	policy := retry.DefaultPolicy("capped-lookbook-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func CappedLookbookCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
