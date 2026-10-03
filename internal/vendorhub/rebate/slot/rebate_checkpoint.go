package slot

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

// RebateCheckpointStatus where a rebate checkpoint is in its life cycle.
type RebateCheckpointStatus string

const (
	RebateCheckpointStatusCreated   RebateCheckpointStatus = "created"
	RebateCheckpointStatusValidated RebateCheckpointStatus = "validated"
	RebateCheckpointStatusPublished RebateCheckpointStatus = "published"
	RebateCheckpointStatusRetired   RebateCheckpointStatus = "retired"
)

// RebateCheckpoint is the record of a rebate checkpoint and its current status.
type RebateCheckpoint struct {
	Code      string
	Title     string
	GraceDays int
	Budget    float64
	Reviewer  string
	Cost      float64
	OwnerID   string
	Notes     string
	Status    RebateCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateCheckpoint) IsTerminal() bool {
	switch r.Status {
	case RebateCheckpointStatusRetired:
		return true
	}
	return false
}

func (r *RebateCheckpoint) CanMoveTo(next RebateCheckpointStatus) bool {
	switch r.Status {
	case RebateCheckpointStatusCreated:
		return next == RebateCheckpointStatusValidated
	case RebateCheckpointStatusValidated:
		switch next {
		case RebateCheckpointStatusRetired:
			return true
		}
		return false
	case RebateCheckpointStatusPublished:
		switch next {
		case RebateCheckpointStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateCheckpoint) MoveTo(next RebateCheckpointStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate checkpoint %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RebateCheckpoint) ProjectedValue() float64 {
	return math.Round((float64(r.GraceDays)+r.Cost)*100) / 100
}

func (r *RebateCheckpoint) Copy() *RebateCheckpoint {
	return &RebateCheckpoint{
		Code:      r.Code,
		Title:     r.Title,
		GraceDays: r.GraceDays,
		Budget:    r.Budget,
		Reviewer:  r.Reviewer,
		Cost:      r.Cost,
		OwnerID:   r.OwnerID,
		Notes:     r.Notes,
		Status:    r.Status,
	}
}

func (r *RebateCheckpoint) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateCheckpoint starts a rebate checkpoint in status created.
func NewRebateCheckpoint(code string, title string) *RebateCheckpoint {
	return &RebateCheckpoint{
		Code:      code,
		Title:     title,
		GraceDays: 0,
		Budget:    0.0,
		Reviewer:  "",
		Cost:      0.0,
		OwnerID:   "",
		Notes:     "",
		Status:    RebateCheckpointStatusCreated,
	}
}

// RebateCheckpointRule is a rule a rebate checkpoint must pass. Check returns its problems, or none.
type RebateCheckpointRule interface {
	Check(item *RebateCheckpoint) []string
}

type RebateCheckpointRequiredReviewerRule struct {
	Message string
}

var _ RebateCheckpointRule = (*RebateCheckpointRequiredReviewerRule)(nil)

func (r *RebateCheckpointRequiredReviewerRule) Check(item *RebateCheckpoint) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateCheckpointAllowedOwnerIDRule struct {
	Allowed []string
}

var _ RebateCheckpointRule = (*RebateCheckpointAllowedOwnerIDRule)(nil)

func (r *RebateCheckpointAllowedOwnerIDRule) Check(item *RebateCheckpoint) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is inconsistent", item.OwnerID)}
	}
	return []string{}
}

type RebateCheckpointRequiredCodeRule struct {
	Message string
}

var _ RebateCheckpointRule = (*RebateCheckpointRequiredCodeRule)(nil)

func (r *RebateCheckpointRequiredCodeRule) Check(item *RebateCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ RebateCheckpointRule = (*RebateCheckpointTitleLengthRule)(nil)

func (r *RebateCheckpointTitleLengthRule) Check(item *RebateCheckpoint) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateCheckpointReviewerLengthRule struct {
	MaxLength int
}

var _ RebateCheckpointRule = (*RebateCheckpointReviewerLengthRule)(nil)

func (r *RebateCheckpointReviewerLengthRule) Check(item *RebateCheckpoint) []string {
	size := len(item.Reviewer)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RebateCheckpointValidator runs every rule of a rebate checkpoint.
type RebateCheckpointValidator struct {
	Rules []RebateCheckpointRule
}

func (r *RebateCheckpointValidator) Validate(item *RebateCheckpoint) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateCheckpointValidator) RequireValid(item *RebateCheckpoint) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateCheckpointValidator) ValidateAll(items []*RebateCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateCheckpointValidator() *RebateCheckpointValidator {
	return &RebateCheckpointValidator{
		Rules: []RebateCheckpointRule{
			&RebateCheckpointRequiredReviewerRule{Message: "rebate checkpoint needs a value"},
			&RebateCheckpointAllowedOwnerIDRule{Allowed: []string{"adaptive", "lenient"}},
			&RebateCheckpointRequiredCodeRule{Message: "rebate checkpoint needs an entry"},
			&RebateCheckpointTitleLengthRule{MaxLength: 16},
			&RebateCheckpointReviewerLengthRule{MaxLength: 3600},
		},
	}
}

// RebateCheckpointStore keeps rebate checkpoints by code.
type RebateCheckpointStore interface {
	Find(code string) (*RebateCheckpoint, bool)
	Save(item *RebateCheckpoint)
	Remove(code string) bool
	List() []*RebateCheckpoint
}

// MemoryRebateCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryRebateCheckpointStore struct {
	Items map[string]*RebateCheckpoint
	Order []string
}

var _ RebateCheckpointStore = (*MemoryRebateCheckpointStore)(nil)

func (m *MemoryRebateCheckpointStore) Find(code string) (*RebateCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateCheckpointStore) Save(item *RebateCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateCheckpointStore) Remove(code string) bool {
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

func (m *MemoryRebateCheckpointStore) List() []*RebateCheckpoint {
	out := []*RebateCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateCheckpointStore() RebateCheckpointStore {
	return &MemoryRebateCheckpointStore{Items: map[string]*RebateCheckpoint{}, Order: []string{}}
}

// CachedRebateCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedRebateCheckpointStore struct {
	Inner  RebateCheckpointStore
	Cache  *cache.TTLCache[*RebateCheckpoint]
	Hits   int
	Misses int
}

var _ RebateCheckpointStore = (*CachedRebateCheckpointStore)(nil)

func (c *CachedRebateCheckpointStore) Find(code string) (*RebateCheckpoint, bool) {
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

func (c *CachedRebateCheckpointStore) Save(item *RebateCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateCheckpointStore) List() []*RebateCheckpoint {
	return c.Inner.List()
}

func NewCachedRebateCheckpointStore(inner RebateCheckpointStore, ttl int, clockValue clock.Clock) RebateCheckpointStore {
	return &CachedRebateCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateCheckpointQuery selects rebate checkpoints. Empty fields match all.
type RebateCheckpointQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *RebateCheckpointQuery) Matches(item *RebateCheckpoint) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateCheckpointQuery) Apply(items []*RebateCheckpoint) []*RebateCheckpoint {
	matched := collections.Filter(items, func(candidate *RebateCheckpoint) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateCheckpoints(store RebateCheckpointStore, query *RebateCheckpointQuery) []*RebateCheckpoint {
	return query.Apply(store.List())
}

// RebateCheckpointFactor is one step of the rebate checkpoint calculation.
type RebateCheckpointFactor interface {
	Describe() string
	Adjust(item *RebateCheckpoint, value float64) float64
}

type RoundingRebateCheckpointAdjuster struct {
	Step float64
}

var _ RebateCheckpointFactor = (*RoundingRebateCheckpointAdjuster)(nil)

func (r *RoundingRebateCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateCheckpointAdjuster) Adjust(item *RebateCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRebateCheckpointAdjuster struct {
	Cap float64
}

var _ RebateCheckpointFactor = (*CapRebateCheckpointAdjuster)(nil)

func (c *CapRebateCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateCheckpointAdjuster) Adjust(item *RebateCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRebateCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateCheckpointFactor = (*FlaggedRebateCheckpointAdjuster)(nil)

func (f *FlaggedRebateCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateCheckpointAdjuster) Adjust(item *RebateCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateCheckpointEngine runs the rebate checkpoint steps in order and keeps a trace of each.
type RebateCheckpointEngine struct {
	Steps   []RebateCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateCheckpointEngine) Run(item *RebateCheckpoint) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateCheckpointEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateCheckpointEngine) EvaluateAll(items []*RebateCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateCheckpointEngine(flagsValue *flags.Registry) *RebateCheckpointEngine {
	return &RebateCheckpointEngine{
		Steps: []RebateCheckpointFactor{
			&RoundingRebateCheckpointAdjuster{Step: 0.25},
			&CapRebateCheckpointAdjuster{Cap: 45415.0},
			&FlaggedRebateCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "rebate-checkpoint-adaptive",
				Percent: -1.3,
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 27308.3,
	}
}

// RebateCheckpointView how screens and exports show a rebate checkpoint.
type RebateCheckpointView struct {
	CodeText     string
	TitleText    string
	GraceDays    string
	Budget       string
	ReviewerText string
	Cost         string
	OwnerID      string
	Notes        string
	StatusLabel  string
}

func ToRebateCheckpointView(item *RebateCheckpoint) *RebateCheckpointView {
	return &RebateCheckpointView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		GraceDays:    strconv.Itoa(item.GraceDays),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ReviewerText: item.Reviewer,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		OwnerID:      item.OwnerID,
		Notes:        item.Notes,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRebateCheckpointViews(items []*RebateCheckpoint) []*RebateCheckpointView {
	views := []*RebateCheckpointView{}
	for _, item := range items {
		views = append(views, ToRebateCheckpointView(item))
	}
	return views
}

func SumRebateCheckpointView(view *RebateCheckpointView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedGraceDays) + parsedBudget + parsedCost, nil
}

// RebateCheckpointDesk moves rebate checkpoints through their life cycle and keeps a journal of what it did.
type RebateCheckpointDesk struct {
	Store     RebateCheckpointStore
	Validator *RebateCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateCheckpointEngine
}

func (r *RebateCheckpointDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateCheckpointDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate checkpoint %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateCheckpointStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RebateCheckpointDesk) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateCheckpointStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RebateCheckpointDesk) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate checkpoint %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateCheckpointDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateCheckpointDesk(store RebateCheckpointStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateCheckpointDesk {
	return &RebateCheckpointDesk{
		Store:     store,
		Validator: DefaultRebateCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateCheckpointEngine(flagsValue),
	}
}

// NormalizeRebateCheckpointCode puts a rebate checkpoint code in its canonical RC- form.
func NormalizeRebateCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RC-") {
		return clean
	}
	return fmt.Sprintf("RC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeRebateCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RebateCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeRebateCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeRebateCheckpoint() int {
	policy := retry.DefaultPolicy("rebate-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
