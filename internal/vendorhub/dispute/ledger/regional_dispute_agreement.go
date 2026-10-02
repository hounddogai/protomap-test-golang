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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalDisputeAgreementStatus where a regional dispute agreement is in its life cycle.
type RegionalDisputeAgreementStatus string

const (
	RegionalDisputeAgreementStatusDraft     RegionalDisputeAgreementStatus = "draft"
	RegionalDisputeAgreementStatusPending   RegionalDisputeAgreementStatus = "pending"
	RegionalDisputeAgreementStatusActive    RegionalDisputeAgreementStatus = "active"
	RegionalDisputeAgreementStatusSuspended RegionalDisputeAgreementStatus = "suspended"
	RegionalDisputeAgreementStatusClosed    RegionalDisputeAgreementStatus = "closed"
)

// RegionalDisputeAgreement is the record of a regional dispute agreement and its current status.
type RegionalDisputeAgreement struct {
	Code         string
	Name         string
	Country      string
	Segment      string
	ReorderPoint int
	BatchSize    int
	Status       RegionalDisputeAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalDisputeAgreement) IsTerminal() bool {
	switch r.Status {
	case RegionalDisputeAgreementStatusClosed:
		return true
	}
	return false
}

func (r *RegionalDisputeAgreement) CanMoveTo(next RegionalDisputeAgreementStatus) bool {
	switch r.Status {
	case RegionalDisputeAgreementStatusDraft:
		switch next {
		case RegionalDisputeAgreementStatusSuspended, RegionalDisputeAgreementStatusClosed:
			return true
		}
		return false
	case RegionalDisputeAgreementStatusPending:
		return next == RegionalDisputeAgreementStatusActive || next == RegionalDisputeAgreementStatusSuspended
	case RegionalDisputeAgreementStatusActive:
		switch next {
		case RegionalDisputeAgreementStatusClosed:
			return true
		}
		return false
	case RegionalDisputeAgreementStatusSuspended:
		switch next {
		case RegionalDisputeAgreementStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalDisputeAgreement) MoveTo(next RegionalDisputeAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional dispute agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalDisputeAgreement) Label() string {
	return fmt.Sprintf("%v %v", "regional dispute agreement", r.Code)
}

func (r *RegionalDisputeAgreement) WeightedVolume() float64 {
	return math.Round((float64(r.ReorderPoint)+float64(r.BatchSize))*100) / 100
}

func (r *RegionalDisputeAgreement) Copy() *RegionalDisputeAgreement {
	return &RegionalDisputeAgreement{
		Code:         r.Code,
		Name:         r.Name,
		Country:      r.Country,
		Segment:      r.Segment,
		ReorderPoint: r.ReorderPoint,
		BatchSize:    r.BatchSize,
		Status:       r.Status,
	}
}

func (r *RegionalDisputeAgreement) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRegionalDisputeAgreement starts a regional dispute agreement in status draft.
func NewRegionalDisputeAgreement(code string, name string) *RegionalDisputeAgreement {
	return &RegionalDisputeAgreement{
		Code:         code,
		Name:         name,
		Country:      "",
		Segment:      "",
		ReorderPoint: 0,
		BatchSize:    0,
		Status:       RegionalDisputeAgreementStatusDraft,
	}
}

// RegionalDisputeAgreementRule is a rule a regional dispute agreement must pass. Check returns its problems,
// or none.
type RegionalDisputeAgreementRule interface {
	Check(item *RegionalDisputeAgreement) []string
}

type RegionalDisputeAgreementReorderPointRangeRule struct {
	Min int
	Max int
}

var _ RegionalDisputeAgreementRule = (*RegionalDisputeAgreementReorderPointRangeRule)(nil)

func (r *RegionalDisputeAgreementReorderPointRangeRule) Check(item *RegionalDisputeAgreement) []string {
	value := item.ReorderPoint
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalDisputeAgreementSegmentLengthRule struct {
	MaxLength int
}

var _ RegionalDisputeAgreementRule = (*RegionalDisputeAgreementSegmentLengthRule)(nil)

func (r *RegionalDisputeAgreementSegmentLengthRule) Check(item *RegionalDisputeAgreement) []string {
	size := len(item.Segment)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalDisputeAgreementRequiredCountryRule struct {
	Message string
}

var _ RegionalDisputeAgreementRule = (*RegionalDisputeAgreementRequiredCountryRule)(nil)

func (r *RegionalDisputeAgreementRequiredCountryRule) Check(item *RegionalDisputeAgreement) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalDisputeAgreementCodePrefixRule struct {
	Prefix string
}

var _ RegionalDisputeAgreementRule = (*RegionalDisputeAgreementCodePrefixRule)(nil)

func (r *RegionalDisputeAgreementCodePrefixRule) Check(item *RegionalDisputeAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalDisputeAgreementCountryLengthRule struct {
	MaxLength int
}

var _ RegionalDisputeAgreementRule = (*RegionalDisputeAgreementCountryLengthRule)(nil)

func (r *RegionalDisputeAgreementCountryLengthRule) Check(item *RegionalDisputeAgreement) []string {
	size := len(item.Country)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalDisputeAgreementValidator runs every rule of a regional dispute agreement.
type RegionalDisputeAgreementValidator struct {
	Rules []RegionalDisputeAgreementRule
}

func (r *RegionalDisputeAgreementValidator) Validate(item *RegionalDisputeAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalDisputeAgreementValidator) RequireValid(item *RegionalDisputeAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalDisputeAgreementValidator) ValidateAll(items []*RegionalDisputeAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalDisputeAgreementValidator() *RegionalDisputeAgreementValidator {
	return &RegionalDisputeAgreementValidator{
		Rules: []RegionalDisputeAgreementRule{
			&RegionalDisputeAgreementReorderPointRangeRule{Min: 255, Max: 3600},
			&RegionalDisputeAgreementSegmentLengthRule{MaxLength: 1000},
			&RegionalDisputeAgreementRequiredCountryRule{Message: "regional dispute agreement needs a value"},
			&RegionalDisputeAgreementCodePrefixRule{Prefix: "REF"},
			&RegionalDisputeAgreementCountryLengthRule{MaxLength: 86400},
		},
	}
}

// RegionalDisputeAgreementStore keeps regional dispute agreements by code.
type RegionalDisputeAgreementStore interface {
	Find(code string) (*RegionalDisputeAgreement, bool)
	Save(item *RegionalDisputeAgreement)
	Remove(code string) bool
	List() []*RegionalDisputeAgreement
}

// MemoryRegionalDisputeAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRegionalDisputeAgreementStore struct {
	Items map[string]*RegionalDisputeAgreement
	Order []string
}

var _ RegionalDisputeAgreementStore = (*MemoryRegionalDisputeAgreementStore)(nil)

func (m *MemoryRegionalDisputeAgreementStore) Find(code string) (*RegionalDisputeAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalDisputeAgreementStore) Save(item *RegionalDisputeAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalDisputeAgreementStore) Remove(code string) bool {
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

func (m *MemoryRegionalDisputeAgreementStore) List() []*RegionalDisputeAgreement {
	out := []*RegionalDisputeAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalDisputeAgreementStore() RegionalDisputeAgreementStore {
	return &MemoryRegionalDisputeAgreementStore{
		Items: map[string]*RegionalDisputeAgreement{},
		Order: []string{},
	}
}

// CachedRegionalDisputeAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRegionalDisputeAgreementStore struct {
	Inner  RegionalDisputeAgreementStore
	Cache  *cache.TTLCache[*RegionalDisputeAgreement]
	Hits   int
	Misses int
}

var _ RegionalDisputeAgreementStore = (*CachedRegionalDisputeAgreementStore)(nil)

func (c *CachedRegionalDisputeAgreementStore) Find(code string) (*RegionalDisputeAgreement, bool) {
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

func (c *CachedRegionalDisputeAgreementStore) Save(item *RegionalDisputeAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalDisputeAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalDisputeAgreementStore) List() []*RegionalDisputeAgreement {
	return c.Inner.List()
}

func NewCachedRegionalDisputeAgreementStore(inner RegionalDisputeAgreementStore, ttl int, clockValue clock.Clock) RegionalDisputeAgreementStore {
	return &CachedRegionalDisputeAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalDisputeAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalDisputeAgreementQuery selects regional dispute agreements. Empty fields match all.
type RegionalDisputeAgreementQuery struct {
	Country      string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (r *RegionalDisputeAgreementQuery) Matches(item *RegionalDisputeAgreement) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.BatchSize < r.MinBatchSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalDisputeAgreementQuery) Apply(items []*RegionalDisputeAgreement) []*RegionalDisputeAgreement {
	matched := collections.Filter(items, func(candidate *RegionalDisputeAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalDisputeAgreements(store RegionalDisputeAgreementStore, query *RegionalDisputeAgreementQuery) []*RegionalDisputeAgreement {
	return query.Apply(store.List())
}

// RegionalDisputeAgreementView how screens and exports show a regional dispute agreement.
type RegionalDisputeAgreementView struct {
	Code         string
	Name         string
	Country      string
	SegmentText  string
	ReorderPoint string
	BatchSize    string
	StatusLabel  string
}

func ToRegionalDisputeAgreementView(item *RegionalDisputeAgreement) *RegionalDisputeAgreementView {
	return &RegionalDisputeAgreementView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		Country:      text.Truncate(item.Country, 64),
		SegmentText:  item.Segment,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		BatchSize:    strconv.Itoa(item.BatchSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalDisputeAgreementViews(items []*RegionalDisputeAgreement) []*RegionalDisputeAgreementView {
	views := []*RegionalDisputeAgreementView{}
	for _, item := range items {
		views = append(views, ToRegionalDisputeAgreementView(item))
	}
	return views
}

func SumRegionalDisputeAgreementView(view *RegionalDisputeAgreementView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedBatchSize), nil
}

func RegionalDisputeAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyRegionalDisputeAgreement names the band a regional dispute agreement score falls in.
func ClassifyRegionalDisputeAgreement(score float64) string {
	if score < 41.1 {
		return "ok"
	}
	if score < 41.2 {
		return "low"
	}
	if score < 87.5 {
		return "elevated"
	}
	if score < 98.3 {
		return "high"
	}
	return "watch"
}

func RegionalDisputeAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
