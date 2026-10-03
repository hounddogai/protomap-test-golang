package proposal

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

// RebateDigestStatus where a rebate digest is in its life cycle.
type RebateDigestStatus string

const (
	RebateDigestStatusRequested RebateDigestStatus = "requested"
	RebateDigestStatusGranted   RebateDigestStatus = "granted"
	RebateDigestStatusRevoked   RebateDigestStatus = "revoked"
	RebateDigestStatusExpired   RebateDigestStatus = "expired"
)

// RebateDigest is one rebate digest, with what the planners need to act on it.
type RebateDigest struct {
	Code       string
	Label      string
	PackSize   int
	Approved   bool
	Margin     float64
	Quantity   int
	Phone      string
	FloorValue float64
	Status     RebateDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateDigest) IsTerminal() bool {
	switch r.Status {
	case RebateDigestStatusExpired:
		return true
	}
	return false
}

func (r *RebateDigest) CanMoveTo(next RebateDigestStatus) bool {
	switch r.Status {
	case RebateDigestStatusRequested:
		return next == RebateDigestStatusGranted || next == RebateDigestStatusExpired
	case RebateDigestStatusGranted:
		return next == RebateDigestStatusRevoked
	case RebateDigestStatusRevoked:
		return next == RebateDigestStatusExpired
	}
	return false
}

func (r *RebateDigest) MoveTo(next RebateDigestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate digest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateDigest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RebateDigest) NetVolume() float64 {
	return math.Round((float64(r.PackSize)+r.FloorValue)*100) / 100
}

func (r *RebateDigest) Copy() *RebateDigest {
	return &RebateDigest{
		Code:       r.Code,
		Label:      r.Label,
		PackSize:   r.PackSize,
		Approved:   r.Approved,
		Margin:     r.Margin,
		Quantity:   r.Quantity,
		Phone:      r.Phone,
		FloorValue: r.FloorValue,
		Status:     r.Status,
	}
}

func (r *RebateDigest) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRebateDigest starts a rebate digest in status requested.
func NewRebateDigest(code string, label string) *RebateDigest {
	return &RebateDigest{
		Code:       code,
		Label:      label,
		PackSize:   0,
		Approved:   false,
		Margin:     0.0,
		Quantity:   0,
		Phone:      "",
		FloorValue: 0.0,
		Status:     RebateDigestStatusRequested,
	}
}

// RebateDigestRule is a rule a rebate digest must pass. Check returns its problems, or none.
type RebateDigestRule interface {
	Check(item *RebateDigest) []string
}

type RebateDigestCodeLengthRule struct {
	MaxLength int
}

var _ RebateDigestRule = (*RebateDigestCodeLengthRule)(nil)

func (r *RebateDigestCodeLengthRule) Check(item *RebateDigest) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateDigestMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RebateDigestRule = (*RebateDigestMarginRangeRule)(nil)

func (r *RebateDigestMarginRangeRule) Check(item *RebateDigest) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RebateDigestPackSizeRangeRule struct {
	Min int
	Max int
}

var _ RebateDigestRule = (*RebateDigestPackSizeRangeRule)(nil)

func (r *RebateDigestPackSizeRangeRule) Check(item *RebateDigest) []string {
	value := item.PackSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RebateDigestRequiredPhoneRule struct {
	Message string
}

var _ RebateDigestRule = (*RebateDigestRequiredPhoneRule)(nil)

func (r *RebateDigestRequiredPhoneRule) Check(item *RebateDigest) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RebateDigestValidator runs every rule of a rebate digest.
type RebateDigestValidator struct {
	Rules []RebateDigestRule
}

func (r *RebateDigestValidator) Validate(item *RebateDigest) []string {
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

func (r *RebateDigestValidator) RequireValid(item *RebateDigest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateDigestValidator) ValidateAll(items []*RebateDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateDigestValidator() *RebateDigestValidator {
	return &RebateDigestValidator{
		Rules: []RebateDigestRule{
			&RebateDigestCodeLengthRule{MaxLength: 16},
			&RebateDigestMarginRangeRule{Min: 3.1, Max: 3238.9},
			&RebateDigestPackSizeRangeRule{Min: 86400, Max: 86400},
			&RebateDigestRequiredPhoneRule{Message: "rebate digest needs this field"},
		},
	}
}

// RebateDigestStore keeps rebate digests by code.
type RebateDigestStore interface {
	Find(code string) (*RebateDigest, bool)
	Save(item *RebateDigest)
	Remove(code string) bool
	List() []*RebateDigest
}

// MemoryRebateDigestStore keeps records in memory, in the order they were first saved.
type MemoryRebateDigestStore struct {
	Items map[string]*RebateDigest
	Order []string
}

var _ RebateDigestStore = (*MemoryRebateDigestStore)(nil)

func (m *MemoryRebateDigestStore) Find(code string) (*RebateDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateDigestStore) Save(item *RebateDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateDigestStore) Remove(code string) bool {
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

func (m *MemoryRebateDigestStore) List() []*RebateDigest {
	out := []*RebateDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateDigestStore() RebateDigestStore {
	return &MemoryRebateDigestStore{Items: map[string]*RebateDigest{}, Order: []string{}}
}

// CachedRebateDigestStore serves reads from a short-lived cache in front of another store.
type CachedRebateDigestStore struct {
	Inner  RebateDigestStore
	Cache  *cache.TTLCache[*RebateDigest]
	Hits   int
	Misses int
}

var _ RebateDigestStore = (*CachedRebateDigestStore)(nil)

func (c *CachedRebateDigestStore) Find(code string) (*RebateDigest, bool) {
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

func (c *CachedRebateDigestStore) Save(item *RebateDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateDigestStore) List() []*RebateDigest {
	return c.Inner.List()
}

func NewCachedRebateDigestStore(inner RebateDigestStore, ttl int, clockValue clock.Clock) RebateDigestStore {
	return &CachedRebateDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateDigestQuery selects rebate digests. Empty fields match all.
type RebateDigestQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (r *RebateDigestQuery) Matches(item *RebateDigest) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Margin < r.MinMargin {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateDigestQuery) Apply(items []*RebateDigest) []*RebateDigest {
	matched := collections.Filter(items, func(candidate *RebateDigest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateDigests(store RebateDigestStore, query *RebateDigestQuery) []*RebateDigest {
	return query.Apply(store.List())
}

// RebateDigestModifier is one step of the rebate digest calculation.
type RebateDigestModifier interface {
	Describe() string
	Adjust(item *RebateDigest, value float64) float64
}

type RebateDigestMarginOffsetAdjuster struct {
	Weight float64
}

var _ RebateDigestModifier = (*RebateDigestMarginOffsetAdjuster)(nil)

func (r *RebateDigestMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", r.Weight)
}

func (r *RebateDigestMarginOffsetAdjuster) Adjust(item *RebateDigest, value float64) float64 {
	return value + item.Margin*r.Weight
}

type MinimumRebateDigestAdjuster struct {
	Minimum float64
}

var _ RebateDigestModifier = (*MinimumRebateDigestAdjuster)(nil)

func (m *MinimumRebateDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateDigestAdjuster) Adjust(item *RebateDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedRebateDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateDigestModifier = (*FlaggedRebateDigestAdjuster)(nil)

func (f *FlaggedRebateDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateDigestAdjuster) Adjust(item *RebateDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingRebateDigestAdjuster struct {
	Step float64
}

var _ RebateDigestModifier = (*RoundingRebateDigestAdjuster)(nil)

func (r *RoundingRebateDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateDigestAdjuster) Adjust(item *RebateDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRebateDigestAdjuster struct {
	Percent float64
}

var _ RebateDigestModifier = (*PercentRebateDigestAdjuster)(nil)

func (p *PercentRebateDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateDigestAdjuster) Adjust(item *RebateDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapRebateDigestAdjuster struct {
	Cap float64
}

var _ RebateDigestModifier = (*CapRebateDigestAdjuster)(nil)

func (c *CapRebateDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateDigestAdjuster) Adjust(item *RebateDigest, value float64) float64 {
	return min(value, c.Cap)
}

// RebateDigestEngine runs the rebate digest steps in order and keeps a trace of each.
type RebateDigestEngine struct {
	Steps   []RebateDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateDigestEngine) Run(item *RebateDigest) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateDigestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateDigestEngine) EvaluateAll(items []*RebateDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateDigestEngine(flagsValue *flags.Registry) *RebateDigestEngine {
	return &RebateDigestEngine{
		Steps: []RebateDigestModifier{
			&RebateDigestMarginOffsetAdjuster{Weight: 0.4},
			&MinimumRebateDigestAdjuster{Minimum: 15.0},
			&FlaggedRebateDigestAdjuster{Flags: flagsValue, Flag: "rebate-digest-pending", Percent: -9.8},
			&RoundingRebateDigestAdjuster{Step: 0.25},
			&PercentRebateDigestAdjuster{Percent: -13.1},
			&CapRebateDigestAdjuster{Cap: 11297.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 22918.6,
	}
}

// RebateDigestView how screens and exports show a rebate digest.
type RebateDigestView struct {
	Code         string
	LabelText    string
	PackSize     string
	ApprovedText string
	Margin       string
	Quantity     string
	PhoneText    string
	FloorValue   string
	StatusLabel  string
}

func ToRebateDigestView(item *RebateDigest) *RebateDigestView {
	return &RebateDigestView{
		Code:         item.Code,
		LabelText:    item.Label,
		PackSize:     strconv.Itoa(item.PackSize),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Margin:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		PhoneText:    item.Phone,
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRebateDigestViews(items []*RebateDigest) []*RebateDigestView {
	views := []*RebateDigestView{}
	for _, item := range items {
		views = append(views, ToRebateDigestView(item))
	}
	return views
}

func SumRebateDigestView(view *RebateDigestView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedPackSize) + parsedMargin + float64(parsedQuantity), nil
}

// RebateDigestService moves rebate digests through their life cycle and keeps a journal of what it did.
type RebateDigestService struct {
	Store     RebateDigestStore
	Validator *RebateDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateDigestEngine
}

func (r *RebateDigestService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateDigestService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate digest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateDigestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (r *RebateDigestService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate digest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateDigestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (r *RebateDigestService) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate digest %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateDigestService) Sweep(cutoff int) int {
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

func NewRebateDigestService(store RebateDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateDigestService {
	return &RebateDigestService{
		Store:     store,
		Validator: DefaultRebateDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateDigestEngine(flagsValue),
	}
}

// ClassifyRebateDigest names the band a rebate digest score falls in.
func ClassifyRebateDigest(score float64) string {
	if score < 2.9 {
		return "minimal"
	}
	if score < 46.1 {
		return "low"
	}
	if score < 53.4 {
		return "ok"
	}
	return "elevated"
}

// RebateDigestBudgetFit counts how many amounts fit in a budget of 84301.0, in order.
func RebateDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84301.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRebateDigest runs the default retry policy against a probe that succeeds late.
func ProbeRebateDigest() int {
	policy := retry.DefaultPolicy("rebate-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
