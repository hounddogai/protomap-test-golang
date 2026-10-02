// Package checkpoint holds the journal checkpoint records of ledgerops's journal work, and the rules, stores,
// and calculations around them.
package checkpoint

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

// JournalCheckpointStatus where a journal checkpoint is in its life cycle.
type JournalCheckpointStatus string

const (
	JournalCheckpointStatusProposed  JournalCheckpointStatus = "proposed"
	JournalCheckpointStatusApproved  JournalCheckpointStatus = "approved"
	JournalCheckpointStatusRejected  JournalCheckpointStatus = "rejected"
	JournalCheckpointStatusWithdrawn JournalCheckpointStatus = "withdrawn"
)

// JournalCheckpoint is a journal checkpoint as the journal team keeps it.
type JournalCheckpoint struct {
	Code       string
	Name       string
	CreatedAt  int
	Limit      int
	Unit       string
	UnitPrice  float64
	Amount     float64
	Attributes map[string]string
	Status     JournalCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalCheckpoint) IsTerminal() bool {
	switch j.Status {
	case JournalCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (j *JournalCheckpoint) CanMoveTo(next JournalCheckpointStatus) bool {
	switch j.Status {
	case JournalCheckpointStatusProposed:
		return next == JournalCheckpointStatusRejected
	case JournalCheckpointStatusApproved:
		switch next {
		case JournalCheckpointStatusRejected, JournalCheckpointStatusWithdrawn:
			return true
		}
		return false
	case JournalCheckpointStatusRejected:
		return next == JournalCheckpointStatusWithdrawn
	}
	return false
}

func (j *JournalCheckpoint) MoveTo(next JournalCheckpointStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal checkpoint %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.CreatedAt = int(time.Now().Unix())
	return nil
}

func (j *JournalCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", j.Code, j.Name)
}

func (j *JournalCheckpoint) Attribute(key string, fallback string) string {
	found, ok := j.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (j *JournalCheckpoint) NetTotal() float64 {
	return math.Round((float64(j.Limit)-j.UnitPrice)*100) / 100
}

func (j *JournalCheckpoint) Copy() *JournalCheckpoint {
	return &JournalCheckpoint{
		Code:       j.Code,
		Name:       j.Name,
		CreatedAt:  j.CreatedAt,
		Limit:      j.Limit,
		Unit:       j.Unit,
		UnitPrice:  j.UnitPrice,
		Amount:     j.Amount,
		Attributes: j.Attributes,
		Status:     j.Status,
	}
}

func (j *JournalCheckpoint) GroupKey() string {
	return text.Normalize(j.Unit)
}

// NewJournalCheckpoint starts a journal checkpoint in status proposed.
func NewJournalCheckpoint(code string, name string) *JournalCheckpoint {
	return &JournalCheckpoint{
		Code:       code,
		Name:       name,
		CreatedAt:  0,
		Limit:      0,
		Unit:       "",
		UnitPrice:  0.0,
		Amount:     0.0,
		Attributes: map[string]string{},
		Status:     JournalCheckpointStatusProposed,
	}
}

// JournalCheckpointRule is a rule a journal checkpoint must pass. Check returns its problems, or none.
type JournalCheckpointRule interface {
	Check(item *JournalCheckpoint) []string
}

type JournalCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ JournalCheckpointRule = (*JournalCheckpointCodeLengthRule)(nil)

func (j *JournalCheckpointCodeLengthRule) Check(item *JournalCheckpoint) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalCheckpointCodePrefixRule struct {
	Prefix string
}

var _ JournalCheckpointRule = (*JournalCheckpointCodePrefixRule)(nil)

func (j *JournalCheckpointCodePrefixRule) Check(item *JournalCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalCheckpointRequiredCodeRule struct {
	Message string
}

var _ JournalCheckpointRule = (*JournalCheckpointRequiredCodeRule)(nil)

func (j *JournalCheckpointRequiredCodeRule) Check(item *JournalCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalCheckpointLimitRangeRule struct {
	Min int
	Max int
}

var _ JournalCheckpointRule = (*JournalCheckpointLimitRangeRule)(nil)

func (j *JournalCheckpointLimitRangeRule) Check(item *JournalCheckpoint) []string {
	value := item.Limit
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalCheckpointAllowedNameRule struct {
	Allowed []string
}

var _ JournalCheckpointRule = (*JournalCheckpointAllowedNameRule)(nil)

func (j *JournalCheckpointAllowedNameRule) Check(item *JournalCheckpoint) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is too long", item.Name)}
	}
	return []string{}
}

// JournalCheckpointValidator runs every rule of a journal checkpoint.
type JournalCheckpointValidator struct {
	Rules []JournalCheckpointRule
}

func (j *JournalCheckpointValidator) Validate(item *JournalCheckpoint) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalCheckpointValidator) RequireValid(item *JournalCheckpoint) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalCheckpointValidator) ValidateAll(items []*JournalCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalCheckpointValidator() *JournalCheckpointValidator {
	return &JournalCheckpointValidator{
		Rules: []JournalCheckpointRule{
			&JournalCheckpointCodeLengthRule{MaxLength: 16},
			&JournalCheckpointCodePrefixRule{Prefix: "Q"},
			&JournalCheckpointRequiredCodeRule{Message: "journal checkpoint needs this field"},
			&JournalCheckpointLimitRangeRule{Min: 32, Max: 255},
			&JournalCheckpointAllowedNameRule{Allowed: []string{}},
		},
	}
}

// JournalCheckpointStore keeps journal checkpoints by code.
type JournalCheckpointStore interface {
	Find(code string) (*JournalCheckpoint, bool)
	Save(item *JournalCheckpoint)
	Remove(code string) bool
	List() []*JournalCheckpoint
}

// MemoryJournalCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryJournalCheckpointStore struct {
	Items map[string]*JournalCheckpoint
	Order []string
}

var _ JournalCheckpointStore = (*MemoryJournalCheckpointStore)(nil)

func (m *MemoryJournalCheckpointStore) Find(code string) (*JournalCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalCheckpointStore) Save(item *JournalCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalCheckpointStore) Remove(code string) bool {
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

func (m *MemoryJournalCheckpointStore) List() []*JournalCheckpoint {
	out := []*JournalCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalCheckpointStore() JournalCheckpointStore {
	return &MemoryJournalCheckpointStore{Items: map[string]*JournalCheckpoint{}, Order: []string{}}
}

// CachedJournalCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedJournalCheckpointStore struct {
	Inner  JournalCheckpointStore
	Cache  *cache.TTLCache[*JournalCheckpoint]
	Hits   int
	Misses int
}

var _ JournalCheckpointStore = (*CachedJournalCheckpointStore)(nil)

func (c *CachedJournalCheckpointStore) Find(code string) (*JournalCheckpoint, bool) {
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

func (c *CachedJournalCheckpointStore) Save(item *JournalCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalCheckpointStore) List() []*JournalCheckpoint {
	return c.Inner.List()
}

func NewCachedJournalCheckpointStore(inner JournalCheckpointStore, ttl int, clockValue clock.Clock) JournalCheckpointStore {
	return &CachedJournalCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalCheckpointQuery selects journal checkpoints. Empty fields match all.
type JournalCheckpointQuery struct {
	Unit         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (j *JournalCheckpointQuery) Matches(item *JournalCheckpoint) bool {
	if j.Unit != "" && text.Normalize(item.Unit) != text.Normalize(j.Unit) {
		return false
	}
	if item.CreatedAt < j.MinCreatedAt {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalCheckpointQuery) Apply(items []*JournalCheckpoint) []*JournalCheckpoint {
	matched := collections.Filter(items, func(candidate *JournalCheckpoint) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalCheckpoints(store JournalCheckpointStore, query *JournalCheckpointQuery) []*JournalCheckpoint {
	return query.Apply(store.List())
}

// JournalCheckpointStep is one step of the journal checkpoint calculation.
type JournalCheckpointStep interface {
	Describe() string
	Adjust(item *JournalCheckpoint, value float64) float64
}

type MinimumJournalCheckpointAdjuster struct {
	Minimum float64
}

var _ JournalCheckpointStep = (*MinimumJournalCheckpointAdjuster)(nil)

func (m *MinimumJournalCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalCheckpointAdjuster) Adjust(item *JournalCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitJournalCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ JournalCheckpointStep = (*UnitJournalCheckpointAdjuster)(nil)

func (u *UnitJournalCheckpointAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitJournalCheckpointAdjuster) Adjust(item *JournalCheckpoint, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedJournalCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalCheckpointStep = (*FlaggedJournalCheckpointAdjuster)(nil)

func (f *FlaggedJournalCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalCheckpointAdjuster) Adjust(item *JournalCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentJournalCheckpointAdjuster struct {
	Percent float64
}

var _ JournalCheckpointStep = (*PercentJournalCheckpointAdjuster)(nil)

func (p *PercentJournalCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalCheckpointAdjuster) Adjust(item *JournalCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapJournalCheckpointAdjuster struct {
	Cap float64
}

var _ JournalCheckpointStep = (*CapJournalCheckpointAdjuster)(nil)

func (c *CapJournalCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalCheckpointAdjuster) Adjust(item *JournalCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

// JournalCheckpointEngine runs the journal checkpoint steps in order and keeps a trace of each.
type JournalCheckpointEngine struct {
	Steps   []JournalCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalCheckpointEngine) Compute(item *JournalCheckpoint) float64 {
	current := item.NetTotal()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalCheckpointEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalCheckpointEngine) EvaluateAll(items []*JournalCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalCheckpointEngine(flagsValue *flags.Registry) *JournalCheckpointEngine {
	return &JournalCheckpointEngine{
		Steps: []JournalCheckpointStep{
			&MinimumJournalCheckpointAdjuster{Minimum: 12.8},
			&UnitJournalCheckpointAdjuster{Factors: map[string]float64{"retail": 0.83}},
			&FlaggedJournalCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "journal-checkpoint-capped",
				Percent: 2.7,
			},
			&PercentJournalCheckpointAdjuster{Percent: -3.8},
			&CapJournalCheckpointAdjuster{Cap: 42505.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 62451.9,
	}
}

// JournalCheckpointView how screens and exports show a journal checkpoint.
type JournalCheckpointView struct {
	Code        string
	Name        string
	CreatedAt   string
	LimitText   string
	Unit        string
	UnitPrice   string
	AmountText  string
	StatusLabel string
}

func ToJournalCheckpointView(item *JournalCheckpoint) *JournalCheckpointView {
	return &JournalCheckpointView{
		Code:        item.Code,
		Name:        item.Name,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		LimitText:   strconv.Itoa(item.Limit),
		Unit:        item.Unit,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToJournalCheckpointViews(items []*JournalCheckpoint) []*JournalCheckpointView {
	views := []*JournalCheckpointView{}
	for _, item := range items {
		views = append(views, ToJournalCheckpointView(item))
	}
	return views
}

func SumJournalCheckpointView(view *JournalCheckpointView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedLimit) + parsedUnitPrice, nil
}

// JournalCheckpointCoordinator moves journal checkpoints through their life cycle and keeps a journal of what
// it did.
type JournalCheckpointCoordinator struct {
	Store     JournalCheckpointStore
	Validator *JournalCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalCheckpointEngine
}

func (j *JournalCheckpointCoordinator) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalCheckpointCoordinator) Submit(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal checkpoint %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalCheckpointStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (j *JournalCheckpointCoordinator) Complete(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalCheckpointStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (j *JournalCheckpointCoordinator) Quote(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal checkpoint %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalCheckpointCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalCheckpointCoordinator(store JournalCheckpointStore, clockValue clock.Clock, flagsValue *flags.Registry) *JournalCheckpointCoordinator {
	return &JournalCheckpointCoordinator{
		Store:     store,
		Validator: DefaultJournalCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalCheckpointEngine(flagsValue),
	}
}

// NormalizeJournalCheckpointCode puts a journal checkpoint code in its canonical JC- form.
func NormalizeJournalCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JC-") {
		return clean
	}
	return fmt.Sprintf("JC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyJournalCheckpoint names the band a journal checkpoint score falls in.
func ClassifyJournalCheckpoint(score float64) string {
	if score < 10.8 {
		return "medium"
	}
	if score < 28.9 {
		return "elevated"
	}
	if score < 80.9 {
		return "watch"
	}
	return "minimal"
}
