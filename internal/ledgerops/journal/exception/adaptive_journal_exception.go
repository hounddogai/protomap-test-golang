// Package exception holds the adaptive journal exception records of ledgerops's journal work, and the rules,
// stores, and calculations around them.
package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveJournalExceptionStatus where a adaptive journal exception is in its life cycle.
type AdaptiveJournalExceptionStatus string

const (
	AdaptiveJournalExceptionStatusNew     AdaptiveJournalExceptionStatus = "new"
	AdaptiveJournalExceptionStatusQueued  AdaptiveJournalExceptionStatus = "queued"
	AdaptiveJournalExceptionStatusRunning AdaptiveJournalExceptionStatus = "running"
	AdaptiveJournalExceptionStatusDone    AdaptiveJournalExceptionStatus = "done"
	AdaptiveJournalExceptionStatusFailed  AdaptiveJournalExceptionStatus = "failed"
)

// AdaptiveJournalException is the record of a adaptive journal exception and its current status.
type AdaptiveJournalException struct {
	Code         string
	Name         string
	Threshold    float64
	Retries      int
	Summary      string
	Minimum      float64
	FloorValue   float64
	LeadTimeDays int
	Label        string
	Reviewer     string
	PromoCode    string
	Status       AdaptiveJournalExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveJournalException) IsTerminal() bool {
	switch a.Status {
	case AdaptiveJournalExceptionStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveJournalException) CanMoveTo(next AdaptiveJournalExceptionStatus) bool {
	switch a.Status {
	case AdaptiveJournalExceptionStatusNew:
		switch next {
		case AdaptiveJournalExceptionStatusQueued, AdaptiveJournalExceptionStatusRunning:
			return true
		}
		return false
	case AdaptiveJournalExceptionStatusQueued:
		switch next {
		case AdaptiveJournalExceptionStatusRunning, AdaptiveJournalExceptionStatusDone:
			return true
		}
		return false
	case AdaptiveJournalExceptionStatusRunning:
		switch next {
		case AdaptiveJournalExceptionStatusDone, AdaptiveJournalExceptionStatusFailed:
			return true
		}
		return false
	case AdaptiveJournalExceptionStatusDone:
		return next == AdaptiveJournalExceptionStatusFailed
	}
	return false
}

func (a *AdaptiveJournalException) MoveTo(next AdaptiveJournalExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive journal exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveJournalException) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AdaptiveJournalException) EffectiveTotal() float64 {
	return math.Round((float64(a.Retries)-float64(a.LeadTimeDays))*100) / 100
}

func (a *AdaptiveJournalException) Copy() *AdaptiveJournalException {
	return &AdaptiveJournalException{
		Code:         a.Code,
		Name:         a.Name,
		Threshold:    a.Threshold,
		Retries:      a.Retries,
		Summary:      a.Summary,
		Minimum:      a.Minimum,
		FloorValue:   a.FloorValue,
		LeadTimeDays: a.LeadTimeDays,
		Label:        a.Label,
		Reviewer:     a.Reviewer,
		PromoCode:    a.PromoCode,
		Status:       a.Status,
	}
}

func (a *AdaptiveJournalException) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptiveJournalException starts a adaptive journal exception in status new.
func NewAdaptiveJournalException(code string, name string) *AdaptiveJournalException {
	return &AdaptiveJournalException{
		Code:         code,
		Name:         name,
		Threshold:    0.0,
		Retries:      0,
		Summary:      "",
		Minimum:      0.0,
		FloorValue:   0.0,
		LeadTimeDays: 0,
		Label:        "",
		Reviewer:     "",
		PromoCode:    "",
		Status:       AdaptiveJournalExceptionStatusNew,
	}
}

// AdaptiveJournalExceptionRule is a rule a adaptive journal exception must pass. Check returns its problems,
// or none.
type AdaptiveJournalExceptionRule interface {
	Check(item *AdaptiveJournalException) []string
}

type AdaptiveJournalExceptionRequiredLabelRule struct {
	Message string
}

var _ AdaptiveJournalExceptionRule = (*AdaptiveJournalExceptionRequiredLabelRule)(nil)

func (a *AdaptiveJournalExceptionRequiredLabelRule) Check(item *AdaptiveJournalException) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveJournalExceptionRetriesRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveJournalExceptionRule = (*AdaptiveJournalExceptionRetriesRangeRule)(nil)

func (a *AdaptiveJournalExceptionRetriesRangeRule) Check(item *AdaptiveJournalException) []string {
	value := item.Retries
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptiveJournalExceptionRequiredCodeRule struct {
	Message string
}

var _ AdaptiveJournalExceptionRule = (*AdaptiveJournalExceptionRequiredCodeRule)(nil)

func (a *AdaptiveJournalExceptionRequiredCodeRule) Check(item *AdaptiveJournalException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveJournalExceptionLabelLengthRule struct {
	MaxLength int
}

var _ AdaptiveJournalExceptionRule = (*AdaptiveJournalExceptionLabelLengthRule)(nil)

func (a *AdaptiveJournalExceptionLabelLengthRule) Check(item *AdaptiveJournalException) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveJournalExceptionValidator runs every rule of a adaptive journal exception.
type AdaptiveJournalExceptionValidator struct {
	Rules []AdaptiveJournalExceptionRule
}

func (a *AdaptiveJournalExceptionValidator) Validate(item *AdaptiveJournalException) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveJournalExceptionValidator) RequireValid(item *AdaptiveJournalException) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveJournalExceptionValidator) ValidateAll(items []*AdaptiveJournalException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveJournalExceptionValidator() *AdaptiveJournalExceptionValidator {
	return &AdaptiveJournalExceptionValidator{
		Rules: []AdaptiveJournalExceptionRule{
			&AdaptiveJournalExceptionRequiredLabelRule{Message: "adaptive journal exception needs a value"},
			&AdaptiveJournalExceptionRetriesRangeRule{Min: 120, Max: 86400},
			&AdaptiveJournalExceptionRequiredCodeRule{Message: "adaptive journal exception needs a value"},
			&AdaptiveJournalExceptionLabelLengthRule{MaxLength: 64},
		},
	}
}

// AdaptiveJournalExceptionStore keeps adaptive journal exceptions by code.
type AdaptiveJournalExceptionStore interface {
	Find(code string) (*AdaptiveJournalException, bool)
	Save(item *AdaptiveJournalException)
	Remove(code string) bool
	List() []*AdaptiveJournalException
}

// MemoryAdaptiveJournalExceptionStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveJournalExceptionStore struct {
	Items map[string]*AdaptiveJournalException
	Order []string
}

var _ AdaptiveJournalExceptionStore = (*MemoryAdaptiveJournalExceptionStore)(nil)

func (m *MemoryAdaptiveJournalExceptionStore) Find(code string) (*AdaptiveJournalException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveJournalExceptionStore) Save(item *AdaptiveJournalException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveJournalExceptionStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveJournalExceptionStore) List() []*AdaptiveJournalException {
	out := []*AdaptiveJournalException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveJournalExceptionStore() AdaptiveJournalExceptionStore {
	return &MemoryAdaptiveJournalExceptionStore{
		Items: map[string]*AdaptiveJournalException{},
		Order: []string{},
	}
}

// CachedAdaptiveJournalExceptionStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveJournalExceptionStore struct {
	Inner  AdaptiveJournalExceptionStore
	Cache  *cache.TTLCache[*AdaptiveJournalException]
	Hits   int
	Misses int
}

var _ AdaptiveJournalExceptionStore = (*CachedAdaptiveJournalExceptionStore)(nil)

func (c *CachedAdaptiveJournalExceptionStore) Find(code string) (*AdaptiveJournalException, bool) {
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

func (c *CachedAdaptiveJournalExceptionStore) Save(item *AdaptiveJournalException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveJournalExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveJournalExceptionStore) List() []*AdaptiveJournalException {
	return c.Inner.List()
}

func NewCachedAdaptiveJournalExceptionStore(inner AdaptiveJournalExceptionStore, ttl int, clockValue clock.Clock) AdaptiveJournalExceptionStore {
	return &CachedAdaptiveJournalExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveJournalException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveJournalExceptionQuery selects adaptive journal exceptions. Empty fields match all.
type AdaptiveJournalExceptionQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (a *AdaptiveJournalExceptionQuery) Matches(item *AdaptiveJournalException) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Retries < a.MinRetries {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveJournalExceptionQuery) Apply(items []*AdaptiveJournalException) []*AdaptiveJournalException {
	matched := collections.Filter(items, func(candidate *AdaptiveJournalException) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveJournalExceptions(store AdaptiveJournalExceptionStore, query *AdaptiveJournalExceptionQuery) []*AdaptiveJournalException {
	return query.Apply(store.List())
}

// AdaptiveJournalExceptionView how screens and exports show a adaptive journal exception.
type AdaptiveJournalExceptionView struct {
	Code         string
	Name         string
	Threshold    string
	RetriesText  string
	Summary      string
	Minimum      string
	FloorValue   string
	LeadTimeDays string
	LabelText    string
	Reviewer     string
	PromoCode    string
	StatusLabel  string
}

func ToAdaptiveJournalExceptionView(item *AdaptiveJournalException) *AdaptiveJournalExceptionView {
	return &AdaptiveJournalExceptionView{
		Code:         item.Code,
		Name:         item.Name,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		RetriesText:  strconv.Itoa(item.Retries),
		Summary:      text.Truncate(item.Summary, 40),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		LabelText:    item.Label,
		Reviewer:     item.Reviewer,
		PromoCode:    item.PromoCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveJournalExceptionViews(items []*AdaptiveJournalException) []*AdaptiveJournalExceptionView {
	views := []*AdaptiveJournalExceptionView{}
	for _, item := range items {
		views = append(views, ToAdaptiveJournalExceptionView(item))
	}
	return views
}

func SumAdaptiveJournalExceptionView(view *AdaptiveJournalExceptionView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedThreshold + float64(parsedRetries) + parsedMinimum, nil
}

// ClassifyAdaptiveJournalException names the band a adaptive journal exception score falls in.
func ClassifyAdaptiveJournalException(score float64) string {
	if score < 5.2 {
		return "ok"
	}
	if score < 13.0 {
		return "watch"
	}
	if score < 18.1 {
		return "medium"
	}
	if score < 82.2 {
		return "minimal"
	}
	return "high"
}

func MergeAdaptiveJournalExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
