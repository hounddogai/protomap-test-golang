package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandClaimStatus where a demand claim is in its life cycle.
type DemandClaimStatus string

const (
	DemandClaimStatusRequested DemandClaimStatus = "requested"
	DemandClaimStatusGranted   DemandClaimStatus = "granted"
	DemandClaimStatusRevoked   DemandClaimStatus = "revoked"
	DemandClaimStatusExpired   DemandClaimStatus = "expired"
)

// DemandClaim is one demand claim, with what the planners need to act on it.
type DemandClaim struct {
	Code      string
	Label     string
	Region    string
	ShelfCode string
	GraceDays int
	Currency  string
	Capacity  int
	ExpiresAt int
	Unit      string
	Notes     string
	Pinned    bool
	Status    DemandClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandClaim) IsTerminal() bool {
	switch d.Status {
	case DemandClaimStatusExpired:
		return true
	}
	return false
}

func (d *DemandClaim) CanMoveTo(next DemandClaimStatus) bool {
	switch d.Status {
	case DemandClaimStatusRequested:
		switch next {
		case DemandClaimStatusRevoked, DemandClaimStatusExpired:
			return true
		}
		return false
	case DemandClaimStatusGranted:
		return next == DemandClaimStatusExpired
	case DemandClaimStatusRevoked:
		switch next {
		case DemandClaimStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DemandClaim) MoveTo(next DemandClaimStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand claim %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (d *DemandClaim) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DemandClaim) AdjustedValue() float64 {
	return math.Round((float64(d.GraceDays)-float64(d.Capacity))*100) / 100
}

func (d *DemandClaim) Copy() *DemandClaim {
	return &DemandClaim{
		Code:      d.Code,
		Label:     d.Label,
		Region:    d.Region,
		ShelfCode: d.ShelfCode,
		GraceDays: d.GraceDays,
		Currency:  d.Currency,
		Capacity:  d.Capacity,
		ExpiresAt: d.ExpiresAt,
		Unit:      d.Unit,
		Notes:     d.Notes,
		Pinned:    d.Pinned,
		Status:    d.Status,
	}
}

func (d *DemandClaim) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDemandClaim starts a demand claim in status requested.
func NewDemandClaim(code string, label string) *DemandClaim {
	return &DemandClaim{
		Code:      code,
		Label:     label,
		Region:    "",
		ShelfCode: "",
		GraceDays: 0,
		Currency:  "",
		Capacity:  0,
		ExpiresAt: 0,
		Unit:      "",
		Notes:     "",
		Pinned:    false,
		Status:    DemandClaimStatusRequested,
	}
}

// DemandClaimRule is a rule a demand claim must pass. Check returns its problems, or none.
type DemandClaimRule interface {
	Check(item *DemandClaim) []string
}

type DemandClaimCodePrefixRule struct {
	Prefix string
}

var _ DemandClaimRule = (*DemandClaimCodePrefixRule)(nil)

func (d *DemandClaimCodePrefixRule) Check(item *DemandClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DemandClaimRequiredRegionRule struct {
	Message string
}

var _ DemandClaimRule = (*DemandClaimRequiredRegionRule)(nil)

func (d *DemandClaimRequiredRegionRule) Check(item *DemandClaim) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandClaimGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ DemandClaimRule = (*DemandClaimGraceDaysRangeRule)(nil)

func (d *DemandClaimGraceDaysRangeRule) Check(item *DemandClaim) []string {
	value := item.GraceDays
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, d.Max))
	}
	return problems
}

// DemandClaimValidator runs every rule of a demand claim.
type DemandClaimValidator struct {
	Rules []DemandClaimRule
}

func (d *DemandClaimValidator) Validate(item *DemandClaim) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandClaimValidator) RequireValid(item *DemandClaim) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandClaimValidator) ValidateAll(items []*DemandClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandClaimValidator() *DemandClaimValidator {
	return &DemandClaimValidator{
		Rules: []DemandClaimRule{
			&DemandClaimCodePrefixRule{Prefix: "REF"},
			&DemandClaimRequiredRegionRule{Message: "demand claim needs a value"},
			&DemandClaimGraceDaysRangeRule{Min: 16, Max: 80},
		},
	}
}

// DemandClaimStore keeps demand claims by code.
type DemandClaimStore interface {
	Find(code string) (*DemandClaim, bool)
	Save(item *DemandClaim)
	Remove(code string) bool
	List() []*DemandClaim
}

// MemoryDemandClaimStore keeps records in memory, in the order they were first saved.
type MemoryDemandClaimStore struct {
	Items map[string]*DemandClaim
	Order []string
}

var _ DemandClaimStore = (*MemoryDemandClaimStore)(nil)

func (m *MemoryDemandClaimStore) Find(code string) (*DemandClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandClaimStore) Save(item *DemandClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandClaimStore) Remove(code string) bool {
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

func (m *MemoryDemandClaimStore) List() []*DemandClaim {
	out := []*DemandClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandClaimStore() DemandClaimStore {
	return &MemoryDemandClaimStore{Items: map[string]*DemandClaim{}, Order: []string{}}
}

// CachedDemandClaimStore serves reads from a short-lived cache in front of another store.
type CachedDemandClaimStore struct {
	Inner  DemandClaimStore
	Cache  *cache.TTLCache[*DemandClaim]
	Hits   int
	Misses int
}

var _ DemandClaimStore = (*CachedDemandClaimStore)(nil)

func (c *CachedDemandClaimStore) Find(code string) (*DemandClaim, bool) {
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

func (c *CachedDemandClaimStore) Save(item *DemandClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandClaimStore) List() []*DemandClaim {
	return c.Inner.List()
}

func NewCachedDemandClaimStore(inner DemandClaimStore, ttl int, clockValue clock.Clock) DemandClaimStore {
	return &CachedDemandClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandClaimQuery selects demand claims. Empty fields match all.
type DemandClaimQuery struct {
	Region      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (d *DemandClaimQuery) Matches(item *DemandClaim) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.Capacity < d.MinCapacity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandClaimQuery) Apply(items []*DemandClaim) []*DemandClaim {
	matched := collections.Filter(items, func(candidate *DemandClaim) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandClaims(store DemandClaimStore, query *DemandClaimQuery) []*DemandClaim {
	return query.Apply(store.List())
}

// DemandClaimAdjuster is one step of the demand claim calculation.
type DemandClaimAdjuster interface {
	Describe() string
	Adjust(item *DemandClaim, value float64) float64
}

type RoundingDemandClaimAdjuster struct {
	Step float64
}

var _ DemandClaimAdjuster = (*RoundingDemandClaimAdjuster)(nil)

func (r *RoundingDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandClaimAdjuster) Adjust(item *DemandClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDemandClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandClaimAdjuster = (*FlaggedDemandClaimAdjuster)(nil)

func (f *FlaggedDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandClaimAdjuster) Adjust(item *DemandClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionDemandClaimAdjuster struct {
	Factors map[string]float64
}

var _ DemandClaimAdjuster = (*RegionDemandClaimAdjuster)(nil)

func (r *RegionDemandClaimAdjuster) Describe() string {
	return "by region"
}

func (r *RegionDemandClaimAdjuster) Adjust(item *DemandClaim, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentDemandClaimAdjuster struct {
	Percent float64
}

var _ DemandClaimAdjuster = (*PercentDemandClaimAdjuster)(nil)

func (p *PercentDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandClaimAdjuster) Adjust(item *DemandClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDemandClaimAdjuster struct {
	Minimum float64
}

var _ DemandClaimAdjuster = (*MinimumDemandClaimAdjuster)(nil)

func (m *MinimumDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandClaimAdjuster) Adjust(item *DemandClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDemandClaimAdjuster struct {
	Cap float64
}

var _ DemandClaimAdjuster = (*CapDemandClaimAdjuster)(nil)

func (c *CapDemandClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandClaimAdjuster) Adjust(item *DemandClaim, value float64) float64 {
	return min(value, c.Cap)
}

// DemandClaimEngine runs the demand claim steps in order and keeps a trace of each.
type DemandClaimEngine struct {
	Steps   []DemandClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandClaimEngine) Evaluate(item *DemandClaim) float64 {
	current := item.AdjustedValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DemandClaimEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandClaimEngine) EvaluateAll(items []*DemandClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandClaimEngine(flagsValue *flags.Registry) *DemandClaimEngine {
	return &DemandClaimEngine{
		Steps: []DemandClaimAdjuster{
			&RoundingDemandClaimAdjuster{Step: 0.5},
			&FlaggedDemandClaimAdjuster{Flags: flagsValue, Flag: "demand-claim-tiered", Percent: -9.7},
			&RegionDemandClaimAdjuster{Factors: map[string]float64{"north": 1.17, "online": 0.74, "west": 0.94}},
			&PercentDemandClaimAdjuster{Percent: -13.4},
			&MinimumDemandClaimAdjuster{Minimum: 40.5},
			&CapDemandClaimAdjuster{Cap: 34290.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 75642.2,
	}
}

// DemandClaimView how screens and exports show a demand claim.
type DemandClaimView struct {
	CodeText     string
	LabelText    string
	Region       string
	ShelfCode    string
	GraceDays    string
	CurrencyText string
	CapacityText string
	ExpiresAt    string
	Unit         string
	Notes        string
	Pinned       string
	StatusLabel  string
}

func ToDemandClaimView(item *DemandClaim) *DemandClaimView {
	return &DemandClaimView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		Region:       text.Truncate(item.Region, 80),
		ShelfCode:    item.ShelfCode,
		GraceDays:    strconv.Itoa(item.GraceDays),
		CurrencyText: text.Truncate(item.Currency, 40),
		CapacityText: strconv.Itoa(item.Capacity),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		Unit:         item.Unit,
		Notes:        item.Notes,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDemandClaimViews(items []*DemandClaim) []*DemandClaimView {
	views := []*DemandClaimView{}
	for _, item := range items {
		views = append(views, ToDemandClaimView(item))
	}
	return views
}

func SumDemandClaimView(view *DemandClaimView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedCapacity) + float64(parsedExpiresAt), nil
}

// DemandClaimWorkflow moves demand claims through their life cycle and keeps a journal of what it did.
type DemandClaimWorkflow struct {
	Store     DemandClaimStore
	Validator *DemandClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandClaimEngine
}

func (d *DemandClaimWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandClaimWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand claim %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (d *DemandClaimWorkflow) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand claim %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (d *DemandClaimWorkflow) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand claim %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandClaimWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandClaimWorkflow(store DemandClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandClaimWorkflow {
	return &DemandClaimWorkflow{
		Store:     store,
		Validator: DefaultDemandClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandClaimEngine(flagsValue),
	}
}

func MergeDemandClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDemandClaim runs the default retry policy against a probe that succeeds late.
func ProbeDemandClaim() int {
	policy := retry.DefaultPolicy("demand-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDemandClaimCode puts a demand claim code in its canonical DC- form.
func NormalizeDemandClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DC-") {
		return clean
	}
	return fmt.Sprintf("DC-%v", strings.ReplaceAll(clean, " ", "-"))
}
