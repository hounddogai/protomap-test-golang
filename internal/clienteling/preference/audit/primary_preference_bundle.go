package audit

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryPreferenceBundleStatus where a primary preference bundle is in its life cycle.
type PrimaryPreferenceBundleStatus string

const (
	PrimaryPreferenceBundleStatusRequested PrimaryPreferenceBundleStatus = "requested"
	PrimaryPreferenceBundleStatusGranted   PrimaryPreferenceBundleStatus = "granted"
	PrimaryPreferenceBundleStatusRevoked   PrimaryPreferenceBundleStatus = "revoked"
	PrimaryPreferenceBundleStatusExpired   PrimaryPreferenceBundleStatus = "expired"
)

// PrimaryPreferenceBundle is the record of a primary preference bundle and its current status.
type PrimaryPreferenceBundle struct {
	Code         string
	Name         string
	Timezone     string
	Title        string
	ContactEmail string
	OwnerID      string
	Version      int
	Channel      string
	Summary      string
	CreatedAt    int
	Status       PrimaryPreferenceBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPreferenceBundle) IsTerminal() bool {
	switch p.Status {
	case PrimaryPreferenceBundleStatusExpired:
		return true
	}
	return false
}

func (p *PrimaryPreferenceBundle) CanMoveTo(next PrimaryPreferenceBundleStatus) bool {
	switch p.Status {
	case PrimaryPreferenceBundleStatusRequested:
		return next == PrimaryPreferenceBundleStatusGranted
	case PrimaryPreferenceBundleStatusGranted:
		return next == PrimaryPreferenceBundleStatusExpired
	case PrimaryPreferenceBundleStatusRevoked:
		return next == PrimaryPreferenceBundleStatusExpired
	}
	return false
}

func (p *PrimaryPreferenceBundle) MoveTo(next PrimaryPreferenceBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary preference bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	p.Version += 1
	return nil
}

func (p *PrimaryPreferenceBundle) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryPreferenceBundle) NetValue() float64 {
	return math.Round(float64(p.Version)*float64(p.CreatedAt)*100) / 100
}

func (p *PrimaryPreferenceBundle) Copy() *PrimaryPreferenceBundle {
	return &PrimaryPreferenceBundle{
		Code:         p.Code,
		Name:         p.Name,
		Timezone:     p.Timezone,
		Title:        p.Title,
		ContactEmail: p.ContactEmail,
		OwnerID:      p.OwnerID,
		Version:      p.Version,
		Channel:      p.Channel,
		Summary:      p.Summary,
		CreatedAt:    p.CreatedAt,
		Status:       p.Status,
	}
}

func (p *PrimaryPreferenceBundle) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPrimaryPreferenceBundle starts a primary preference bundle in status requested.
func NewPrimaryPreferenceBundle(code string, name string) *PrimaryPreferenceBundle {
	return &PrimaryPreferenceBundle{
		Code:         code,
		Name:         name,
		Timezone:     "",
		Title:        "",
		ContactEmail: "",
		OwnerID:      "",
		Version:      0,
		Channel:      "",
		Summary:      "",
		CreatedAt:    0,
		Status:       PrimaryPreferenceBundleStatusRequested,
	}
}

// PrimaryPreferenceBundleRule is a rule a primary preference bundle must pass. Check returns its problems, or
// none.
type PrimaryPreferenceBundleRule interface {
	Check(item *PrimaryPreferenceBundle) []string
}

type PrimaryPreferenceBundleCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryPreferenceBundleRule = (*PrimaryPreferenceBundleCodeLengthRule)(nil)

func (p *PrimaryPreferenceBundleCodeLengthRule) Check(item *PrimaryPreferenceBundle) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPreferenceBundleNameLengthRule struct {
	MaxLength int
}

var _ PrimaryPreferenceBundleRule = (*PrimaryPreferenceBundleNameLengthRule)(nil)

func (p *PrimaryPreferenceBundleNameLengthRule) Check(item *PrimaryPreferenceBundle) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPreferenceBundleVersionRangeRule struct {
	Min int
	Max int
}

var _ PrimaryPreferenceBundleRule = (*PrimaryPreferenceBundleVersionRangeRule)(nil)

func (p *PrimaryPreferenceBundleVersionRangeRule) Check(item *PrimaryPreferenceBundle) []string {
	value := item.Version
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryPreferenceBundleRequiredTitleRule struct {
	Message string
}

var _ PrimaryPreferenceBundleRule = (*PrimaryPreferenceBundleRequiredTitleRule)(nil)

func (p *PrimaryPreferenceBundleRequiredTitleRule) Check(item *PrimaryPreferenceBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPreferenceBundleRequiredTimezoneRule struct {
	Message string
}

var _ PrimaryPreferenceBundleRule = (*PrimaryPreferenceBundleRequiredTimezoneRule)(nil)

func (p *PrimaryPreferenceBundleRequiredTimezoneRule) Check(item *PrimaryPreferenceBundle) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPreferenceBundleAllowedCodeRule struct {
	Allowed []string
}

var _ PrimaryPreferenceBundleRule = (*PrimaryPreferenceBundleAllowedCodeRule)(nil)

func (p *PrimaryPreferenceBundleAllowedCodeRule) Check(item *PrimaryPreferenceBundle) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

// PrimaryPreferenceBundleValidator runs every rule of a primary preference bundle.
type PrimaryPreferenceBundleValidator struct {
	Rules []PrimaryPreferenceBundleRule
}

func (p *PrimaryPreferenceBundleValidator) Validate(item *PrimaryPreferenceBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryPreferenceBundleValidator) RequireValid(item *PrimaryPreferenceBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPreferenceBundleValidator) ValidateAll(items []*PrimaryPreferenceBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPreferenceBundleValidator() *PrimaryPreferenceBundleValidator {
	return &PrimaryPreferenceBundleValidator{
		Rules: []PrimaryPreferenceBundleRule{
			&PrimaryPreferenceBundleCodeLengthRule{MaxLength: 32},
			&PrimaryPreferenceBundleNameLengthRule{MaxLength: 1000},
			&PrimaryPreferenceBundleVersionRangeRule{Min: 120, Max: 1000},
			&PrimaryPreferenceBundleRequiredTitleRule{Message: "primary preference bundle needs an entry"},
			&PrimaryPreferenceBundleRequiredTimezoneRule{Message: "primary preference bundle needs this field"},
			&PrimaryPreferenceBundleAllowedCodeRule{Allowed: []string{"capped", "manual"}},
		},
	}
}

// PrimaryPreferenceBundleStore keeps primary preference bundles by code.
type PrimaryPreferenceBundleStore interface {
	Find(code string) (*PrimaryPreferenceBundle, bool)
	Save(item *PrimaryPreferenceBundle)
	Remove(code string) bool
	List() []*PrimaryPreferenceBundle
}

// MemoryPrimaryPreferenceBundleStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPreferenceBundleStore struct {
	Items map[string]*PrimaryPreferenceBundle
	Order []string
}

var _ PrimaryPreferenceBundleStore = (*MemoryPrimaryPreferenceBundleStore)(nil)

func (m *MemoryPrimaryPreferenceBundleStore) Find(code string) (*PrimaryPreferenceBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPreferenceBundleStore) Save(item *PrimaryPreferenceBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPreferenceBundleStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPreferenceBundleStore) List() []*PrimaryPreferenceBundle {
	out := []*PrimaryPreferenceBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPreferenceBundleStore() PrimaryPreferenceBundleStore {
	return &MemoryPrimaryPreferenceBundleStore{Items: map[string]*PrimaryPreferenceBundle{}, Order: []string{}}
}

// CachedPrimaryPreferenceBundleStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPreferenceBundleStore struct {
	Inner  PrimaryPreferenceBundleStore
	Cache  *cache.TTLCache[*PrimaryPreferenceBundle]
	Hits   int
	Misses int
}

var _ PrimaryPreferenceBundleStore = (*CachedPrimaryPreferenceBundleStore)(nil)

func (c *CachedPrimaryPreferenceBundleStore) Find(code string) (*PrimaryPreferenceBundle, bool) {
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

func (c *CachedPrimaryPreferenceBundleStore) Save(item *PrimaryPreferenceBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPreferenceBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPreferenceBundleStore) List() []*PrimaryPreferenceBundle {
	return c.Inner.List()
}

func NewCachedPrimaryPreferenceBundleStore(inner PrimaryPreferenceBundleStore, ttl int, clockValue clock.Clock) PrimaryPreferenceBundleStore {
	return &CachedPrimaryPreferenceBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPreferenceBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPreferenceBundleQuery selects primary preference bundles. Empty fields match all.
type PrimaryPreferenceBundleQuery struct {
	Channel      string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (p *PrimaryPreferenceBundleQuery) Matches(item *PrimaryPreferenceBundle) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.CreatedAt < p.MinCreatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPreferenceBundleQuery) Apply(items []*PrimaryPreferenceBundle) []*PrimaryPreferenceBundle {
	matched := collections.Filter(items, func(candidate *PrimaryPreferenceBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPreferenceBundles(store PrimaryPreferenceBundleStore, query *PrimaryPreferenceBundleQuery) []*PrimaryPreferenceBundle {
	return query.Apply(store.List())
}

// PrimaryPreferenceBundleFactor is one step of the primary preference bundle calculation.
type PrimaryPreferenceBundleFactor interface {
	Describe() string
	Adjust(item *PrimaryPreferenceBundle, value float64) float64
}

type FlaggedPrimaryPreferenceBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryPreferenceBundleFactor = (*FlaggedPrimaryPreferenceBundleAdjuster)(nil)

func (f *FlaggedPrimaryPreferenceBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryPreferenceBundleAdjuster) Adjust(item *PrimaryPreferenceBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPrimaryPreferenceBundleAdjuster struct {
	Percent float64
}

var _ PrimaryPreferenceBundleFactor = (*PercentPrimaryPreferenceBundleAdjuster)(nil)

func (p *PercentPrimaryPreferenceBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryPreferenceBundleAdjuster) Adjust(item *PrimaryPreferenceBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPrimaryPreferenceBundleAdjuster struct {
	Minimum float64
}

var _ PrimaryPreferenceBundleFactor = (*MinimumPrimaryPreferenceBundleAdjuster)(nil)

func (m *MinimumPrimaryPreferenceBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryPreferenceBundleAdjuster) Adjust(item *PrimaryPreferenceBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPrimaryPreferenceBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryPreferenceBundleFactor = (*TieredPrimaryPreferenceBundleAdjuster)(nil)

func (tppba *TieredPrimaryPreferenceBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppba.Bounds))
}

func (tppba *TieredPrimaryPreferenceBundleAdjuster) Adjust(item *PrimaryPreferenceBundle, value float64) float64 {
	for index := range len(tppba.Bounds) {
		if value <= tppba.Bounds[index] && index < len(tppba.Rates) {
			return value * tppba.Rates[index]
		}
	}
	return value
}

// PrimaryPreferenceBundleEngine runs the primary preference bundle steps in order and keeps a trace of each.
type PrimaryPreferenceBundleEngine struct {
	Steps   []PrimaryPreferenceBundleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPreferenceBundleEngine) Run(item *PrimaryPreferenceBundle) float64 {
	current := item.NetValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PrimaryPreferenceBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPreferenceBundleEngine) EvaluateAll(items []*PrimaryPreferenceBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPrimaryPreferenceBundleEngine(flagsValue *flags.Registry) *PrimaryPreferenceBundleEngine {
	return &PrimaryPreferenceBundleEngine{
		Steps: []PrimaryPreferenceBundleFactor{
			&FlaggedPrimaryPreferenceBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-preference-bundle-pending",
				Percent: 10.0,
			},
			&PercentPrimaryPreferenceBundleAdjuster{Percent: 1.6},
			&MinimumPrimaryPreferenceBundleAdjuster{Minimum: 38.4},
			&TieredPrimaryPreferenceBundleAdjuster{
				Bounds: []float64{738.0, 3821.0, 8895.0, 9316.0},
				Rates:  []float64{1.04, 0.83, 1.05, 1.02},
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 25931.7,
	}
}

// PrimaryPreferenceBundleView how screens and exports show a primary preference bundle.
type PrimaryPreferenceBundleView struct {
	CodeText     string
	NameText     string
	Timezone     string
	Title        string
	ContactEmail string
	OwnerIDText  string
	VersionText  string
	ChannelText  string
	Summary      string
	CreatedAt    string
	StatusLabel  string
}

func ToPrimaryPreferenceBundleView(item *PrimaryPreferenceBundle) *PrimaryPreferenceBundleView {
	return &PrimaryPreferenceBundleView{
		CodeText:     item.Code,
		NameText:     text.Truncate(item.Name, 80),
		Timezone:     item.Timezone,
		Title:        item.Title,
		ContactEmail: item.ContactEmail,
		OwnerIDText:  item.OwnerID,
		VersionText:  strconv.Itoa(item.Version),
		ChannelText:  item.Channel,
		Summary:      item.Summary,
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryPreferenceBundleViews(items []*PrimaryPreferenceBundle) []*PrimaryPreferenceBundleView {
	views := []*PrimaryPreferenceBundleView{}
	for _, item := range items {
		views = append(views, ToPrimaryPreferenceBundleView(item))
	}
	return views
}

func SumPrimaryPreferenceBundleView(view *PrimaryPreferenceBundleView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedVersion) + float64(parsedCreatedAt), nil
}

// PrimaryPreferenceBundleWorkflow moves primary preference bundles through their life cycle and keeps a
// journal of what it did.
type PrimaryPreferenceBundleWorkflow struct {
	Store     PrimaryPreferenceBundleStore
	Validator *PrimaryPreferenceBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryPreferenceBundleEngine
}

func (p *PrimaryPreferenceBundleWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryPreferenceBundleWorkflow) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary preference bundle %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryPreferenceBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PrimaryPreferenceBundleWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary preference bundle %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryPreferenceBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PrimaryPreferenceBundleWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary preference bundle %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryPreferenceBundleWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPrimaryPreferenceBundleWorkflow(store PrimaryPreferenceBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryPreferenceBundleWorkflow {
	return &PrimaryPreferenceBundleWorkflow{
		Store:     store,
		Validator: DefaultPrimaryPreferenceBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryPreferenceBundleEngine(flagsValue),
	}
}

func PrimaryPreferenceBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbePrimaryPreferenceBundle runs the default retry policy against a probe that succeeds late.
func ProbePrimaryPreferenceBundle() int {
	policy := retry.DefaultPolicy("primary-preference-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
