package template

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

// PriceZoneAuditStatus where a price zone audit is in its life cycle.
type PriceZoneAuditStatus string

const (
	PriceZoneAuditStatusProposed  PriceZoneAuditStatus = "proposed"
	PriceZoneAuditStatusApproved  PriceZoneAuditStatus = "approved"
	PriceZoneAuditStatusRejected  PriceZoneAuditStatus = "rejected"
	PriceZoneAuditStatusWithdrawn PriceZoneAuditStatus = "withdrawn"
)

// PriceZoneAudit is one price zone audit, with what the planners need to act on it.
type PriceZoneAudit struct {
	Code     string
	Title    string
	Archived bool
	OwnerID  string
	Summary  string
	Quantity int
	Status   PriceZoneAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneAudit) IsTerminal() bool {
	switch p.Status {
	case PriceZoneAuditStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceZoneAudit) CanMoveTo(next PriceZoneAuditStatus) bool {
	switch p.Status {
	case PriceZoneAuditStatusProposed:
		switch next {
		case PriceZoneAuditStatusRejected:
			return true
		}
		return false
	case PriceZoneAuditStatusApproved:
		switch next {
		case PriceZoneAuditStatusWithdrawn:
			return true
		}
		return false
	case PriceZoneAuditStatusRejected:
		return next == PriceZoneAuditStatusWithdrawn
	}
	return false
}

func (p *PriceZoneAudit) MoveTo(next PriceZoneAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneAudit) Label() string {
	return fmt.Sprintf("%v %v", "price zone audit", p.Code)
}

func (p *PriceZoneAudit) MeasuredValue() float64 {
	return float64(p.Quantity)
}

func (p *PriceZoneAudit) Copy() *PriceZoneAudit {
	return &PriceZoneAudit{
		Code:     p.Code,
		Title:    p.Title,
		Archived: p.Archived,
		OwnerID:  p.OwnerID,
		Summary:  p.Summary,
		Quantity: p.Quantity,
		Status:   p.Status,
	}
}

func (p *PriceZoneAudit) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceZoneAudit starts a price zone audit in status proposed.
func NewPriceZoneAudit(code string, title string) *PriceZoneAudit {
	return &PriceZoneAudit{
		Code:     code,
		Title:    title,
		Archived: false,
		OwnerID:  "",
		Summary:  "",
		Quantity: 0,
		Status:   PriceZoneAuditStatusProposed,
	}
}

// PriceZoneAuditRule is a rule a price zone audit must pass. Check returns its problems, or none.
type PriceZoneAuditRule interface {
	Check(item *PriceZoneAudit) []string
}

type PriceZoneAuditCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneAuditRule = (*PriceZoneAuditCodeLengthRule)(nil)

func (p *PriceZoneAuditCodeLengthRule) Check(item *PriceZoneAudit) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneAuditSummaryLengthRule struct {
	MaxLength int
}

var _ PriceZoneAuditRule = (*PriceZoneAuditSummaryLengthRule)(nil)

func (p *PriceZoneAuditSummaryLengthRule) Check(item *PriceZoneAudit) []string {
	size := len(item.Summary)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneAuditRequiredTitleRule struct {
	Message string
}

var _ PriceZoneAuditRule = (*PriceZoneAuditRequiredTitleRule)(nil)

func (p *PriceZoneAuditRequiredTitleRule) Check(item *PriceZoneAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneAuditOwnerIDLengthRule struct {
	MaxLength int
}

var _ PriceZoneAuditRule = (*PriceZoneAuditOwnerIDLengthRule)(nil)

func (p *PriceZoneAuditOwnerIDLengthRule) Check(item *PriceZoneAudit) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneAuditQuantityRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneAuditRule = (*PriceZoneAuditQuantityRangeRule)(nil)

func (p *PriceZoneAuditQuantityRangeRule) Check(item *PriceZoneAudit) []string {
	value := item.Quantity
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, p.Max))
	}
	return problems
}

// PriceZoneAuditValidator runs every rule of a price zone audit.
type PriceZoneAuditValidator struct {
	Rules []PriceZoneAuditRule
}

func (p *PriceZoneAuditValidator) Validate(item *PriceZoneAudit) []string {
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

func (p *PriceZoneAuditValidator) RequireValid(item *PriceZoneAudit) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneAuditValidator) ValidateAll(items []*PriceZoneAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneAuditValidator() *PriceZoneAuditValidator {
	return &PriceZoneAuditValidator{
		Rules: []PriceZoneAuditRule{
			&PriceZoneAuditCodeLengthRule{MaxLength: 255},
			&PriceZoneAuditSummaryLengthRule{MaxLength: 80},
			&PriceZoneAuditRequiredTitleRule{Message: "price zone audit needs a value"},
			&PriceZoneAuditOwnerIDLengthRule{MaxLength: 80},
			&PriceZoneAuditQuantityRangeRule{Min: 255, Max: 1000},
		},
	}
}

// PriceZoneAuditStore keeps price zone audits by code.
type PriceZoneAuditStore interface {
	Find(code string) (*PriceZoneAudit, bool)
	Save(item *PriceZoneAudit)
	Remove(code string) bool
	List() []*PriceZoneAudit
}

// MemoryPriceZoneAuditStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneAuditStore struct {
	Items map[string]*PriceZoneAudit
	Order []string
}

var _ PriceZoneAuditStore = (*MemoryPriceZoneAuditStore)(nil)

func (m *MemoryPriceZoneAuditStore) Find(code string) (*PriceZoneAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneAuditStore) Save(item *PriceZoneAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneAuditStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneAuditStore) List() []*PriceZoneAudit {
	out := []*PriceZoneAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneAuditStore() PriceZoneAuditStore {
	return &MemoryPriceZoneAuditStore{Items: map[string]*PriceZoneAudit{}, Order: []string{}}
}

// CachedPriceZoneAuditStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneAuditStore struct {
	Inner  PriceZoneAuditStore
	Cache  *cache.TTLCache[*PriceZoneAudit]
	Hits   int
	Misses int
}

var _ PriceZoneAuditStore = (*CachedPriceZoneAuditStore)(nil)

func (c *CachedPriceZoneAuditStore) Find(code string) (*PriceZoneAudit, bool) {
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

func (c *CachedPriceZoneAuditStore) Save(item *PriceZoneAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneAuditStore) List() []*PriceZoneAudit {
	return c.Inner.List()
}

func NewCachedPriceZoneAuditStore(inner PriceZoneAuditStore, ttl int, clockValue clock.Clock) PriceZoneAuditStore {
	return &CachedPriceZoneAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneAuditQuery selects price zone audits. Empty fields match all.
type PriceZoneAuditQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PriceZoneAuditQuery) Matches(item *PriceZoneAudit) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneAuditQuery) Apply(items []*PriceZoneAudit) []*PriceZoneAudit {
	matched := collections.Filter(items, func(candidate *PriceZoneAudit) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneAudits(store PriceZoneAuditStore, query *PriceZoneAuditQuery) []*PriceZoneAudit {
	return query.Apply(store.List())
}

// PriceZoneAuditView how screens and exports show a price zone audit.
type PriceZoneAuditView struct {
	Code         string
	Title        string
	Archived     string
	OwnerID      string
	Summary      string
	QuantityText string
	StatusLabel  string
}

func ToPriceZoneAuditView(item *PriceZoneAudit) *PriceZoneAuditView {
	return &PriceZoneAuditView{
		Code:         text.Truncate(item.Code, 64),
		Title:        text.Truncate(item.Title, 40),
		Archived:     fmt.Sprintf("%v", item.Archived),
		OwnerID:      text.Truncate(item.OwnerID, 120),
		Summary:      item.Summary,
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneAuditViews(items []*PriceZoneAudit) []*PriceZoneAuditView {
	views := []*PriceZoneAuditView{}
	for _, item := range items {
		views = append(views, ToPriceZoneAuditView(item))
	}
	return views
}

func SumPriceZoneAuditView(view *PriceZoneAuditView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

func MergePriceZoneAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceZoneAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.86
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PriceZoneAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
