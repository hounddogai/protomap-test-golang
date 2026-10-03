package score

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

// OutreachDraftStatus where a outreach draft is in its life cycle.
type OutreachDraftStatus string

const (
	OutreachDraftStatusRequested OutreachDraftStatus = "requested"
	OutreachDraftStatusGranted   OutreachDraftStatus = "granted"
	OutreachDraftStatusRevoked   OutreachDraftStatus = "revoked"
	OutreachDraftStatusExpired   OutreachDraftStatus = "expired"
)

// OutreachDraft is a outreach draft as the outreach team keeps it.
type OutreachDraft struct {
	Code            string
	Label           string
	Locale          string
	Region          string
	Unit            string
	PackSize        int
	Checksum        string
	TaxCode         string
	DurationMinutes int
	EndsAt          int
	Budget          float64
	Status          OutreachDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachDraft) IsTerminal() bool {
	switch o.Status {
	case OutreachDraftStatusExpired:
		return true
	}
	return false
}

func (o *OutreachDraft) CanMoveTo(next OutreachDraftStatus) bool {
	switch o.Status {
	case OutreachDraftStatusRequested:
		switch next {
		case OutreachDraftStatusGranted, OutreachDraftStatusRevoked:
			return true
		}
		return false
	case OutreachDraftStatusGranted:
		switch next {
		case OutreachDraftStatusRevoked, OutreachDraftStatusExpired:
			return true
		}
		return false
	case OutreachDraftStatusRevoked:
		switch next {
		case OutreachDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachDraft) MoveTo(next OutreachDraftStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach draft %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.EndsAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachDraft) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "outreach draft", o.Code)
}

func (o *OutreachDraft) WeightedExposure() float64 {
	return math.Round(o.Budget*float64(o.PackSize)*100) / 100
}

func (o *OutreachDraft) Copy() *OutreachDraft {
	return &OutreachDraft{
		Code:            o.Code,
		Label:           o.Label,
		Locale:          o.Locale,
		Region:          o.Region,
		Unit:            o.Unit,
		PackSize:        o.PackSize,
		Checksum:        o.Checksum,
		TaxCode:         o.TaxCode,
		DurationMinutes: o.DurationMinutes,
		EndsAt:          o.EndsAt,
		Budget:          o.Budget,
		Status:          o.Status,
	}
}

func (o *OutreachDraft) GroupKey() string {
	return text.Normalize(o.Locale)
}

// NewOutreachDraft starts a outreach draft in status requested.
func NewOutreachDraft(code string, label string) *OutreachDraft {
	return &OutreachDraft{
		Code:            code,
		Label:           label,
		Locale:          "",
		Region:          "",
		Unit:            "",
		PackSize:        0,
		Checksum:        "",
		TaxCode:         "",
		DurationMinutes: 0,
		EndsAt:          0,
		Budget:          0.0,
		Status:          OutreachDraftStatusRequested,
	}
}

// OutreachDraftRule is a rule a outreach draft must pass. Check returns its problems, or none.
type OutreachDraftRule interface {
	Check(item *OutreachDraft) []string
}

type OutreachDraftEndsAtRangeRule struct {
	Min int
	Max int
}

var _ OutreachDraftRule = (*OutreachDraftEndsAtRangeRule)(nil)

func (o *OutreachDraftEndsAtRangeRule) Check(item *OutreachDraft) []string {
	value := item.EndsAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachDraftRequiredCodeRule struct {
	Message string
}

var _ OutreachDraftRule = (*OutreachDraftRequiredCodeRule)(nil)

func (o *OutreachDraftRequiredCodeRule) Check(item *OutreachDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachDraftAllowedChecksumRule struct {
	Allowed []string
}

var _ OutreachDraftRule = (*OutreachDraftAllowedChecksumRule)(nil)

func (o *OutreachDraftAllowedChecksumRule) Check(item *OutreachDraft) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is expired", item.Checksum)}
	}
	return []string{}
}

type OutreachDraftRequiredLabelRule struct {
	Message string
}

var _ OutreachDraftRule = (*OutreachDraftRequiredLabelRule)(nil)

func (o *OutreachDraftRequiredLabelRule) Check(item *OutreachDraft) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachDraftBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachDraftRule = (*OutreachDraftBudgetRangeRule)(nil)

func (o *OutreachDraftBudgetRangeRule) Check(item *OutreachDraft) []string {
	value := item.Budget
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OutreachDraftValidator runs every rule of a outreach draft.
type OutreachDraftValidator struct {
	Rules []OutreachDraftRule
}

func (o *OutreachDraftValidator) Validate(item *OutreachDraft) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachDraftValidator) RequireValid(item *OutreachDraft) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachDraftValidator) ValidateAll(items []*OutreachDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachDraftValidator() *OutreachDraftValidator {
	return &OutreachDraftValidator{
		Rules: []OutreachDraftRule{
			&OutreachDraftEndsAtRangeRule{Min: 32, Max: 1000},
			&OutreachDraftRequiredCodeRule{Message: "outreach draft needs an entry"},
			&OutreachDraftAllowedChecksumRule{Allowed: []string{"regional", "regional", "primary"}},
			&OutreachDraftRequiredLabelRule{Message: "outreach draft needs an entry"},
			&OutreachDraftBudgetRangeRule{Min: 8.4, Max: 4609.5},
		},
	}
}

// OutreachDraftStore keeps outreach drafts by code.
type OutreachDraftStore interface {
	Find(code string) (*OutreachDraft, bool)
	Save(item *OutreachDraft)
	Remove(code string) bool
	List() []*OutreachDraft
}

// MemoryOutreachDraftStore keeps records in memory, in the order they were first saved.
type MemoryOutreachDraftStore struct {
	Items map[string]*OutreachDraft
	Order []string
}

var _ OutreachDraftStore = (*MemoryOutreachDraftStore)(nil)

func (m *MemoryOutreachDraftStore) Find(code string) (*OutreachDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachDraftStore) Save(item *OutreachDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachDraftStore) Remove(code string) bool {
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

func (m *MemoryOutreachDraftStore) List() []*OutreachDraft {
	out := []*OutreachDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachDraftStore() OutreachDraftStore {
	return &MemoryOutreachDraftStore{Items: map[string]*OutreachDraft{}, Order: []string{}}
}

// CachedOutreachDraftStore serves reads from a short-lived cache in front of another store.
type CachedOutreachDraftStore struct {
	Inner  OutreachDraftStore
	Cache  *cache.TTLCache[*OutreachDraft]
	Hits   int
	Misses int
}

var _ OutreachDraftStore = (*CachedOutreachDraftStore)(nil)

func (c *CachedOutreachDraftStore) Find(code string) (*OutreachDraft, bool) {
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

func (c *CachedOutreachDraftStore) Save(item *OutreachDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachDraftStore) List() []*OutreachDraft {
	return c.Inner.List()
}

func NewCachedOutreachDraftStore(inner OutreachDraftStore, ttl int, clockValue clock.Clock) OutreachDraftStore {
	return &CachedOutreachDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachDraftQuery selects outreach drafts. Empty fields match all.
type OutreachDraftQuery struct {
	Locale             string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (o *OutreachDraftQuery) Matches(item *OutreachDraft) bool {
	if o.Locale != "" && text.Normalize(item.Locale) != text.Normalize(o.Locale) {
		return false
	}
	if item.DurationMinutes < o.MinDurationMinutes {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachDraftQuery) Apply(items []*OutreachDraft) []*OutreachDraft {
	matched := collections.Filter(items, func(candidate *OutreachDraft) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachDrafts(store OutreachDraftStore, query *OutreachDraftQuery) []*OutreachDraft {
	return query.Apply(store.List())
}

// OutreachDraftAdjuster is one step of the outreach draft calculation.
type OutreachDraftAdjuster interface {
	Describe() string
	Adjust(item *OutreachDraft, value float64) float64
}

type CapOutreachDraftAdjuster struct {
	Cap float64
}

var _ OutreachDraftAdjuster = (*CapOutreachDraftAdjuster)(nil)

func (c *CapOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachDraftAdjuster) Adjust(item *OutreachDraft, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingOutreachDraftAdjuster struct {
	Step float64
}

var _ OutreachDraftAdjuster = (*RoundingOutreachDraftAdjuster)(nil)

func (r *RoundingOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachDraftAdjuster) Adjust(item *OutreachDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOutreachDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachDraftAdjuster = (*FlaggedOutreachDraftAdjuster)(nil)

func (f *FlaggedOutreachDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachDraftAdjuster) Adjust(item *OutreachDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// OutreachDraftEngine runs the outreach draft steps in order and keeps a trace of each.
type OutreachDraftEngine struct {
	Steps   []OutreachDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachDraftEngine) Run(item *OutreachDraft) float64 {
	current := item.WeightedExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachDraftEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachDraftEngine) EvaluateAll(items []*OutreachDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOutreachDraftEngine(flagsValue *flags.Registry) *OutreachDraftEngine {
	return &OutreachDraftEngine{
		Steps: []OutreachDraftAdjuster{
			&CapOutreachDraftAdjuster{Cap: 30962.0},
			&RoundingOutreachDraftAdjuster{Step: 0.05},
			&FlaggedOutreachDraftAdjuster{Flags: flagsValue, Flag: "outreach-draft-capped", Percent: -5.3},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 45414.3,
	}
}

// OutreachDraftView how screens and exports show a outreach draft.
type OutreachDraftView struct {
	CodeText            string
	LabelText           string
	Locale              string
	Region              string
	Unit                string
	PackSizeText        string
	Checksum            string
	TaxCodeText         string
	DurationMinutesText string
	EndsAtText          string
	Budget              string
	StatusLabel         string
}

func ToOutreachDraftView(item *OutreachDraft) *OutreachDraftView {
	return &OutreachDraftView{
		CodeText:            text.Truncate(item.Code, 120),
		LabelText:           item.Label,
		Locale:              item.Locale,
		Region:              item.Region,
		Unit:                item.Unit,
		PackSizeText:        strconv.Itoa(item.PackSize),
		Checksum:            item.Checksum,
		TaxCodeText:         item.TaxCode,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		EndsAtText:          strconv.Itoa(item.EndsAt),
		Budget:              strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachDraftViews(items []*OutreachDraft) []*OutreachDraftView {
	views := []*OutreachDraftView{}
	for _, item := range items {
		views = append(views, ToOutreachDraftView(item))
	}
	return views
}

func SumOutreachDraftView(view *OutreachDraftView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedDurationMinutes) + float64(parsedEndsAt), nil
}

// OutreachDraftWorkflow moves outreach drafts through their life cycle and keeps a journal of what it did.
type OutreachDraftWorkflow struct {
	Store     OutreachDraftStore
	Validator *OutreachDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachDraftEngine
}

func (o *OutreachDraftWorkflow) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachDraftWorkflow) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach draft %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachDraftStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OutreachDraftWorkflow) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach draft %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachDraftStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OutreachDraftWorkflow) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach draft %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachDraftWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachDraftWorkflow(store OutreachDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *OutreachDraftWorkflow {
	return &OutreachDraftWorkflow{
		Store:     store,
		Validator: DefaultOutreachDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachDraftEngine(flagsValue),
	}
}

// ClassifyOutreachDraft names the band a outreach draft score falls in.
func ClassifyOutreachDraft(scoreValue float64) string {
	if scoreValue < 25.9 {
		return "high"
	}
	if scoreValue < 43.2 {
		return "critical"
	}
	if scoreValue < 45.4 {
		return "minimal"
	}
	return "low"
}

func MergeOutreachDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
