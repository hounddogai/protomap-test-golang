package manifest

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

// DefaultCatalogFeedMilestoneStatus where a default catalog feed milestone is in its life cycle.
type DefaultCatalogFeedMilestoneStatus string

const (
	DefaultCatalogFeedMilestoneStatusIdle     DefaultCatalogFeedMilestoneStatus = "idle"
	DefaultCatalogFeedMilestoneStatusWarming  DefaultCatalogFeedMilestoneStatus = "warming"
	DefaultCatalogFeedMilestoneStatusReady    DefaultCatalogFeedMilestoneStatus = "ready"
	DefaultCatalogFeedMilestoneStatusDraining DefaultCatalogFeedMilestoneStatus = "draining"
	DefaultCatalogFeedMilestoneStatusStopped  DefaultCatalogFeedMilestoneStatus = "stopped"
)

// DefaultCatalogFeedMilestone is one default catalog feed milestone, with what the planners need to act on
// it.
type DefaultCatalogFeedMilestone struct {
	Code      string
	Label     string
	Ratio     float64
	Source    string
	Version   int
	Region    string
	UpdatedAt int
	Attempts  int
	Status    DefaultCatalogFeedMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCatalogFeedMilestone) IsTerminal() bool {
	switch d.Status {
	case DefaultCatalogFeedMilestoneStatusStopped:
		return true
	}
	return false
}

func (d *DefaultCatalogFeedMilestone) CanMoveTo(next DefaultCatalogFeedMilestoneStatus) bool {
	switch d.Status {
	case DefaultCatalogFeedMilestoneStatusIdle:
		return next == DefaultCatalogFeedMilestoneStatusStopped
	case DefaultCatalogFeedMilestoneStatusWarming:
		return next == DefaultCatalogFeedMilestoneStatusReady || next == DefaultCatalogFeedMilestoneStatusStopped
	case DefaultCatalogFeedMilestoneStatusReady:
		return next == DefaultCatalogFeedMilestoneStatusDraining
	case DefaultCatalogFeedMilestoneStatusDraining:
		return next == DefaultCatalogFeedMilestoneStatusStopped
	}
	return false
}

func (d *DefaultCatalogFeedMilestone) MoveTo(next DefaultCatalogFeedMilestoneStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default catalog feed milestone %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	d.Version += 1
	return nil
}

func (d *DefaultCatalogFeedMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DefaultCatalogFeedMilestone) ProjectedTotal() float64 {
	return math.Round(float64(d.Attempts)*float64(d.Version)*100) / 100
}

func (d *DefaultCatalogFeedMilestone) Copy() *DefaultCatalogFeedMilestone {
	return &DefaultCatalogFeedMilestone{
		Code:      d.Code,
		Label:     d.Label,
		Ratio:     d.Ratio,
		Source:    d.Source,
		Version:   d.Version,
		Region:    d.Region,
		UpdatedAt: d.UpdatedAt,
		Attempts:  d.Attempts,
		Status:    d.Status,
	}
}

func (d *DefaultCatalogFeedMilestone) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDefaultCatalogFeedMilestone starts a default catalog feed milestone in status idle.
func NewDefaultCatalogFeedMilestone(code string, label string) *DefaultCatalogFeedMilestone {
	return &DefaultCatalogFeedMilestone{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		Source:    "",
		Version:   0,
		Region:    "",
		UpdatedAt: 0,
		Attempts:  0,
		Status:    DefaultCatalogFeedMilestoneStatusIdle,
	}
}

// DefaultCatalogFeedMilestoneRule is a rule a default catalog feed milestone must pass. Check returns its
// problems, or none.
type DefaultCatalogFeedMilestoneRule interface {
	Check(item *DefaultCatalogFeedMilestone) []string
}

type DefaultCatalogFeedMilestoneRequiredRegionRule struct {
	Message string
}

var _ DefaultCatalogFeedMilestoneRule = (*DefaultCatalogFeedMilestoneRequiredRegionRule)(nil)

func (d *DefaultCatalogFeedMilestoneRequiredRegionRule) Check(item *DefaultCatalogFeedMilestone) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCatalogFeedMilestoneRequiredCodeRule struct {
	Message string
}

var _ DefaultCatalogFeedMilestoneRule = (*DefaultCatalogFeedMilestoneRequiredCodeRule)(nil)

func (d *DefaultCatalogFeedMilestoneRequiredCodeRule) Check(item *DefaultCatalogFeedMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultCatalogFeedMilestoneCodePrefixRule struct {
	Prefix string
}

var _ DefaultCatalogFeedMilestoneRule = (*DefaultCatalogFeedMilestoneCodePrefixRule)(nil)

func (d *DefaultCatalogFeedMilestoneCodePrefixRule) Check(item *DefaultCatalogFeedMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultCatalogFeedMilestoneValidator runs every rule of a default catalog feed milestone.
type DefaultCatalogFeedMilestoneValidator struct {
	Rules []DefaultCatalogFeedMilestoneRule
}

func (d *DefaultCatalogFeedMilestoneValidator) Validate(item *DefaultCatalogFeedMilestone) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultCatalogFeedMilestoneValidator) RequireValid(item *DefaultCatalogFeedMilestone) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCatalogFeedMilestoneValidator) ValidateAll(items []*DefaultCatalogFeedMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCatalogFeedMilestoneValidator() *DefaultCatalogFeedMilestoneValidator {
	return &DefaultCatalogFeedMilestoneValidator{
		Rules: []DefaultCatalogFeedMilestoneRule{
			&DefaultCatalogFeedMilestoneRequiredRegionRule{
				Message: "default catalog feed milestone needs a value",
			},
			&DefaultCatalogFeedMilestoneRequiredCodeRule{
				Message: "default catalog feed milestone needs an entry",
			},
			&DefaultCatalogFeedMilestoneCodePrefixRule{Prefix: "X"},
		},
	}
}

// DefaultCatalogFeedMilestoneStore keeps default catalog feed milestones by code.
type DefaultCatalogFeedMilestoneStore interface {
	Find(code string) (*DefaultCatalogFeedMilestone, bool)
	Save(item *DefaultCatalogFeedMilestone)
	Remove(code string) bool
	List() []*DefaultCatalogFeedMilestone
}

// MemoryDefaultCatalogFeedMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCatalogFeedMilestoneStore struct {
	Items map[string]*DefaultCatalogFeedMilestone
	Order []string
}

var _ DefaultCatalogFeedMilestoneStore = (*MemoryDefaultCatalogFeedMilestoneStore)(nil)

func (m *MemoryDefaultCatalogFeedMilestoneStore) Find(code string) (*DefaultCatalogFeedMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCatalogFeedMilestoneStore) Save(item *DefaultCatalogFeedMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCatalogFeedMilestoneStore) Remove(code string) bool {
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

func (m *MemoryDefaultCatalogFeedMilestoneStore) List() []*DefaultCatalogFeedMilestone {
	out := []*DefaultCatalogFeedMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCatalogFeedMilestoneStore() DefaultCatalogFeedMilestoneStore {
	return &MemoryDefaultCatalogFeedMilestoneStore{
		Items: map[string]*DefaultCatalogFeedMilestone{},
		Order: []string{},
	}
}

// CachedDefaultCatalogFeedMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCatalogFeedMilestoneStore struct {
	Inner  DefaultCatalogFeedMilestoneStore
	Cache  *cache.TTLCache[*DefaultCatalogFeedMilestone]
	Hits   int
	Misses int
}

var _ DefaultCatalogFeedMilestoneStore = (*CachedDefaultCatalogFeedMilestoneStore)(nil)

func (c *CachedDefaultCatalogFeedMilestoneStore) Find(code string) (*DefaultCatalogFeedMilestone, bool) {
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

func (c *CachedDefaultCatalogFeedMilestoneStore) Save(item *DefaultCatalogFeedMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCatalogFeedMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCatalogFeedMilestoneStore) List() []*DefaultCatalogFeedMilestone {
	return c.Inner.List()
}

func NewCachedDefaultCatalogFeedMilestoneStore(inner DefaultCatalogFeedMilestoneStore, ttl int, clockValue clock.Clock) DefaultCatalogFeedMilestoneStore {
	return &CachedDefaultCatalogFeedMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCatalogFeedMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCatalogFeedMilestoneQuery selects default catalog feed milestones. Empty fields match all.
type DefaultCatalogFeedMilestoneQuery struct {
	Source      string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (d *DefaultCatalogFeedMilestoneQuery) Matches(item *DefaultCatalogFeedMilestone) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.Attempts < d.MinAttempts {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCatalogFeedMilestoneQuery) Apply(items []*DefaultCatalogFeedMilestone) []*DefaultCatalogFeedMilestone {
	matched := collections.Filter(items, func(candidate *DefaultCatalogFeedMilestone) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCatalogFeedMilestones(store DefaultCatalogFeedMilestoneStore, query *DefaultCatalogFeedMilestoneQuery) []*DefaultCatalogFeedMilestone {
	return query.Apply(store.List())
}

// DefaultCatalogFeedMilestoneFactor is one step of the default catalog feed milestone calculation.
type DefaultCatalogFeedMilestoneFactor interface {
	Describe() string
	Adjust(item *DefaultCatalogFeedMilestone, value float64) float64
}

type RoundingDefaultCatalogFeedMilestoneAdjuster struct {
	Step float64
}

var _ DefaultCatalogFeedMilestoneFactor = (*RoundingDefaultCatalogFeedMilestoneAdjuster)(nil)

func (r *RoundingDefaultCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultCatalogFeedMilestoneAdjuster) Adjust(item *DefaultCatalogFeedMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DefaultCatalogFeedMilestoneVersionOffsetAdjuster struct {
	Weight float64
}

var _ DefaultCatalogFeedMilestoneFactor = (*DefaultCatalogFeedMilestoneVersionOffsetAdjuster)(nil)

func (d *DefaultCatalogFeedMilestoneVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", d.Weight)
}

func (d *DefaultCatalogFeedMilestoneVersionOffsetAdjuster) Adjust(item *DefaultCatalogFeedMilestone, value float64) float64 {
	return value + float64(item.Version)*d.Weight
}

type FlaggedDefaultCatalogFeedMilestoneAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultCatalogFeedMilestoneFactor = (*FlaggedDefaultCatalogFeedMilestoneAdjuster)(nil)

func (f *FlaggedDefaultCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultCatalogFeedMilestoneAdjuster) Adjust(item *DefaultCatalogFeedMilestone, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDefaultCatalogFeedMilestoneAdjuster struct {
	Minimum float64
}

var _ DefaultCatalogFeedMilestoneFactor = (*MinimumDefaultCatalogFeedMilestoneAdjuster)(nil)

func (m *MinimumDefaultCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultCatalogFeedMilestoneAdjuster) Adjust(item *DefaultCatalogFeedMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDefaultCatalogFeedMilestoneAdjuster struct {
	Cap float64
}

var _ DefaultCatalogFeedMilestoneFactor = (*CapDefaultCatalogFeedMilestoneAdjuster)(nil)

func (c *CapDefaultCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultCatalogFeedMilestoneAdjuster) Adjust(item *DefaultCatalogFeedMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type TieredDefaultCatalogFeedMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultCatalogFeedMilestoneFactor = (*TieredDefaultCatalogFeedMilestoneAdjuster)(nil)

func (tdcfma *TieredDefaultCatalogFeedMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdcfma.Bounds))
}

func (tdcfma *TieredDefaultCatalogFeedMilestoneAdjuster) Adjust(item *DefaultCatalogFeedMilestone, value float64) float64 {
	for index := range len(tdcfma.Bounds) {
		if value <= tdcfma.Bounds[index] && index < len(tdcfma.Rates) {
			return value * tdcfma.Rates[index]
		}
	}
	return value
}

// DefaultCatalogFeedMilestoneEngine runs the default catalog feed milestone steps in order and keeps a trace
// of each.
type DefaultCatalogFeedMilestoneEngine struct {
	Steps   []DefaultCatalogFeedMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultCatalogFeedMilestoneEngine) Compute(item *DefaultCatalogFeedMilestone) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultCatalogFeedMilestoneEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultCatalogFeedMilestoneEngine) EvaluateAll(items []*DefaultCatalogFeedMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultCatalogFeedMilestoneEngine(flagsValue *flags.Registry) *DefaultCatalogFeedMilestoneEngine {
	return &DefaultCatalogFeedMilestoneEngine{
		Steps: []DefaultCatalogFeedMilestoneFactor{
			&RoundingDefaultCatalogFeedMilestoneAdjuster{Step: 1.0},
			&DefaultCatalogFeedMilestoneVersionOffsetAdjuster{Weight: 0.37},
			&FlaggedDefaultCatalogFeedMilestoneAdjuster{
				Flags:   flagsValue,
				Flag:    "default-catalog-feed-milestone-legacy",
				Percent: 6.4,
			},
			&MinimumDefaultCatalogFeedMilestoneAdjuster{Minimum: 32.2},
			&CapDefaultCatalogFeedMilestoneAdjuster{Cap: 31387.0},
			&TieredDefaultCatalogFeedMilestoneAdjuster{
				Bounds: []float64{2297.0, 2791.0},
				Rates:  []float64{0.88, 1.01},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 98004.6,
	}
}

// DefaultCatalogFeedMilestoneView how screens and exports show a default catalog feed milestone.
type DefaultCatalogFeedMilestoneView struct {
	Code          string
	LabelText     string
	Ratio         string
	Source        string
	Version       string
	Region        string
	UpdatedAtText string
	Attempts      string
	StatusLabel   string
}

func ToDefaultCatalogFeedMilestoneView(item *DefaultCatalogFeedMilestone) *DefaultCatalogFeedMilestoneView {
	return &DefaultCatalogFeedMilestoneView{
		Code:          item.Code,
		LabelText:     item.Label,
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Source:        item.Source,
		Version:       strconv.Itoa(item.Version),
		Region:        item.Region,
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Attempts:      strconv.Itoa(item.Attempts),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultCatalogFeedMilestoneViews(items []*DefaultCatalogFeedMilestone) []*DefaultCatalogFeedMilestoneView {
	views := []*DefaultCatalogFeedMilestoneView{}
	for _, item := range items {
		views = append(views, ToDefaultCatalogFeedMilestoneView(item))
	}
	return views
}

func SumDefaultCatalogFeedMilestoneView(view *DefaultCatalogFeedMilestoneView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedRatio + float64(parsedVersion) + float64(parsedUpdatedAt), nil
}

// DefaultCatalogFeedMilestoneManager moves default catalog feed milestones through their life cycle and keeps
// a journal of what it did.
type DefaultCatalogFeedMilestoneManager struct {
	Store     DefaultCatalogFeedMilestoneStore
	Validator *DefaultCatalogFeedMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultCatalogFeedMilestoneEngine
}

func (d *DefaultCatalogFeedMilestoneManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultCatalogFeedMilestoneManager) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default catalog feed milestone %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultCatalogFeedMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DefaultCatalogFeedMilestoneManager) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default catalog feed milestone %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultCatalogFeedMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DefaultCatalogFeedMilestoneManager) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default catalog feed milestone %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultCatalogFeedMilestoneManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewDefaultCatalogFeedMilestoneManager(store DefaultCatalogFeedMilestoneStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultCatalogFeedMilestoneManager {
	return &DefaultCatalogFeedMilestoneManager{
		Store:     store,
		Validator: DefaultDefaultCatalogFeedMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultCatalogFeedMilestoneEngine(flagsValue),
	}
}

// DefaultCatalogFeedMilestoneBudgetFit counts how many amounts fit in a budget of 96554.0, in order.
func DefaultCatalogFeedMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 96554.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeDefaultCatalogFeedMilestoneCode puts a default catalog feed milestone code in its canonical DCFM-
// form.
func NormalizeDefaultCatalogFeedMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DCFM-") {
		return clean
	}
	return fmt.Sprintf("DCFM-%v", strings.ReplaceAll(clean, " ", "-"))
}
