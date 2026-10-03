package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackRecordStatus where a chargeback record is in its life cycle.
type ChargebackRecordStatus string

const (
	ChargebackRecordStatusOpen     ChargebackRecordStatus = "open"
	ChargebackRecordStatusInReview ChargebackRecordStatus = "in_review"
	ChargebackRecordStatusResolved ChargebackRecordStatus = "resolved"
	ChargebackRecordStatusReopened ChargebackRecordStatus = "reopened"
	ChargebackRecordStatusArchived ChargebackRecordStatus = "archived"
)

// ChargebackRecord is one chargeback record, with what the planners need to act on it.
type ChargebackRecord struct {
	Code      string
	Title     string
	UpdatedAt int
	Sequence  int
	PackSize  int
	Status    ChargebackRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackRecord) IsTerminal() bool {
	switch c.Status {
	case ChargebackRecordStatusArchived:
		return true
	}
	return false
}

func (c *ChargebackRecord) CanMoveTo(next ChargebackRecordStatus) bool {
	switch c.Status {
	case ChargebackRecordStatusOpen:
		switch next {
		case ChargebackRecordStatusResolved, ChargebackRecordStatusReopened:
			return true
		}
		return false
	case ChargebackRecordStatusInReview:
		return next == ChargebackRecordStatusReopened || next == ChargebackRecordStatusArchived
	case ChargebackRecordStatusResolved:
		return next == ChargebackRecordStatusReopened || next == ChargebackRecordStatusArchived
	case ChargebackRecordStatusReopened:
		return next == ChargebackRecordStatusArchived
	}
	return false
}

func (c *ChargebackRecord) MoveTo(next ChargebackRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackRecord) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *ChargebackRecord) AdjustedExposure() float64 {
	return math.Round((float64(c.Sequence)+float64(c.PackSize))*100) / 100
}

func (c *ChargebackRecord) Copy() *ChargebackRecord {
	return &ChargebackRecord{
		Code:      c.Code,
		Title:     c.Title,
		UpdatedAt: c.UpdatedAt,
		Sequence:  c.Sequence,
		PackSize:  c.PackSize,
		Status:    c.Status,
	}
}

func (c *ChargebackRecord) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChargebackRecord starts a chargeback record in status open.
func NewChargebackRecord(code string, title string) *ChargebackRecord {
	return &ChargebackRecord{
		Code:      code,
		Title:     title,
		UpdatedAt: 0,
		Sequence:  0,
		PackSize:  0,
		Status:    ChargebackRecordStatusOpen,
	}
}

// ChargebackRecordRule is a rule a chargeback record must pass. Check returns its problems, or none.
type ChargebackRecordRule interface {
	Check(item *ChargebackRecord) []string
}

type ChargebackRecordRequiredCodeRule struct {
	Message string
}

var _ ChargebackRecordRule = (*ChargebackRecordRequiredCodeRule)(nil)

func (c *ChargebackRecordRequiredCodeRule) Check(item *ChargebackRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackRecordAllowedTitleRule struct {
	Allowed []string
}

var _ ChargebackRecordRule = (*ChargebackRecordAllowedTitleRule)(nil)

func (c *ChargebackRecordAllowedTitleRule) Check(item *ChargebackRecord) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is unknown", item.Title)}
	}
	return []string{}
}

type ChargebackRecordCodePrefixRule struct {
	Prefix string
}

var _ ChargebackRecordRule = (*ChargebackRecordCodePrefixRule)(nil)

func (c *ChargebackRecordCodePrefixRule) Check(item *ChargebackRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackRecordTitleLengthRule struct {
	MaxLength int
}

var _ ChargebackRecordRule = (*ChargebackRecordTitleLengthRule)(nil)

func (c *ChargebackRecordTitleLengthRule) Check(item *ChargebackRecord) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackRecordRequiredTitleRule struct {
	Message string
}

var _ ChargebackRecordRule = (*ChargebackRecordRequiredTitleRule)(nil)

func (c *ChargebackRecordRequiredTitleRule) Check(item *ChargebackRecord) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChargebackRecordValidator runs every rule of a chargeback record.
type ChargebackRecordValidator struct {
	Rules []ChargebackRecordRule
}

func (c *ChargebackRecordValidator) Validate(item *ChargebackRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackRecordValidator) RequireValid(item *ChargebackRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackRecordValidator) ValidateAll(items []*ChargebackRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackRecordValidator() *ChargebackRecordValidator {
	return &ChargebackRecordValidator{
		Rules: []ChargebackRecordRule{
			&ChargebackRecordRequiredCodeRule{Message: "chargeback record needs this field"},
			&ChargebackRecordAllowedTitleRule{Allowed: []string{"lenient", "fallback", "scheduled"}},
			&ChargebackRecordCodePrefixRule{Prefix: "Q"},
			&ChargebackRecordTitleLengthRule{MaxLength: 16},
			&ChargebackRecordRequiredTitleRule{Message: "chargeback record needs an entry"},
		},
	}
}

// ChargebackRecordStore keeps chargeback records by code.
type ChargebackRecordStore interface {
	Find(code string) (*ChargebackRecord, bool)
	Save(item *ChargebackRecord)
	Remove(code string) bool
	List() []*ChargebackRecord
}

// MemoryChargebackRecordStore keeps records in memory, in the order they were first saved.
type MemoryChargebackRecordStore struct {
	Items map[string]*ChargebackRecord
	Order []string
}

var _ ChargebackRecordStore = (*MemoryChargebackRecordStore)(nil)

func (m *MemoryChargebackRecordStore) Find(code string) (*ChargebackRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackRecordStore) Save(item *ChargebackRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackRecordStore) Remove(code string) bool {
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

func (m *MemoryChargebackRecordStore) List() []*ChargebackRecord {
	out := []*ChargebackRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackRecordStore() ChargebackRecordStore {
	return &MemoryChargebackRecordStore{Items: map[string]*ChargebackRecord{}, Order: []string{}}
}

// CachedChargebackRecordStore serves reads from a short-lived cache in front of another store.
type CachedChargebackRecordStore struct {
	Inner  ChargebackRecordStore
	Cache  *cache.TTLCache[*ChargebackRecord]
	Hits   int
	Misses int
}

var _ ChargebackRecordStore = (*CachedChargebackRecordStore)(nil)

func (c *CachedChargebackRecordStore) Find(code string) (*ChargebackRecord, bool) {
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

func (c *CachedChargebackRecordStore) Save(item *ChargebackRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackRecordStore) List() []*ChargebackRecord {
	return c.Inner.List()
}

func NewCachedChargebackRecordStore(inner ChargebackRecordStore, ttl int, clockValue clock.Clock) ChargebackRecordStore {
	return &CachedChargebackRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackRecordQuery selects chargeback records. Empty fields match all.
type ChargebackRecordQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *ChargebackRecordQuery) Matches(item *ChargebackRecord) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackRecordQuery) Apply(items []*ChargebackRecord) []*ChargebackRecord {
	matched := collections.Filter(items, func(candidate *ChargebackRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackRecords(store ChargebackRecordStore, query *ChargebackRecordQuery) []*ChargebackRecord {
	return query.Apply(store.List())
}

// ChargebackRecordView how screens and exports show a chargeback record.
type ChargebackRecordView struct {
	Code          string
	Title         string
	UpdatedAtText string
	SequenceText  string
	PackSize      string
	StatusLabel   string
}

func ToChargebackRecordView(item *ChargebackRecord) *ChargebackRecordView {
	return &ChargebackRecordView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 120),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		SequenceText:  strconv.Itoa(item.Sequence),
		PackSize:      strconv.Itoa(item.PackSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackRecordViews(items []*ChargebackRecord) []*ChargebackRecordView {
	views := []*ChargebackRecordView{}
	for _, item := range items {
		views = append(views, ToChargebackRecordView(item))
	}
	return views
}

func SumChargebackRecordView(view *ChargebackRecordView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedSequence) + float64(parsedPackSize), nil
}

func ChargebackRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeChargebackRecordCode puts a chargeback record code in its canonical CR- form.
func NormalizeChargebackRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}
