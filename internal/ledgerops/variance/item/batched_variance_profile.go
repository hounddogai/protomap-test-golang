package item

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

// BatchedVarianceProfileStatus where a batched variance profile is in its life cycle.
type BatchedVarianceProfileStatus string

const (
	BatchedVarianceProfileStatusOpen     BatchedVarianceProfileStatus = "open"
	BatchedVarianceProfileStatusInReview BatchedVarianceProfileStatus = "in_review"
	BatchedVarianceProfileStatusResolved BatchedVarianceProfileStatus = "resolved"
	BatchedVarianceProfileStatusReopened BatchedVarianceProfileStatus = "reopened"
	BatchedVarianceProfileStatusArchived BatchedVarianceProfileStatus = "archived"
)

// BatchedVarianceProfile is one batched variance profile, with what the planners need to act on it.
type BatchedVarianceProfile struct {
	Code         string
	Title        string
	Tags         []string
	Source       string
	Pinned       bool
	Amount       float64
	Phone        string
	ContactEmail string
	TaxCode      string
	Status       BatchedVarianceProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedVarianceProfile) IsTerminal() bool {
	switch b.Status {
	case BatchedVarianceProfileStatusArchived:
		return true
	}
	return false
}

func (b *BatchedVarianceProfile) CanMoveTo(next BatchedVarianceProfileStatus) bool {
	switch b.Status {
	case BatchedVarianceProfileStatusOpen:
		return next == BatchedVarianceProfileStatusArchived
	case BatchedVarianceProfileStatusInReview:
		switch next {
		case BatchedVarianceProfileStatusResolved, BatchedVarianceProfileStatusReopened:
			return true
		}
		return false
	case BatchedVarianceProfileStatusResolved:
		switch next {
		case BatchedVarianceProfileStatusReopened, BatchedVarianceProfileStatusArchived:
			return true
		}
		return false
	case BatchedVarianceProfileStatusReopened:
		return next == BatchedVarianceProfileStatusArchived
	}
	return false
}

func (b *BatchedVarianceProfile) MoveTo(next BatchedVarianceProfileStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched variance profile %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedVarianceProfile) Label() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Title)
}

func (b *BatchedVarianceProfile) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BatchedVarianceProfile) MeasuredValue() float64 {
	return b.Amount
}

func (b *BatchedVarianceProfile) Copy() *BatchedVarianceProfile {
	return &BatchedVarianceProfile{
		Code:         b.Code,
		Title:        b.Title,
		Tags:         b.Tags,
		Source:       b.Source,
		Pinned:       b.Pinned,
		Amount:       b.Amount,
		Phone:        b.Phone,
		ContactEmail: b.ContactEmail,
		TaxCode:      b.TaxCode,
		Status:       b.Status,
	}
}

func (b *BatchedVarianceProfile) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBatchedVarianceProfile starts a batched variance profile in status open.
func NewBatchedVarianceProfile(code string, title string) *BatchedVarianceProfile {
	return &BatchedVarianceProfile{
		Code:         code,
		Title:        title,
		Tags:         []string{},
		Source:       "",
		Pinned:       false,
		Amount:       0.0,
		Phone:        "",
		ContactEmail: "",
		TaxCode:      "",
		Status:       BatchedVarianceProfileStatusOpen,
	}
}

// BatchedVarianceProfileRule is a rule a batched variance profile must pass. Check returns its problems, or
// none.
type BatchedVarianceProfileRule interface {
	Check(itemValue *BatchedVarianceProfile) []string
}

type BatchedVarianceProfileTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ BatchedVarianceProfileRule = (*BatchedVarianceProfileTagsLimitRule)(nil)

func (b *BatchedVarianceProfileTagsLimitRule) Check(itemValue *BatchedVarianceProfile) []string {
	problems := []string{}
	if len(itemValue.Tags) > b.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(itemValue.Tags), b.MaxCount))
	}
	for _, tag := range itemValue.Tags {
		if slices.Contains(b.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type BatchedVarianceProfilePhoneLengthRule struct {
	MaxLength int
}

var _ BatchedVarianceProfileRule = (*BatchedVarianceProfilePhoneLengthRule)(nil)

func (b *BatchedVarianceProfilePhoneLengthRule) Check(itemValue *BatchedVarianceProfile) []string {
	size := len(itemValue.Phone)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedVarianceProfileSourceLengthRule struct {
	MaxLength int
}

var _ BatchedVarianceProfileRule = (*BatchedVarianceProfileSourceLengthRule)(nil)

func (b *BatchedVarianceProfileSourceLengthRule) Check(itemValue *BatchedVarianceProfile) []string {
	size := len(itemValue.Source)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedVarianceProfileValidator runs every rule of a batched variance profile.
type BatchedVarianceProfileValidator struct {
	Rules []BatchedVarianceProfileRule
}

func (b *BatchedVarianceProfileValidator) Validate(itemValue *BatchedVarianceProfile) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		found := rule.Check(itemValue)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", itemValue.Code, problem))
		}
	}
	return problems
}

func (b *BatchedVarianceProfileValidator) RequireValid(itemValue *BatchedVarianceProfile) error {
	problems := b.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedVarianceProfileValidator) ValidateAll(items []*BatchedVarianceProfile) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := b.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultBatchedVarianceProfileValidator() *BatchedVarianceProfileValidator {
	return &BatchedVarianceProfileValidator{
		Rules: []BatchedVarianceProfileRule{
			&BatchedVarianceProfileTagsLimitRule{MaxCount: 3600, Banned: []string{"primary"}},
			&BatchedVarianceProfilePhoneLengthRule{MaxLength: 3600},
			&BatchedVarianceProfileSourceLengthRule{MaxLength: 32},
		},
	}
}

// BatchedVarianceProfileStore keeps batched variance profiles by code.
type BatchedVarianceProfileStore interface {
	Find(code string) (*BatchedVarianceProfile, bool)
	Save(itemValue *BatchedVarianceProfile)
	Remove(code string) bool
	List() []*BatchedVarianceProfile
}

// MemoryBatchedVarianceProfileStore keeps records in memory, in the order they were first saved.
type MemoryBatchedVarianceProfileStore struct {
	Items map[string]*BatchedVarianceProfile
	Order []string
}

var _ BatchedVarianceProfileStore = (*MemoryBatchedVarianceProfileStore)(nil)

func (m *MemoryBatchedVarianceProfileStore) Find(code string) (*BatchedVarianceProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedVarianceProfileStore) Save(itemValue *BatchedVarianceProfile) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryBatchedVarianceProfileStore) Remove(code string) bool {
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

func (m *MemoryBatchedVarianceProfileStore) List() []*BatchedVarianceProfile {
	out := []*BatchedVarianceProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedVarianceProfileStore() BatchedVarianceProfileStore {
	return &MemoryBatchedVarianceProfileStore{Items: map[string]*BatchedVarianceProfile{}, Order: []string{}}
}

// CachedBatchedVarianceProfileStore serves reads from a short-lived cache in front of another store.
type CachedBatchedVarianceProfileStore struct {
	Inner  BatchedVarianceProfileStore
	Cache  *cache.TTLCache[*BatchedVarianceProfile]
	Hits   int
	Misses int
}

var _ BatchedVarianceProfileStore = (*CachedBatchedVarianceProfileStore)(nil)

func (c *CachedBatchedVarianceProfileStore) Find(code string) (*BatchedVarianceProfile, bool) {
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

func (c *CachedBatchedVarianceProfileStore) Save(itemValue *BatchedVarianceProfile) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedBatchedVarianceProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedVarianceProfileStore) List() []*BatchedVarianceProfile {
	return c.Inner.List()
}

func NewCachedBatchedVarianceProfileStore(inner BatchedVarianceProfileStore, ttl int, clockValue clock.Clock) BatchedVarianceProfileStore {
	return &CachedBatchedVarianceProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedVarianceProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedVarianceProfileQuery selects batched variance profiles. Empty fields match all.
type BatchedVarianceProfileQuery struct {
	Source    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (b *BatchedVarianceProfileQuery) Matches(itemValue *BatchedVarianceProfile) bool {
	if b.Source != "" && text.Normalize(itemValue.Source) != text.Normalize(b.Source) {
		return false
	}
	if itemValue.Amount < b.MinAmount {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (b *BatchedVarianceProfileQuery) Apply(items []*BatchedVarianceProfile) []*BatchedVarianceProfile {
	matched := collections.Filter(items, func(candidate *BatchedVarianceProfile) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedVarianceProfiles(store BatchedVarianceProfileStore, query *BatchedVarianceProfileQuery) []*BatchedVarianceProfile {
	return query.Apply(store.List())
}

// BatchedVarianceProfileModifier is one step of the batched variance profile calculation.
type BatchedVarianceProfileModifier interface {
	Describe() string
	Adjust(itemValue *BatchedVarianceProfile, value float64) float64
}

type CapBatchedVarianceProfileAdjuster struct {
	Cap float64
}

var _ BatchedVarianceProfileModifier = (*CapBatchedVarianceProfileAdjuster)(nil)

func (c *CapBatchedVarianceProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedVarianceProfileAdjuster) Adjust(itemValue *BatchedVarianceProfile, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedBatchedVarianceProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedVarianceProfileModifier = (*FlaggedBatchedVarianceProfileAdjuster)(nil)

func (f *FlaggedBatchedVarianceProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedVarianceProfileAdjuster) Adjust(itemValue *BatchedVarianceProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, itemValue.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentBatchedVarianceProfileAdjuster struct {
	Percent float64
}

var _ BatchedVarianceProfileModifier = (*PercentBatchedVarianceProfileAdjuster)(nil)

func (p *PercentBatchedVarianceProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedVarianceProfileAdjuster) Adjust(itemValue *BatchedVarianceProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingBatchedVarianceProfileAdjuster struct {
	Step float64
}

var _ BatchedVarianceProfileModifier = (*RoundingBatchedVarianceProfileAdjuster)(nil)

func (r *RoundingBatchedVarianceProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedVarianceProfileAdjuster) Adjust(itemValue *BatchedVarianceProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumBatchedVarianceProfileAdjuster struct {
	Minimum float64
}

var _ BatchedVarianceProfileModifier = (*MinimumBatchedVarianceProfileAdjuster)(nil)

func (m *MinimumBatchedVarianceProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedVarianceProfileAdjuster) Adjust(itemValue *BatchedVarianceProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BatchedVarianceProfileEngine runs the batched variance profile steps in order and keeps a trace of each.
type BatchedVarianceProfileEngine struct {
	Steps   []BatchedVarianceProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedVarianceProfileEngine) Price(itemValue *BatchedVarianceProfile) float64 {
	current := itemValue.MeasuredValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(itemValue, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedVarianceProfileEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedVarianceProfileEngine) EvaluateAll(items []*BatchedVarianceProfile) map[string]float64 {
	results := map[string]float64{}
	for _, itemValue := range items {
		results[itemValue.Code] = b.Price(itemValue)
	}
	return results
}

func DefaultBatchedVarianceProfileEngine(flagsValue *flags.Registry) *BatchedVarianceProfileEngine {
	return &BatchedVarianceProfileEngine{
		Steps: []BatchedVarianceProfileModifier{
			&CapBatchedVarianceProfileAdjuster{Cap: 12904.0},
			&FlaggedBatchedVarianceProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-variance-profile-scheduled",
				Percent: -5.8,
			},
			&PercentBatchedVarianceProfileAdjuster{Percent: 23.1},
			&RoundingBatchedVarianceProfileAdjuster{Step: 0.25},
			&MinimumBatchedVarianceProfileAdjuster{Minimum: 5.1},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 80158.6,
	}
}

// BatchedVarianceProfileView how screens and exports show a batched variance profile.
type BatchedVarianceProfileView struct {
	CodeText     string
	Title        string
	Source       string
	Pinned       string
	AmountText   string
	Phone        string
	ContactEmail string
	TaxCodeText  string
	StatusLabel  string
}

func ToBatchedVarianceProfileView(itemValue *BatchedVarianceProfile) *BatchedVarianceProfileView {
	return &BatchedVarianceProfileView{
		CodeText:     itemValue.Code,
		Title:        itemValue.Title,
		Source:       itemValue.Source,
		Pinned:       fmt.Sprintf("%v", itemValue.Pinned),
		AmountText:   strconv.FormatFloat(itemValue.Amount, 'f', 2, 64),
		Phone:        itemValue.Phone,
		ContactEmail: itemValue.ContactEmail,
		TaxCodeText:  itemValue.TaxCode,
		StatusLabel:  strings.ToUpper(string(itemValue.Status)),
	}
}

func ToBatchedVarianceProfileViews(items []*BatchedVarianceProfile) []*BatchedVarianceProfileView {
	views := []*BatchedVarianceProfileView{}
	for _, itemValue := range items {
		views = append(views, ToBatchedVarianceProfileView(itemValue))
	}
	return views
}

func SumBatchedVarianceProfileView(view *BatchedVarianceProfileView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// BatchedVarianceProfileDesk moves batched variance profiles through their life cycle and keeps a journal of
// what it did.
type BatchedVarianceProfileDesk struct {
	Store     BatchedVarianceProfileStore
	Validator *BatchedVarianceProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BatchedVarianceProfileEngine
}

func (b *BatchedVarianceProfileDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BatchedVarianceProfileDesk) Submit(code string) error {
	itemValue, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched variance profile %v not found", code)
	}
	if err := b.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(BatchedVarianceProfileStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(itemValue)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BatchedVarianceProfileDesk) Settle(code string, reason string) error {
	itemValue, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("batched variance profile %v not found", code)
	}
	if itemValue.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(BatchedVarianceProfileStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(itemValue)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BatchedVarianceProfileDesk) Score(code string) (float64, error) {
	itemValue, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("batched variance profile %v not found", code)
	}
	result := b.Engine.Price(itemValue)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BatchedVarianceProfileDesk) Audit(cutoff int) int {
	changed := 0
	for _, itemValue := range b.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBatchedVarianceProfileDesk(store BatchedVarianceProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *BatchedVarianceProfileDesk {
	return &BatchedVarianceProfileDesk{
		Store:     store,
		Validator: DefaultBatchedVarianceProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBatchedVarianceProfileEngine(flagsValue),
	}
}

func BatchedVarianceProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeBatchedVarianceProfile runs the default retry policy against a probe that succeeds late.
func ProbeBatchedVarianceProfile() int {
	policy := retry.DefaultPolicy("batched-variance-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BatchedVarianceProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyBatchedVarianceProfile names the band a batched variance profile score falls in.
func ClassifyBatchedVarianceProfile(score float64) string {
	if score < 31.5 {
		return "medium"
	}
	if score < 46.6 {
		return "watch"
	}
	if score < 86.7 {
		return "low"
	}
	if score < 90.9 {
		return "minimal"
	}
	return "high"
}
