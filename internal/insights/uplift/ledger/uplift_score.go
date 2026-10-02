package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftScoreStatus where a uplift score is in its life cycle.
type UpliftScoreStatus string

const (
	UpliftScoreStatusNew     UpliftScoreStatus = "new"
	UpliftScoreStatusQueued  UpliftScoreStatus = "queued"
	UpliftScoreStatusRunning UpliftScoreStatus = "running"
	UpliftScoreStatusDone    UpliftScoreStatus = "done"
	UpliftScoreStatusFailed  UpliftScoreStatus = "failed"
)

// UpliftScore is a uplift score. Its code is unique within a tenant.
type UpliftScore struct {
	Code            string
	Name            string
	Checksum        string
	Country         string
	Threshold       float64
	Summary         string
	Discount        float64
	Rate            float64
	DurationMinutes int
	DiscountRate    float64
	Status          UpliftScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftScore) IsTerminal() bool {
	switch u.Status {
	case UpliftScoreStatusFailed:
		return true
	}
	return false
}

func (u *UpliftScore) CanMoveTo(next UpliftScoreStatus) bool {
	switch u.Status {
	case UpliftScoreStatusNew:
		switch next {
		case UpliftScoreStatusQueued, UpliftScoreStatusDone:
			return true
		}
		return false
	case UpliftScoreStatusQueued:
		switch next {
		case UpliftScoreStatusRunning:
			return true
		}
		return false
	case UpliftScoreStatusRunning:
		switch next {
		case UpliftScoreStatusDone, UpliftScoreStatusFailed:
			return true
		}
		return false
	case UpliftScoreStatusDone:
		return next == UpliftScoreStatusFailed
	}
	return false
}

func (u *UpliftScore) MoveTo(next UpliftScoreStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift score %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftScore) Label() string {
	return fmt.Sprintf("%v %v", "uplift score", u.Code)
}

func (u *UpliftScore) EffectiveExposure() float64 {
	return math.Round((u.Rate-float64(u.DurationMinutes))*100) / 100
}

func (u *UpliftScore) Copy() *UpliftScore {
	return &UpliftScore{
		Code:            u.Code,
		Name:            u.Name,
		Checksum:        u.Checksum,
		Country:         u.Country,
		Threshold:       u.Threshold,
		Summary:         u.Summary,
		Discount:        u.Discount,
		Rate:            u.Rate,
		DurationMinutes: u.DurationMinutes,
		DiscountRate:    u.DiscountRate,
		Status:          u.Status,
	}
}

func (u *UpliftScore) GroupKey() string {
	return text.Normalize(u.Country)
}

// NewUpliftScore starts a uplift score in status new.
func NewUpliftScore(code string, name string) *UpliftScore {
	return &UpliftScore{
		Code:            code,
		Name:            name,
		Checksum:        "",
		Country:         "",
		Threshold:       0.0,
		Summary:         "",
		Discount:        0.0,
		Rate:            0.0,
		DurationMinutes: 0,
		DiscountRate:    0.0,
		Status:          UpliftScoreStatusNew,
	}
}

// UpliftScoreRule is a rule a uplift score must pass. Check returns its problems, or none.
type UpliftScoreRule interface {
	Check(item *UpliftScore) []string
}

type UpliftScoreRateRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftScoreRule = (*UpliftScoreRateRangeRule)(nil)

func (u *UpliftScoreRateRangeRule) Check(item *UpliftScore) []string {
	value := item.Rate
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftScoreCodePrefixRule struct {
	Prefix string
}

var _ UpliftScoreRule = (*UpliftScoreCodePrefixRule)(nil)

func (u *UpliftScoreCodePrefixRule) Check(item *UpliftScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftScoreRequiredChecksumRule struct {
	Message string
}

var _ UpliftScoreRule = (*UpliftScoreRequiredChecksumRule)(nil)

func (u *UpliftScoreRequiredChecksumRule) Check(item *UpliftScore) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftScoreRequiredCodeRule struct {
	Message string
}

var _ UpliftScoreRule = (*UpliftScoreRequiredCodeRule)(nil)

func (u *UpliftScoreRequiredCodeRule) Check(item *UpliftScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftScoreRequiredNameRule struct {
	Message string
}

var _ UpliftScoreRule = (*UpliftScoreRequiredNameRule)(nil)

func (u *UpliftScoreRequiredNameRule) Check(item *UpliftScore) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftScoreValidator runs every rule of a uplift score.
type UpliftScoreValidator struct {
	Rules []UpliftScoreRule
}

func (u *UpliftScoreValidator) Validate(item *UpliftScore) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftScoreValidator) RequireValid(item *UpliftScore) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftScoreValidator) ValidateAll(items []*UpliftScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftScoreValidator() *UpliftScoreValidator {
	return &UpliftScoreValidator{
		Rules: []UpliftScoreRule{
			&UpliftScoreRateRangeRule{Min: 6.9, Max: 4896.0},
			&UpliftScoreCodePrefixRule{Prefix: "OPS"},
			&UpliftScoreRequiredChecksumRule{Message: "uplift score needs an entry"},
			&UpliftScoreRequiredCodeRule{Message: "uplift score needs this field"},
			&UpliftScoreRequiredNameRule{Message: "uplift score needs a value"},
		},
	}
}

// UpliftScoreStore keeps uplift scores by code.
type UpliftScoreStore interface {
	Find(code string) (*UpliftScore, bool)
	Save(item *UpliftScore)
	Remove(code string) bool
	List() []*UpliftScore
}

// MemoryUpliftScoreStore keeps records in memory, in the order they were first saved.
type MemoryUpliftScoreStore struct {
	Items map[string]*UpliftScore
	Order []string
}

var _ UpliftScoreStore = (*MemoryUpliftScoreStore)(nil)

func (m *MemoryUpliftScoreStore) Find(code string) (*UpliftScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftScoreStore) Save(item *UpliftScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftScoreStore) Remove(code string) bool {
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

func (m *MemoryUpliftScoreStore) List() []*UpliftScore {
	out := []*UpliftScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftScoreStore() UpliftScoreStore {
	return &MemoryUpliftScoreStore{Items: map[string]*UpliftScore{}, Order: []string{}}
}

// CachedUpliftScoreStore serves reads from a short-lived cache in front of another store.
type CachedUpliftScoreStore struct {
	Inner  UpliftScoreStore
	Cache  *cache.TTLCache[*UpliftScore]
	Hits   int
	Misses int
}

var _ UpliftScoreStore = (*CachedUpliftScoreStore)(nil)

func (c *CachedUpliftScoreStore) Find(code string) (*UpliftScore, bool) {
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

func (c *CachedUpliftScoreStore) Save(item *UpliftScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftScoreStore) List() []*UpliftScore {
	return c.Inner.List()
}

func NewCachedUpliftScoreStore(inner UpliftScoreStore, ttl int, clockValue clock.Clock) UpliftScoreStore {
	return &CachedUpliftScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftScoreQuery selects uplift scores. Empty fields match all.
type UpliftScoreQuery struct {
	Country     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (u *UpliftScoreQuery) Matches(item *UpliftScore) bool {
	if u.Country != "" && text.Normalize(item.Country) != text.Normalize(u.Country) {
		return false
	}
	if item.Discount < u.MinDiscount {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftScoreQuery) Apply(items []*UpliftScore) []*UpliftScore {
	matched := collections.Filter(items, func(candidate *UpliftScore) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftScores(store UpliftScoreStore, query *UpliftScoreQuery) []*UpliftScore {
	return query.Apply(store.List())
}

// UpliftScoreModifier is one step of the uplift score calculation.
type UpliftScoreModifier interface {
	Describe() string
	Adjust(item *UpliftScore, value float64) float64
}

type CountryUpliftScoreAdjuster struct {
	Factors map[string]float64
}

var _ UpliftScoreModifier = (*CountryUpliftScoreAdjuster)(nil)

func (c *CountryUpliftScoreAdjuster) Describe() string {
	return "by country"
}

func (c *CountryUpliftScoreAdjuster) Adjust(item *UpliftScore, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentUpliftScoreAdjuster struct {
	Percent float64
}

var _ UpliftScoreModifier = (*PercentUpliftScoreAdjuster)(nil)

func (p *PercentUpliftScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftScoreAdjuster) Adjust(item *UpliftScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedUpliftScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftScoreModifier = (*FlaggedUpliftScoreAdjuster)(nil)

func (f *FlaggedUpliftScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftScoreAdjuster) Adjust(item *UpliftScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// UpliftScoreEngine runs the uplift score steps in order and keeps a trace of each.
type UpliftScoreEngine struct {
	Steps   []UpliftScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftScoreEngine) Price(item *UpliftScore) float64 {
	current := item.EffectiveExposure()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftScoreEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftScoreEngine) EvaluateAll(items []*UpliftScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Price(item)
	}
	return results
}

func DefaultUpliftScoreEngine(flagsValue *flags.Registry) *UpliftScoreEngine {
	return &UpliftScoreEngine{
		Steps: []UpliftScoreModifier{
			&CountryUpliftScoreAdjuster{Factors: map[string]float64{"south": 0.98}},
			&PercentUpliftScoreAdjuster{Percent: 23.3},
			&FlaggedUpliftScoreAdjuster{Flags: flagsValue, Flag: "uplift-score-batched", Percent: 3.7},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 53567.2,
	}
}

// UpliftScoreView how screens and exports show a uplift score.
type UpliftScoreView struct {
	Code                string
	NameText            string
	Checksum            string
	CountryText         string
	Threshold           string
	Summary             string
	DiscountText        string
	Rate                string
	DurationMinutesText string
	DiscountRate        string
	StatusLabel         string
}

func ToUpliftScoreView(item *UpliftScore) *UpliftScoreView {
	return &UpliftScoreView{
		Code:                text.Truncate(item.Code, 64),
		NameText:            text.Truncate(item.Name, 40),
		Checksum:            text.Truncate(item.Checksum, 80),
		CountryText:         item.Country,
		Threshold:           strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Summary:             text.Truncate(item.Summary, 80),
		DiscountText:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Rate:                strconv.FormatFloat(item.Rate, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		DiscountRate:        strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftScoreViews(items []*UpliftScore) []*UpliftScoreView {
	views := []*UpliftScoreView{}
	for _, item := range items {
		views = append(views, ToUpliftScoreView(item))
	}
	return views
}

func SumUpliftScoreView(view *UpliftScoreView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedThreshold + parsedDiscount + parsedRate, nil
}

// UpliftScoreWorkflow moves uplift scores through their life cycle and keeps a journal of what it did.
type UpliftScoreWorkflow struct {
	Store     UpliftScoreStore
	Validator *UpliftScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftScoreEngine
}

func (u *UpliftScoreWorkflow) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftScoreWorkflow) Start(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift score %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftScoreStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (u *UpliftScoreWorkflow) Retire(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift score %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftScoreStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (u *UpliftScoreWorkflow) Evaluate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift score %v not found", code)
	}
	result := u.Engine.Price(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftScoreWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftScoreWorkflow(store UpliftScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *UpliftScoreWorkflow {
	return &UpliftScoreWorkflow{
		Store:     store,
		Validator: DefaultUpliftScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftScoreEngine(flagsValue),
	}
}

func UpliftScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func UpliftScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
