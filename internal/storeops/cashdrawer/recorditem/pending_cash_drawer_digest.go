package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingCashDrawerDigestStatus where a pending cash drawer digest is in its life cycle.
type PendingCashDrawerDigestStatus string

const (
	PendingCashDrawerDigestStatusCreated   PendingCashDrawerDigestStatus = "created"
	PendingCashDrawerDigestStatusValidated PendingCashDrawerDigestStatus = "validated"
	PendingCashDrawerDigestStatusPublished PendingCashDrawerDigestStatus = "published"
	PendingCashDrawerDigestStatusRetired   PendingCashDrawerDigestStatus = "retired"
)

// PendingCashDrawerDigest is a pending cash drawer digest as the cash drawer team keeps it.
type PendingCashDrawerDigest struct {
	Code     string
	Label    string
	TaxCode  string
	Country  string
	Category string
	Revision int
	Aisle    string
	Minimum  float64
	StartsAt int
	Status   PendingCashDrawerDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingCashDrawerDigest) IsTerminal() bool {
	switch p.Status {
	case PendingCashDrawerDigestStatusRetired:
		return true
	}
	return false
}

func (p *PendingCashDrawerDigest) CanMoveTo(next PendingCashDrawerDigestStatus) bool {
	switch p.Status {
	case PendingCashDrawerDigestStatusCreated:
		return next == PendingCashDrawerDigestStatusRetired
	case PendingCashDrawerDigestStatusValidated:
		return next == PendingCashDrawerDigestStatusPublished
	case PendingCashDrawerDigestStatusPublished:
		return next == PendingCashDrawerDigestStatusRetired
	}
	return false
}

func (p *PendingCashDrawerDigest) MoveTo(next PendingCashDrawerDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending cash drawer digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	p.Revision += 1
	return nil
}

func (p *PendingCashDrawerDigest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PendingCashDrawerDigest) NetTotal() float64 {
	return math.Round((p.Minimum+float64(p.Revision))*100) / 100
}

func (p *PendingCashDrawerDigest) Copy() *PendingCashDrawerDigest {
	return &PendingCashDrawerDigest{
		Code:     p.Code,
		Label:    p.Label,
		TaxCode:  p.TaxCode,
		Country:  p.Country,
		Category: p.Category,
		Revision: p.Revision,
		Aisle:    p.Aisle,
		Minimum:  p.Minimum,
		StartsAt: p.StartsAt,
		Status:   p.Status,
	}
}

func (p *PendingCashDrawerDigest) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPendingCashDrawerDigest starts a pending cash drawer digest in status created.
func NewPendingCashDrawerDigest(code string, label string) *PendingCashDrawerDigest {
	return &PendingCashDrawerDigest{
		Code:     code,
		Label:    label,
		TaxCode:  "",
		Country:  "",
		Category: "",
		Revision: 0,
		Aisle:    "",
		Minimum:  0.0,
		StartsAt: 0,
		Status:   PendingCashDrawerDigestStatusCreated,
	}
}

// PendingCashDrawerDigestRule is a rule a pending cash drawer digest must pass. Check returns its problems,
// or none.
type PendingCashDrawerDigestRule interface {
	Check(item *PendingCashDrawerDigest) []string
}

type PendingCashDrawerDigestCountryLengthRule struct {
	MaxLength int
}

var _ PendingCashDrawerDigestRule = (*PendingCashDrawerDigestCountryLengthRule)(nil)

func (p *PendingCashDrawerDigestCountryLengthRule) Check(item *PendingCashDrawerDigest) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingCashDrawerDigestRequiredTaxCodeRule struct {
	Message string
}

var _ PendingCashDrawerDigestRule = (*PendingCashDrawerDigestRequiredTaxCodeRule)(nil)

func (p *PendingCashDrawerDigestRequiredTaxCodeRule) Check(item *PendingCashDrawerDigest) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCashDrawerDigestRequiredCountryRule struct {
	Message string
}

var _ PendingCashDrawerDigestRule = (*PendingCashDrawerDigestRequiredCountryRule)(nil)

func (p *PendingCashDrawerDigestRequiredCountryRule) Check(item *PendingCashDrawerDigest) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingCashDrawerDigestTaxCodeLengthRule struct {
	MaxLength int
}

var _ PendingCashDrawerDigestRule = (*PendingCashDrawerDigestTaxCodeLengthRule)(nil)

func (p *PendingCashDrawerDigestTaxCodeLengthRule) Check(item *PendingCashDrawerDigest) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingCashDrawerDigestCodeLengthRule struct {
	MaxLength int
}

var _ PendingCashDrawerDigestRule = (*PendingCashDrawerDigestCodeLengthRule)(nil)

func (p *PendingCashDrawerDigestCodeLengthRule) Check(item *PendingCashDrawerDigest) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingCashDrawerDigestLabelLengthRule struct {
	MaxLength int
}

var _ PendingCashDrawerDigestRule = (*PendingCashDrawerDigestLabelLengthRule)(nil)

func (p *PendingCashDrawerDigestLabelLengthRule) Check(item *PendingCashDrawerDigest) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingCashDrawerDigestValidator runs every rule of a pending cash drawer digest.
type PendingCashDrawerDigestValidator struct {
	Rules []PendingCashDrawerDigestRule
}

func (p *PendingCashDrawerDigestValidator) Validate(item *PendingCashDrawerDigest) []string {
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

func (p *PendingCashDrawerDigestValidator) RequireValid(item *PendingCashDrawerDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingCashDrawerDigestValidator) ValidateAll(items []*PendingCashDrawerDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingCashDrawerDigestValidator() *PendingCashDrawerDigestValidator {
	return &PendingCashDrawerDigestValidator{
		Rules: []PendingCashDrawerDigestRule{
			&PendingCashDrawerDigestCountryLengthRule{MaxLength: 120},
			&PendingCashDrawerDigestRequiredTaxCodeRule{Message: "pending cash drawer digest needs this field"},
			&PendingCashDrawerDigestRequiredCountryRule{Message: "pending cash drawer digest needs a value"},
			&PendingCashDrawerDigestTaxCodeLengthRule{MaxLength: 32},
			&PendingCashDrawerDigestCodeLengthRule{MaxLength: 16},
			&PendingCashDrawerDigestLabelLengthRule{MaxLength: 16},
		},
	}
}

// PendingCashDrawerDigestStore keeps pending cash drawer digests by code.
type PendingCashDrawerDigestStore interface {
	Find(code string) (*PendingCashDrawerDigest, bool)
	Save(item *PendingCashDrawerDigest)
	Remove(code string) bool
	List() []*PendingCashDrawerDigest
}

// MemoryPendingCashDrawerDigestStore keeps records in memory, in the order they were first saved.
type MemoryPendingCashDrawerDigestStore struct {
	Items map[string]*PendingCashDrawerDigest
	Order []string
}

var _ PendingCashDrawerDigestStore = (*MemoryPendingCashDrawerDigestStore)(nil)

func (m *MemoryPendingCashDrawerDigestStore) Find(code string) (*PendingCashDrawerDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingCashDrawerDigestStore) Save(item *PendingCashDrawerDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingCashDrawerDigestStore) Remove(code string) bool {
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

func (m *MemoryPendingCashDrawerDigestStore) List() []*PendingCashDrawerDigest {
	out := []*PendingCashDrawerDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingCashDrawerDigestStore() PendingCashDrawerDigestStore {
	return &MemoryPendingCashDrawerDigestStore{Items: map[string]*PendingCashDrawerDigest{}, Order: []string{}}
}

// CachedPendingCashDrawerDigestStore serves reads from a short-lived cache in front of another store.
type CachedPendingCashDrawerDigestStore struct {
	Inner  PendingCashDrawerDigestStore
	Cache  *cache.TTLCache[*PendingCashDrawerDigest]
	Hits   int
	Misses int
}

var _ PendingCashDrawerDigestStore = (*CachedPendingCashDrawerDigestStore)(nil)

func (c *CachedPendingCashDrawerDigestStore) Find(code string) (*PendingCashDrawerDigest, bool) {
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

func (c *CachedPendingCashDrawerDigestStore) Save(item *PendingCashDrawerDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingCashDrawerDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingCashDrawerDigestStore) List() []*PendingCashDrawerDigest {
	return c.Inner.List()
}

func NewCachedPendingCashDrawerDigestStore(inner PendingCashDrawerDigestStore, ttl int, clockValue clock.Clock) PendingCashDrawerDigestStore {
	return &CachedPendingCashDrawerDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingCashDrawerDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingCashDrawerDigestQuery selects pending cash drawer digests. Empty fields match all.
type PendingCashDrawerDigestQuery struct {
	Country     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PendingCashDrawerDigestQuery) Matches(item *PendingCashDrawerDigest) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingCashDrawerDigestQuery) Apply(items []*PendingCashDrawerDigest) []*PendingCashDrawerDigest {
	matched := collections.Filter(items, func(candidate *PendingCashDrawerDigest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingCashDrawerDigests(store PendingCashDrawerDigestStore, query *PendingCashDrawerDigestQuery) []*PendingCashDrawerDigest {
	return query.Apply(store.List())
}

// PendingCashDrawerDigestDesk moves pending cash drawer digests through their life cycle and keeps a journal
// of what it did.
type PendingCashDrawerDigestDesk struct {
	Store     PendingCashDrawerDigestStore
	Validator *PendingCashDrawerDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingCashDrawerDigestDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingCashDrawerDigestDesk) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending cash drawer digest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingCashDrawerDigestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PendingCashDrawerDigestDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending cash drawer digest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingCashDrawerDigestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PendingCashDrawerDigestDesk) Sweep(cutoff int) int {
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

func NewPendingCashDrawerDigestDesk(store PendingCashDrawerDigestStore, clockValue clock.Clock) *PendingCashDrawerDigestDesk {
	return &PendingCashDrawerDigestDesk{
		Store:     store,
		Validator: DefaultPendingCashDrawerDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PendingCashDrawerDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// PendingCashDrawerDigestBudgetFit counts how many amounts fit in a budget of 36370.0, in order.
func PendingCashDrawerDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36370.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingCashDrawerDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizePendingCashDrawerDigestCode puts a pending cash drawer digest code in its canonical PCDD- form.
func NormalizePendingCashDrawerDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PCDD-") {
		return clean
	}
	return fmt.Sprintf("PCDD-%v", strings.ReplaceAll(clean, " ", "-"))
}
