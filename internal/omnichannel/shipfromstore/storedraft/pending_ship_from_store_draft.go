// Package storedraft holds the pending ship from store draft records of omnichannel's ship from store work,
// and the rules, stores, and calculations around them.
package storedraft

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingShipFromStoreDraftStatus where a pending ship from store draft is in its life cycle.
type PendingShipFromStoreDraftStatus string

const (
	PendingShipFromStoreDraftStatusDraft     PendingShipFromStoreDraftStatus = "draft"
	PendingShipFromStoreDraftStatusPending   PendingShipFromStoreDraftStatus = "pending"
	PendingShipFromStoreDraftStatusActive    PendingShipFromStoreDraftStatus = "active"
	PendingShipFromStoreDraftStatusSuspended PendingShipFromStoreDraftStatus = "suspended"
	PendingShipFromStoreDraftStatusClosed    PendingShipFromStoreDraftStatus = "closed"
)

// PendingShipFromStoreDraft is one pending ship from store draft, with what the planners need to act on it.
type PendingShipFromStoreDraft struct {
	Code      string
	Title     string
	Currency  string
	GraceDays int
	Channel   string
	Source    string
	Reviewer  string
	TaxCode   string
	Checksum  string
	Threshold float64
	Timezone  string
	Status    PendingShipFromStoreDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingShipFromStoreDraft) IsTerminal() bool {
	switch p.Status {
	case PendingShipFromStoreDraftStatusClosed:
		return true
	}
	return false
}

func (p *PendingShipFromStoreDraft) CanMoveTo(next PendingShipFromStoreDraftStatus) bool {
	switch p.Status {
	case PendingShipFromStoreDraftStatusDraft:
		switch next {
		case PendingShipFromStoreDraftStatusClosed:
			return true
		}
		return false
	case PendingShipFromStoreDraftStatusPending:
		return next == PendingShipFromStoreDraftStatusSuspended || next == PendingShipFromStoreDraftStatusClosed
	case PendingShipFromStoreDraftStatusActive:
		switch next {
		case PendingShipFromStoreDraftStatusClosed:
			return true
		}
		return false
	case PendingShipFromStoreDraftStatusSuspended:
		return next == PendingShipFromStoreDraftStatusClosed
	}
	return false
}

func (p *PendingShipFromStoreDraft) MoveTo(next PendingShipFromStoreDraftStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending ship from store draft %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingShipFromStoreDraft) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PendingShipFromStoreDraft) AdjustedVolume() float64 {
	return math.Round((p.Threshold-float64(p.GraceDays))*100) / 100
}

func (p *PendingShipFromStoreDraft) Copy() *PendingShipFromStoreDraft {
	return &PendingShipFromStoreDraft{
		Code:      p.Code,
		Title:     p.Title,
		Currency:  p.Currency,
		GraceDays: p.GraceDays,
		Channel:   p.Channel,
		Source:    p.Source,
		Reviewer:  p.Reviewer,
		TaxCode:   p.TaxCode,
		Checksum:  p.Checksum,
		Threshold: p.Threshold,
		Timezone:  p.Timezone,
		Status:    p.Status,
	}
}

func (p *PendingShipFromStoreDraft) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPendingShipFromStoreDraft starts a pending ship from store draft in status draft.
func NewPendingShipFromStoreDraft(code string, title string) *PendingShipFromStoreDraft {
	return &PendingShipFromStoreDraft{
		Code:      code,
		Title:     title,
		Currency:  "",
		GraceDays: 0,
		Channel:   "",
		Source:    "",
		Reviewer:  "",
		TaxCode:   "",
		Checksum:  "",
		Threshold: 0.0,
		Timezone:  "",
		Status:    PendingShipFromStoreDraftStatusDraft,
	}
}

// PendingShipFromStoreDraftRule is a rule a pending ship from store draft must pass. Check returns its
// problems, or none.
type PendingShipFromStoreDraftRule interface {
	Check(item *PendingShipFromStoreDraft) []string
}

type PendingShipFromStoreDraftTitleLengthRule struct {
	MaxLength int
}

var _ PendingShipFromStoreDraftRule = (*PendingShipFromStoreDraftTitleLengthRule)(nil)

func (p *PendingShipFromStoreDraftTitleLengthRule) Check(item *PendingShipFromStoreDraft) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingShipFromStoreDraftRequiredCurrencyRule struct {
	Message string
}

var _ PendingShipFromStoreDraftRule = (*PendingShipFromStoreDraftRequiredCurrencyRule)(nil)

func (p *PendingShipFromStoreDraftRequiredCurrencyRule) Check(item *PendingShipFromStoreDraft) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingShipFromStoreDraftChannelLengthRule struct {
	MaxLength int
}

var _ PendingShipFromStoreDraftRule = (*PendingShipFromStoreDraftChannelLengthRule)(nil)

func (p *PendingShipFromStoreDraftChannelLengthRule) Check(item *PendingShipFromStoreDraft) []string {
	size := len(item.Channel)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingShipFromStoreDraftCodePrefixRule struct {
	Prefix string
}

var _ PendingShipFromStoreDraftRule = (*PendingShipFromStoreDraftCodePrefixRule)(nil)

func (p *PendingShipFromStoreDraftCodePrefixRule) Check(item *PendingShipFromStoreDraft) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingShipFromStoreDraftAllowedTimezoneRule struct {
	Allowed []string
}

var _ PendingShipFromStoreDraftRule = (*PendingShipFromStoreDraftAllowedTimezoneRule)(nil)

func (p *PendingShipFromStoreDraftAllowedTimezoneRule) Check(item *PendingShipFromStoreDraft) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is missing", item.Timezone)}
	}
	return []string{}
}

type PendingShipFromStoreDraftGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ PendingShipFromStoreDraftRule = (*PendingShipFromStoreDraftGraceDaysRangeRule)(nil)

func (p *PendingShipFromStoreDraftGraceDaysRangeRule) Check(item *PendingShipFromStoreDraft) []string {
	value := item.GraceDays
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PendingShipFromStoreDraftValidator runs every rule of a pending ship from store draft.
type PendingShipFromStoreDraftValidator struct {
	Rules []PendingShipFromStoreDraftRule
}

func (p *PendingShipFromStoreDraftValidator) Validate(item *PendingShipFromStoreDraft) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingShipFromStoreDraftValidator) RequireValid(item *PendingShipFromStoreDraft) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingShipFromStoreDraftValidator) ValidateAll(items []*PendingShipFromStoreDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingShipFromStoreDraftValidator() *PendingShipFromStoreDraftValidator {
	return &PendingShipFromStoreDraftValidator{
		Rules: []PendingShipFromStoreDraftRule{
			&PendingShipFromStoreDraftTitleLengthRule{MaxLength: 3600},
			&PendingShipFromStoreDraftRequiredCurrencyRule{
				Message: "pending ship from store draft needs this field",
			},
			&PendingShipFromStoreDraftChannelLengthRule{MaxLength: 64},
			&PendingShipFromStoreDraftCodePrefixRule{Prefix: "X"},
			&PendingShipFromStoreDraftAllowedTimezoneRule{Allowed: []string{"capped", "default", "global"}},
			&PendingShipFromStoreDraftGraceDaysRangeRule{Min: 32, Max: 1000},
		},
	}
}

// PendingShipFromStoreDraftStore keeps pending ship from store drafts by code.
type PendingShipFromStoreDraftStore interface {
	Find(code string) (*PendingShipFromStoreDraft, bool)
	Save(item *PendingShipFromStoreDraft)
	Remove(code string) bool
	List() []*PendingShipFromStoreDraft
}

// MemoryPendingShipFromStoreDraftStore keeps records in memory, in the order they were first saved.
type MemoryPendingShipFromStoreDraftStore struct {
	Items map[string]*PendingShipFromStoreDraft
	Order []string
}

var _ PendingShipFromStoreDraftStore = (*MemoryPendingShipFromStoreDraftStore)(nil)

func (m *MemoryPendingShipFromStoreDraftStore) Find(code string) (*PendingShipFromStoreDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingShipFromStoreDraftStore) Save(item *PendingShipFromStoreDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingShipFromStoreDraftStore) Remove(code string) bool {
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

func (m *MemoryPendingShipFromStoreDraftStore) List() []*PendingShipFromStoreDraft {
	out := []*PendingShipFromStoreDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingShipFromStoreDraftStore() PendingShipFromStoreDraftStore {
	return &MemoryPendingShipFromStoreDraftStore{
		Items: map[string]*PendingShipFromStoreDraft{},
		Order: []string{},
	}
}

// CachedPendingShipFromStoreDraftStore serves reads from a short-lived cache in front of another store.
type CachedPendingShipFromStoreDraftStore struct {
	Inner  PendingShipFromStoreDraftStore
	Cache  *cache.TTLCache[*PendingShipFromStoreDraft]
	Hits   int
	Misses int
}

var _ PendingShipFromStoreDraftStore = (*CachedPendingShipFromStoreDraftStore)(nil)

func (c *CachedPendingShipFromStoreDraftStore) Find(code string) (*PendingShipFromStoreDraft, bool) {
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

func (c *CachedPendingShipFromStoreDraftStore) Save(item *PendingShipFromStoreDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingShipFromStoreDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingShipFromStoreDraftStore) List() []*PendingShipFromStoreDraft {
	return c.Inner.List()
}

func NewCachedPendingShipFromStoreDraftStore(inner PendingShipFromStoreDraftStore, ttl int, clockValue clock.Clock) PendingShipFromStoreDraftStore {
	return &CachedPendingShipFromStoreDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingShipFromStoreDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingShipFromStoreDraftQuery selects pending ship from store drafts. Empty fields match all.
type PendingShipFromStoreDraftQuery struct {
	Channel      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PendingShipFromStoreDraftQuery) Matches(item *PendingShipFromStoreDraft) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingShipFromStoreDraftQuery) Apply(items []*PendingShipFromStoreDraft) []*PendingShipFromStoreDraft {
	matched := collections.Filter(items, func(candidate *PendingShipFromStoreDraft) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingShipFromStoreDrafts(store PendingShipFromStoreDraftStore, query *PendingShipFromStoreDraftQuery) []*PendingShipFromStoreDraft {
	return query.Apply(store.List())
}

// PendingShipFromStoreDraftFactor is one step of the pending ship from store draft calculation.
type PendingShipFromStoreDraftFactor interface {
	Describe() string
	Adjust(item *PendingShipFromStoreDraft, value float64) float64
}

type CapPendingShipFromStoreDraftAdjuster struct {
	Cap float64
}

var _ PendingShipFromStoreDraftFactor = (*CapPendingShipFromStoreDraftAdjuster)(nil)

func (c *CapPendingShipFromStoreDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingShipFromStoreDraftAdjuster) Adjust(item *PendingShipFromStoreDraft, value float64) float64 {
	return min(value, c.Cap)
}

type PendingShipFromStoreDraftThresholdOffsetAdjuster struct {
	Weight float64
}

var _ PendingShipFromStoreDraftFactor = (*PendingShipFromStoreDraftThresholdOffsetAdjuster)(nil)

func (p *PendingShipFromStoreDraftThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", p.Weight)
}

func (p *PendingShipFromStoreDraftThresholdOffsetAdjuster) Adjust(item *PendingShipFromStoreDraft, value float64) float64 {
	return value + item.Threshold*p.Weight
}

type TieredPendingShipFromStoreDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingShipFromStoreDraftFactor = (*TieredPendingShipFromStoreDraftAdjuster)(nil)

func (tpsfsda *TieredPendingShipFromStoreDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsfsda.Bounds))
}

func (tpsfsda *TieredPendingShipFromStoreDraftAdjuster) Adjust(item *PendingShipFromStoreDraft, value float64) float64 {
	for index := range len(tpsfsda.Bounds) {
		if value <= tpsfsda.Bounds[index] && index < len(tpsfsda.Rates) {
			return value * tpsfsda.Rates[index]
		}
	}
	return value
}

// PendingShipFromStoreDraftEngine runs the pending ship from store draft steps in order and keeps a trace of
// each.
type PendingShipFromStoreDraftEngine struct {
	Steps   []PendingShipFromStoreDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingShipFromStoreDraftEngine) Evaluate(item *PendingShipFromStoreDraft) float64 {
	current := item.AdjustedVolume()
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

func (p *PendingShipFromStoreDraftEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingShipFromStoreDraftEngine) EvaluateAll(items []*PendingShipFromStoreDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingShipFromStoreDraftEngine() *PendingShipFromStoreDraftEngine {
	return &PendingShipFromStoreDraftEngine{
		Steps: []PendingShipFromStoreDraftFactor{
			&CapPendingShipFromStoreDraftAdjuster{Cap: 33756.0},
			&PendingShipFromStoreDraftThresholdOffsetAdjuster{Weight: 0.08},
			&TieredPendingShipFromStoreDraftAdjuster{
				Bounds: []float64{67.0, 2578.0, 3082.0, 6854.0},
				Rates:  []float64{0.86, 1.05, 0.86, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 81360.8,
	}
}

// PendingShipFromStoreDraftView how screens and exports show a pending ship from store draft.
type PendingShipFromStoreDraftView struct {
	Code        string
	Title       string
	Currency    string
	GraceDays   string
	ChannelText string
	Source      string
	Reviewer    string
	TaxCode     string
	Checksum    string
	Threshold   string
	Timezone    string
	StatusLabel string
}

func ToPendingShipFromStoreDraftView(item *PendingShipFromStoreDraft) *PendingShipFromStoreDraftView {
	return &PendingShipFromStoreDraftView{
		Code:        item.Code,
		Title:       item.Title,
		Currency:    item.Currency,
		GraceDays:   strconv.Itoa(item.GraceDays),
		ChannelText: item.Channel,
		Source:      item.Source,
		Reviewer:    item.Reviewer,
		TaxCode:     item.TaxCode,
		Checksum:    text.Truncate(item.Checksum, 120),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Timezone:    text.Truncate(item.Timezone, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingShipFromStoreDraftViews(items []*PendingShipFromStoreDraft) []*PendingShipFromStoreDraftView {
	views := []*PendingShipFromStoreDraftView{}
	for _, item := range items {
		views = append(views, ToPendingShipFromStoreDraftView(item))
	}
	return views
}

func SumPendingShipFromStoreDraftView(view *PendingShipFromStoreDraftView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedGraceDays) + parsedThreshold, nil
}

// PendingShipFromStoreDraftManager moves pending ship from store drafts through their life cycle and keeps a
// journal of what it did.
type PendingShipFromStoreDraftManager struct {
	Store     PendingShipFromStoreDraftStore
	Validator *PendingShipFromStoreDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingShipFromStoreDraftEngine
}

func (p *PendingShipFromStoreDraftManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingShipFromStoreDraftManager) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending ship from store draft %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingShipFromStoreDraftStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PendingShipFromStoreDraftManager) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending ship from store draft %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingShipFromStoreDraftStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PendingShipFromStoreDraftManager) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending ship from store draft %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingShipFromStoreDraftManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPendingShipFromStoreDraftManager(store PendingShipFromStoreDraftStore, clockValue clock.Clock) *PendingShipFromStoreDraftManager {
	return &PendingShipFromStoreDraftManager{
		Store:     store,
		Validator: DefaultPendingShipFromStoreDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingShipFromStoreDraftEngine(),
	}
}

func MergePendingShipFromStoreDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePendingShipFromStoreDraft runs the default retry policy against a probe that succeeds late.
func ProbePendingShipFromStoreDraft() int {
	policy := retry.DefaultPolicy("pending-ship-from-store-draft")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PendingShipFromStoreDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
