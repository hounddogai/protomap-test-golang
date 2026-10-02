// Package recorditem holds the seasonal rebate record records of vendorhub's rebate work, and the rules,
// stores, and calculations around them.
package recorditem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalRebateRecordStatus where a seasonal rebate record is in its life cycle.
type SeasonalRebateRecordStatus string

const (
	SeasonalRebateRecordStatusRequested SeasonalRebateRecordStatus = "requested"
	SeasonalRebateRecordStatusGranted   SeasonalRebateRecordStatus = "granted"
	SeasonalRebateRecordStatusRevoked   SeasonalRebateRecordStatus = "revoked"
	SeasonalRebateRecordStatusExpired   SeasonalRebateRecordStatus = "expired"
)

// SeasonalRebateRecord is a seasonal rebate record. Its code is unique within a tenant.
type SeasonalRebateRecord struct {
	Code      string
	Label     string
	Version   int
	StartsAt  int
	Active    bool
	TaxCode   string
	SKU       string
	GraceDays int
	Title     string
	Status    SeasonalRebateRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalRebateRecord) IsTerminal() bool {
	switch s.Status {
	case SeasonalRebateRecordStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalRebateRecord) CanMoveTo(next SeasonalRebateRecordStatus) bool {
	switch s.Status {
	case SeasonalRebateRecordStatusRequested:
		return next == SeasonalRebateRecordStatusGranted || next == SeasonalRebateRecordStatusRevoked
	case SeasonalRebateRecordStatusGranted:
		switch next {
		case SeasonalRebateRecordStatusRevoked, SeasonalRebateRecordStatusExpired:
			return true
		}
		return false
	case SeasonalRebateRecordStatusRevoked:
		switch next {
		case SeasonalRebateRecordStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalRebateRecord) MoveTo(next SeasonalRebateRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal rebate record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *SeasonalRebateRecord) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *SeasonalRebateRecord) ProjectedLoad() float64 {
	return math.Round(float64(s.Version)*float64(s.GraceDays)*100) / 100
}

func (s *SeasonalRebateRecord) Copy() *SeasonalRebateRecord {
	return &SeasonalRebateRecord{
		Code:      s.Code,
		Label:     s.Label,
		Version:   s.Version,
		StartsAt:  s.StartsAt,
		Active:    s.Active,
		TaxCode:   s.TaxCode,
		SKU:       s.SKU,
		GraceDays: s.GraceDays,
		Title:     s.Title,
		Status:    s.Status,
	}
}

func (s *SeasonalRebateRecord) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalRebateRecord starts a seasonal rebate record in status requested.
func NewSeasonalRebateRecord(code string, label string) *SeasonalRebateRecord {
	return &SeasonalRebateRecord{
		Code:      code,
		Label:     label,
		Version:   0,
		StartsAt:  0,
		Active:    false,
		TaxCode:   "",
		SKU:       "",
		GraceDays: 0,
		Title:     "",
		Status:    SeasonalRebateRecordStatusRequested,
	}
}

// SeasonalRebateRecordRule is a rule a seasonal rebate record must pass. Check returns its problems, or none.
type SeasonalRebateRecordRule interface {
	Check(item *SeasonalRebateRecord) []string
}

type SeasonalRebateRecordLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalRebateRecordRule = (*SeasonalRebateRecordLabelLengthRule)(nil)

func (s *SeasonalRebateRecordLabelLengthRule) Check(item *SeasonalRebateRecord) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalRebateRecordCodePrefixRule struct {
	Prefix string
}

var _ SeasonalRebateRecordRule = (*SeasonalRebateRecordCodePrefixRule)(nil)

func (s *SeasonalRebateRecordCodePrefixRule) Check(item *SeasonalRebateRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SeasonalRebateRecordSKULengthRule struct {
	MaxLength int
}

var _ SeasonalRebateRecordRule = (*SeasonalRebateRecordSKULengthRule)(nil)

func (s *SeasonalRebateRecordSKULengthRule) Check(item *SeasonalRebateRecord) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalRebateRecordRequiredTaxCodeRule struct {
	Message string
}

var _ SeasonalRebateRecordRule = (*SeasonalRebateRecordRequiredTaxCodeRule)(nil)

func (s *SeasonalRebateRecordRequiredTaxCodeRule) Check(item *SeasonalRebateRecord) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalRebateRecordStartsAtRangeRule struct {
	Min int
	Max int
}

var _ SeasonalRebateRecordRule = (*SeasonalRebateRecordStartsAtRangeRule)(nil)

func (s *SeasonalRebateRecordStartsAtRangeRule) Check(item *SeasonalRebateRecord) []string {
	value := item.StartsAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SeasonalRebateRecordValidator runs every rule of a seasonal rebate record.
type SeasonalRebateRecordValidator struct {
	Rules []SeasonalRebateRecordRule
}

func (s *SeasonalRebateRecordValidator) Validate(item *SeasonalRebateRecord) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalRebateRecordValidator) RequireValid(item *SeasonalRebateRecord) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalRebateRecordValidator) ValidateAll(items []*SeasonalRebateRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalRebateRecordValidator() *SeasonalRebateRecordValidator {
	return &SeasonalRebateRecordValidator{
		Rules: []SeasonalRebateRecordRule{
			&SeasonalRebateRecordLabelLengthRule{MaxLength: 1000},
			&SeasonalRebateRecordCodePrefixRule{Prefix: "Q"},
			&SeasonalRebateRecordSKULengthRule{MaxLength: 64},
			&SeasonalRebateRecordRequiredTaxCodeRule{Message: "seasonal rebate record needs a value"},
			&SeasonalRebateRecordStartsAtRangeRule{Min: 120, Max: 3600},
		},
	}
}

// SeasonalRebateRecordStore keeps seasonal rebate records by code.
type SeasonalRebateRecordStore interface {
	Find(code string) (*SeasonalRebateRecord, bool)
	Save(item *SeasonalRebateRecord)
	Remove(code string) bool
	List() []*SeasonalRebateRecord
}

// MemorySeasonalRebateRecordStore keeps records in memory, in the order they were first saved.
type MemorySeasonalRebateRecordStore struct {
	Items map[string]*SeasonalRebateRecord
	Order []string
}

var _ SeasonalRebateRecordStore = (*MemorySeasonalRebateRecordStore)(nil)

func (m *MemorySeasonalRebateRecordStore) Find(code string) (*SeasonalRebateRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalRebateRecordStore) Save(item *SeasonalRebateRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalRebateRecordStore) Remove(code string) bool {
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

func (m *MemorySeasonalRebateRecordStore) List() []*SeasonalRebateRecord {
	out := []*SeasonalRebateRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalRebateRecordStore() SeasonalRebateRecordStore {
	return &MemorySeasonalRebateRecordStore{Items: map[string]*SeasonalRebateRecord{}, Order: []string{}}
}

// CachedSeasonalRebateRecordStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalRebateRecordStore struct {
	Inner  SeasonalRebateRecordStore
	Cache  *cache.TTLCache[*SeasonalRebateRecord]
	Hits   int
	Misses int
}

var _ SeasonalRebateRecordStore = (*CachedSeasonalRebateRecordStore)(nil)

func (c *CachedSeasonalRebateRecordStore) Find(code string) (*SeasonalRebateRecord, bool) {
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

func (c *CachedSeasonalRebateRecordStore) Save(item *SeasonalRebateRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalRebateRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalRebateRecordStore) List() []*SeasonalRebateRecord {
	return c.Inner.List()
}

func NewCachedSeasonalRebateRecordStore(inner SeasonalRebateRecordStore, ttl int, clockValue clock.Clock) SeasonalRebateRecordStore {
	return &CachedSeasonalRebateRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalRebateRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalRebateRecordQuery selects seasonal rebate records. Empty fields match all.
type SeasonalRebateRecordQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *SeasonalRebateRecordQuery) Matches(item *SeasonalRebateRecord) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Version < s.MinVersion {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalRebateRecordQuery) Apply(items []*SeasonalRebateRecord) []*SeasonalRebateRecord {
	matched := collections.Filter(items, func(candidate *SeasonalRebateRecord) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalRebateRecords(store SeasonalRebateRecordStore, query *SeasonalRebateRecordQuery) []*SeasonalRebateRecord {
	return query.Apply(store.List())
}

// SeasonalRebateRecordView how screens and exports show a seasonal rebate record.
type SeasonalRebateRecordView struct {
	Code        string
	Label       string
	VersionText string
	StartsAt    string
	Active      string
	TaxCode     string
	SKU         string
	GraceDays   string
	TitleText   string
	StatusLabel string
}

func ToSeasonalRebateRecordView(item *SeasonalRebateRecord) *SeasonalRebateRecordView {
	return &SeasonalRebateRecordView{
		Code:        item.Code,
		Label:       item.Label,
		VersionText: strconv.Itoa(item.Version),
		StartsAt:    strconv.Itoa(item.StartsAt),
		Active:      fmt.Sprintf("%v", item.Active),
		TaxCode:     text.Truncate(item.TaxCode, 120),
		SKU:         text.Truncate(item.SKU, 40),
		GraceDays:   strconv.Itoa(item.GraceDays),
		TitleText:   text.Truncate(item.Title, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalRebateRecordViews(items []*SeasonalRebateRecord) []*SeasonalRebateRecordView {
	views := []*SeasonalRebateRecordView{}
	for _, item := range items {
		views = append(views, ToSeasonalRebateRecordView(item))
	}
	return views
}

func SumSeasonalRebateRecordView(view *SeasonalRebateRecordView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedVersion) + float64(parsedStartsAt) + float64(parsedGraceDays), nil
}

// SeasonalRebateRecordWorkflow moves seasonal rebate records through their life cycle and keeps a journal of
// what it did.
type SeasonalRebateRecordWorkflow struct {
	Store     SeasonalRebateRecordStore
	Validator *SeasonalRebateRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SeasonalRebateRecordWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalRebateRecordWorkflow) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal rebate record %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalRebateRecordStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalRebateRecordWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal rebate record %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalRebateRecordStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalRebateRecordWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSeasonalRebateRecordWorkflow(store SeasonalRebateRecordStore, clockValue clock.Clock) *SeasonalRebateRecordWorkflow {
	return &SeasonalRebateRecordWorkflow{
		Store:     store,
		Validator: DefaultSeasonalRebateRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func SeasonalRebateRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifySeasonalRebateRecord names the band a seasonal rebate record score falls in.
func ClassifySeasonalRebateRecord(score float64) string {
	if score < 3.3 {
		return "medium"
	}
	if score < 46.8 {
		return "watch"
	}
	if score < 92.2 {
		return "low"
	}
	return "minimal"
}

func MergeSeasonalRebateRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SeasonalRebateRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
