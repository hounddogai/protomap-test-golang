package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotDraftStatus where a pickup slot draft is in its life cycle.
type PickupSlotDraftStatus string

const (
	PickupSlotDraftStatusDraft     PickupSlotDraftStatus = "draft"
	PickupSlotDraftStatusPending   PickupSlotDraftStatus = "pending"
	PickupSlotDraftStatusActive    PickupSlotDraftStatus = "active"
	PickupSlotDraftStatusSuspended PickupSlotDraftStatus = "suspended"
	PickupSlotDraftStatusClosed    PickupSlotDraftStatus = "closed"
)

// PickupSlotDraft is one pickup slot draft, with what the planners need to act on it.
type PickupSlotDraft struct {
	Code         string
	Title        string
	Checksum     string
	Visible      bool
	BatchSize    int
	BasketSize   int
	WindowDays   int
	ReorderPoint int
	TaxCode      string
	StartsAt     int
	Status       PickupSlotDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotDraft) IsTerminal() bool {
	switch p.Status {
	case PickupSlotDraftStatusClosed:
		return true
	}
	return false
}

func (p *PickupSlotDraft) CanMoveTo(next PickupSlotDraftStatus) bool {
	switch p.Status {
	case PickupSlotDraftStatusDraft:
		return next == PickupSlotDraftStatusActive
	case PickupSlotDraftStatusPending:
		switch next {
		case PickupSlotDraftStatusActive, PickupSlotDraftStatusClosed:
			return true
		}
		return false
	case PickupSlotDraftStatusActive:
		return next == PickupSlotDraftStatusClosed
	case PickupSlotDraftStatusSuspended:
		switch next {
		case PickupSlotDraftStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotDraft) MoveTo(next PickupSlotDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotDraft) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PickupSlotDraft) WeightedValue() float64 {
	return math.Round(float64(p.ReorderPoint)*float64(p.BasketSize)*100) / 100
}

func (p *PickupSlotDraft) Copy() *PickupSlotDraft {
	return &PickupSlotDraft{
		Code:         p.Code,
		Title:        p.Title,
		Checksum:     p.Checksum,
		Visible:      p.Visible,
		BatchSize:    p.BatchSize,
		BasketSize:   p.BasketSize,
		WindowDays:   p.WindowDays,
		ReorderPoint: p.ReorderPoint,
		TaxCode:      p.TaxCode,
		StartsAt:     p.StartsAt,
		Status:       p.Status,
	}
}

func (p *PickupSlotDraft) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPickupSlotDraft starts a pickup slot draft in status draft.
func NewPickupSlotDraft(code string, title string) *PickupSlotDraft {
	return &PickupSlotDraft{
		Code:         code,
		Title:        title,
		Checksum:     "",
		Visible:      false,
		BatchSize:    0,
		BasketSize:   0,
		WindowDays:   0,
		ReorderPoint: 0,
		TaxCode:      "",
		StartsAt:     0,
		Status:       PickupSlotDraftStatusDraft,
	}
}

// PickupSlotDraftRule is a rule a pickup slot draft must pass. Check returns its problems, or none.
type PickupSlotDraftRule interface {
	Check(item *PickupSlotDraft) []string
}

type PickupSlotDraftTitleLengthRule struct {
	MaxLength int
}

var _ PickupSlotDraftRule = (*PickupSlotDraftTitleLengthRule)(nil)

func (p *PickupSlotDraftTitleLengthRule) Check(item *PickupSlotDraft) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotDraftVisibleGuardRule struct {
	Limit int
}

var _ PickupSlotDraftRule = (*PickupSlotDraftVisibleGuardRule)(nil)

func (p *PickupSlotDraftVisibleGuardRule) Check(item *PickupSlotDraft) []string {
	if item.Visible && item.BatchSize > p.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while visible", item.BatchSize, p.Limit)}
	}
	return []string{}
}

type PickupSlotDraftTaxCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotDraftRule = (*PickupSlotDraftTaxCodeLengthRule)(nil)

func (p *PickupSlotDraftTaxCodeLengthRule) Check(item *PickupSlotDraft) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotDraftValidator runs every rule of a pickup slot draft.
type PickupSlotDraftValidator struct {
	Rules []PickupSlotDraftRule
}

func (p *PickupSlotDraftValidator) Validate(item *PickupSlotDraft) []string {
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

func (p *PickupSlotDraftValidator) RequireValid(item *PickupSlotDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotDraftValidator) ValidateAll(items []*PickupSlotDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotDraftValidator() *PickupSlotDraftValidator {
	return &PickupSlotDraftValidator{
		Rules: []PickupSlotDraftRule{
			&PickupSlotDraftTitleLengthRule{MaxLength: 3600},
			&PickupSlotDraftVisibleGuardRule{Limit: 1000},
			&PickupSlotDraftTaxCodeLengthRule{MaxLength: 255},
		},
	}
}

// PickupSlotDraftStore keeps pickup slot drafts by code.
type PickupSlotDraftStore interface {
	Find(code string) (*PickupSlotDraft, bool)
	Save(item *PickupSlotDraft)
	Remove(code string) bool
	List() []*PickupSlotDraft
}

// MemoryPickupSlotDraftStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotDraftStore struct {
	Items map[string]*PickupSlotDraft
	Order []string
}

var _ PickupSlotDraftStore = (*MemoryPickupSlotDraftStore)(nil)

func (m *MemoryPickupSlotDraftStore) Find(code string) (*PickupSlotDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotDraftStore) Save(item *PickupSlotDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotDraftStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotDraftStore) List() []*PickupSlotDraft {
	out := []*PickupSlotDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotDraftStore() PickupSlotDraftStore {
	return &MemoryPickupSlotDraftStore{Items: map[string]*PickupSlotDraft{}, Order: []string{}}
}

// CachedPickupSlotDraftStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotDraftStore struct {
	Inner  PickupSlotDraftStore
	Cache  *cache.TTLCache[*PickupSlotDraft]
	Hits   int
	Misses int
}

var _ PickupSlotDraftStore = (*CachedPickupSlotDraftStore)(nil)

func (c *CachedPickupSlotDraftStore) Find(code string) (*PickupSlotDraft, bool) {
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

func (c *CachedPickupSlotDraftStore) Save(item *PickupSlotDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotDraftStore) List() []*PickupSlotDraft {
	return c.Inner.List()
}

func NewCachedPickupSlotDraftStore(inner PickupSlotDraftStore, ttl int, clockValue clock.Clock) PickupSlotDraftStore {
	return &CachedPickupSlotDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotDraftQuery selects pickup slot drafts. Empty fields match all.
type PickupSlotDraftQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (p *PickupSlotDraftQuery) Matches(item *PickupSlotDraft) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.BasketSize < p.MinBasketSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotDraftQuery) Apply(items []*PickupSlotDraft) []*PickupSlotDraft {
	matched := collections.Filter(items, func(candidate *PickupSlotDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotDrafts(store PickupSlotDraftStore, query *PickupSlotDraftQuery) []*PickupSlotDraft {
	return query.Apply(store.List())
}

// PickupSlotDraftModifier is one step of the pickup slot draft calculation.
type PickupSlotDraftModifier interface {
	Describe() string
	Adjust(item *PickupSlotDraft, value float64) float64
}

type PickupSlotDraftWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotDraftModifier = (*PickupSlotDraftWindowDaysOffsetAdjuster)(nil)

func (p *PickupSlotDraftWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", p.Weight)
}

func (p *PickupSlotDraftWindowDaysOffsetAdjuster) Adjust(item *PickupSlotDraft, value float64) float64 {
	return value + float64(item.WindowDays)*p.Weight
}

type RoundingPickupSlotDraftAdjuster struct {
	Step float64
}

var _ PickupSlotDraftModifier = (*RoundingPickupSlotDraftAdjuster)(nil)

func (r *RoundingPickupSlotDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotDraftAdjuster) Adjust(item *PickupSlotDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPickupSlotDraftAdjuster struct {
	Cap float64
}

var _ PickupSlotDraftModifier = (*CapPickupSlotDraftAdjuster)(nil)

func (c *CapPickupSlotDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotDraftAdjuster) Adjust(item *PickupSlotDraft, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPickupSlotDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotDraftModifier = (*TieredPickupSlotDraftAdjuster)(nil)

func (tpsda *TieredPickupSlotDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsda.Bounds))
}

func (tpsda *TieredPickupSlotDraftAdjuster) Adjust(item *PickupSlotDraft, value float64) float64 {
	for index := range len(tpsda.Bounds) {
		if value <= tpsda.Bounds[index] && index < len(tpsda.Rates) {
			return value * tpsda.Rates[index]
		}
	}
	return value
}

// PickupSlotDraftEngine runs the pickup slot draft steps in order and keeps a trace of each.
type PickupSlotDraftEngine struct {
	Steps   []PickupSlotDraftModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotDraftEngine) Run(item *PickupSlotDraft) float64 {
	current := item.WeightedValue()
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

func (p *PickupSlotDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotDraftEngine) EvaluateAll(items []*PickupSlotDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPickupSlotDraftEngine() *PickupSlotDraftEngine {
	return &PickupSlotDraftEngine{
		Steps: []PickupSlotDraftModifier{
			&PickupSlotDraftWindowDaysOffsetAdjuster{Weight: 0.2},
			&RoundingPickupSlotDraftAdjuster{Step: 5.0},
			&CapPickupSlotDraftAdjuster{Cap: 49773.0},
			&TieredPickupSlotDraftAdjuster{
				Bounds: []float64{1521.0, 2533.0, 7273.0, 9773.0},
				Rates:  []float64{0.89, 1.15, 1.12, 0.86},
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 77820.7,
	}
}

// PickupSlotDraftView how screens and exports show a pickup slot draft.
type PickupSlotDraftView struct {
	Code         string
	TitleText    string
	Checksum     string
	Visible      string
	BatchSize    string
	BasketSize   string
	WindowDays   string
	ReorderPoint string
	TaxCodeText  string
	StartsAt     string
	StatusLabel  string
}

func ToPickupSlotDraftView(item *PickupSlotDraft) *PickupSlotDraftView {
	return &PickupSlotDraftView{
		Code:         item.Code,
		TitleText:    item.Title,
		Checksum:     item.Checksum,
		Visible:      fmt.Sprintf("%v", item.Visible),
		BatchSize:    strconv.Itoa(item.BatchSize),
		BasketSize:   strconv.Itoa(item.BasketSize),
		WindowDays:   strconv.Itoa(item.WindowDays),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		TaxCodeText:  item.TaxCode,
		StartsAt:     strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotDraftViews(items []*PickupSlotDraft) []*PickupSlotDraftView {
	views := []*PickupSlotDraftView{}
	for _, item := range items {
		views = append(views, ToPickupSlotDraftView(item))
	}
	return views
}

func SumPickupSlotDraftView(view *PickupSlotDraftView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedBasketSize) + float64(parsedWindowDays), nil
}

// PickupSlotDraftManager moves pickup slot drafts through their life cycle and keeps a journal of what it
// did.
type PickupSlotDraftManager struct {
	Store     PickupSlotDraftStore
	Validator *PickupSlotDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotDraftEngine
}

func (p *PickupSlotDraftManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotDraftManager) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot draft %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotDraftStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PickupSlotDraftManager) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot draft %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotDraftStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PickupSlotDraftManager) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot draft %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotDraftManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewPickupSlotDraftManager(store PickupSlotDraftStore, clockValue clock.Clock) *PickupSlotDraftManager {
	return &PickupSlotDraftManager{
		Store:     store,
		Validator: DefaultPickupSlotDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotDraftEngine(),
	}
}

// NormalizePickupSlotDraftCode puts a pickup slot draft code in its canonical PSD- form.
func NormalizePickupSlotDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSD-") {
		return clean
	}
	return fmt.Sprintf("PSD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePickupSlotDraft runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotDraft() int {
	policy := retry.DefaultPolicy("pickup-slot-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
