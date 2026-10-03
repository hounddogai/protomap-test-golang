package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingRemittanceAgreementStatus where a pending remittance agreement is in its life cycle.
type PendingRemittanceAgreementStatus string

const (
	PendingRemittanceAgreementStatusRequested PendingRemittanceAgreementStatus = "requested"
	PendingRemittanceAgreementStatusGranted   PendingRemittanceAgreementStatus = "granted"
	PendingRemittanceAgreementStatusRevoked   PendingRemittanceAgreementStatus = "revoked"
	PendingRemittanceAgreementStatusExpired   PendingRemittanceAgreementStatus = "expired"
)

// PendingRemittanceAgreement is a pending remittance agreement. Its code is unique within a tenant.
type PendingRemittanceAgreement struct {
	Code     string
	Name     string
	Locale   string
	Weight   float64
	VendorID string
	Currency string
	Retries  int
	SKU      string
	Status   PendingRemittanceAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRemittanceAgreement) IsTerminal() bool {
	switch p.Status {
	case PendingRemittanceAgreementStatusExpired:
		return true
	}
	return false
}

func (p *PendingRemittanceAgreement) CanMoveTo(next PendingRemittanceAgreementStatus) bool {
	switch p.Status {
	case PendingRemittanceAgreementStatusRequested:
		return next == PendingRemittanceAgreementStatusGranted || next == PendingRemittanceAgreementStatusRevoked
	case PendingRemittanceAgreementStatusGranted:
		switch next {
		case PendingRemittanceAgreementStatusRevoked, PendingRemittanceAgreementStatusExpired:
			return true
		}
		return false
	case PendingRemittanceAgreementStatusRevoked:
		switch next {
		case PendingRemittanceAgreementStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingRemittanceAgreement) MoveTo(next PendingRemittanceAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending remittance agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingRemittanceAgreement) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PendingRemittanceAgreement) AdjustedLoad() float64 {
	return math.Round((float64(p.Retries)-p.Weight)*100) / 100
}

func (p *PendingRemittanceAgreement) Copy() *PendingRemittanceAgreement {
	return &PendingRemittanceAgreement{
		Code:     p.Code,
		Name:     p.Name,
		Locale:   p.Locale,
		Weight:   p.Weight,
		VendorID: p.VendorID,
		Currency: p.Currency,
		Retries:  p.Retries,
		SKU:      p.SKU,
		Status:   p.Status,
	}
}

func (p *PendingRemittanceAgreement) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPendingRemittanceAgreement starts a pending remittance agreement in status requested.
func NewPendingRemittanceAgreement(code string, name string) *PendingRemittanceAgreement {
	return &PendingRemittanceAgreement{
		Code:     code,
		Name:     name,
		Locale:   "",
		Weight:   0.0,
		VendorID: "",
		Currency: "",
		Retries:  0,
		SKU:      "",
		Status:   PendingRemittanceAgreementStatusRequested,
	}
}

// PendingRemittanceAgreementRule is a rule a pending remittance agreement must pass. Check returns its
// problems, or none.
type PendingRemittanceAgreementRule interface {
	Check(item *PendingRemittanceAgreement) []string
}

type PendingRemittanceAgreementCodePrefixRule struct {
	Prefix string
}

var _ PendingRemittanceAgreementRule = (*PendingRemittanceAgreementCodePrefixRule)(nil)

func (p *PendingRemittanceAgreementCodePrefixRule) Check(item *PendingRemittanceAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingRemittanceAgreementNameLengthRule struct {
	MaxLength int
}

var _ PendingRemittanceAgreementRule = (*PendingRemittanceAgreementNameLengthRule)(nil)

func (p *PendingRemittanceAgreementNameLengthRule) Check(item *PendingRemittanceAgreement) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRemittanceAgreementWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PendingRemittanceAgreementRule = (*PendingRemittanceAgreementWeightRangeRule)(nil)

func (p *PendingRemittanceAgreementWeightRangeRule) Check(item *PendingRemittanceAgreement) []string {
	value := item.Weight
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, p.Max))
	}
	return problems
}

type PendingRemittanceAgreementRequiredLocaleRule struct {
	Message string
}

var _ PendingRemittanceAgreementRule = (*PendingRemittanceAgreementRequiredLocaleRule)(nil)

func (p *PendingRemittanceAgreementRequiredLocaleRule) Check(item *PendingRemittanceAgreement) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingRemittanceAgreementValidator runs every rule of a pending remittance agreement.
type PendingRemittanceAgreementValidator struct {
	Rules []PendingRemittanceAgreementRule
}

func (p *PendingRemittanceAgreementValidator) Validate(item *PendingRemittanceAgreement) []string {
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

func (p *PendingRemittanceAgreementValidator) RequireValid(item *PendingRemittanceAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingRemittanceAgreementValidator) ValidateAll(items []*PendingRemittanceAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingRemittanceAgreementValidator() *PendingRemittanceAgreementValidator {
	return &PendingRemittanceAgreementValidator{
		Rules: []PendingRemittanceAgreementRule{
			&PendingRemittanceAgreementCodePrefixRule{Prefix: "REF"},
			&PendingRemittanceAgreementNameLengthRule{MaxLength: 64},
			&PendingRemittanceAgreementWeightRangeRule{Min: 2.6, Max: 3471.2},
			&PendingRemittanceAgreementRequiredLocaleRule{Message: "pending remittance agreement needs a value"},
		},
	}
}

// PendingRemittanceAgreementStore keeps pending remittance agreements by code.
type PendingRemittanceAgreementStore interface {
	Find(code string) (*PendingRemittanceAgreement, bool)
	Save(item *PendingRemittanceAgreement)
	Remove(code string) bool
	List() []*PendingRemittanceAgreement
}

// MemoryPendingRemittanceAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPendingRemittanceAgreementStore struct {
	Items map[string]*PendingRemittanceAgreement
	Order []string
}

var _ PendingRemittanceAgreementStore = (*MemoryPendingRemittanceAgreementStore)(nil)

func (m *MemoryPendingRemittanceAgreementStore) Find(code string) (*PendingRemittanceAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingRemittanceAgreementStore) Save(item *PendingRemittanceAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingRemittanceAgreementStore) Remove(code string) bool {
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

func (m *MemoryPendingRemittanceAgreementStore) List() []*PendingRemittanceAgreement {
	out := []*PendingRemittanceAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingRemittanceAgreementStore() PendingRemittanceAgreementStore {
	return &MemoryPendingRemittanceAgreementStore{
		Items: map[string]*PendingRemittanceAgreement{},
		Order: []string{},
	}
}

// CachedPendingRemittanceAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPendingRemittanceAgreementStore struct {
	Inner  PendingRemittanceAgreementStore
	Cache  *cache.TTLCache[*PendingRemittanceAgreement]
	Hits   int
	Misses int
}

var _ PendingRemittanceAgreementStore = (*CachedPendingRemittanceAgreementStore)(nil)

func (c *CachedPendingRemittanceAgreementStore) Find(code string) (*PendingRemittanceAgreement, bool) {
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

func (c *CachedPendingRemittanceAgreementStore) Save(item *PendingRemittanceAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingRemittanceAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingRemittanceAgreementStore) List() []*PendingRemittanceAgreement {
	return c.Inner.List()
}

func NewCachedPendingRemittanceAgreementStore(inner PendingRemittanceAgreementStore, ttl int, clockValue clock.Clock) PendingRemittanceAgreementStore {
	return &CachedPendingRemittanceAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingRemittanceAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingRemittanceAgreementQuery selects pending remittance agreements. Empty fields match all.
type PendingRemittanceAgreementQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PendingRemittanceAgreementQuery) Matches(item *PendingRemittanceAgreement) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingRemittanceAgreementQuery) Apply(items []*PendingRemittanceAgreement) []*PendingRemittanceAgreement {
	matched := collections.Filter(items, func(candidate *PendingRemittanceAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingRemittanceAgreements(store PendingRemittanceAgreementStore, query *PendingRemittanceAgreementQuery) []*PendingRemittanceAgreement {
	return query.Apply(store.List())
}

// PendingRemittanceAgreementView how screens and exports show a pending remittance agreement.
type PendingRemittanceAgreementView struct {
	CodeText    string
	Name        string
	Locale      string
	Weight      string
	VendorID    string
	Currency    string
	RetriesText string
	SKU         string
	StatusLabel string
}

func ToPendingRemittanceAgreementView(item *PendingRemittanceAgreement) *PendingRemittanceAgreementView {
	return &PendingRemittanceAgreementView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 80),
		Locale:      item.Locale,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		VendorID:    item.VendorID,
		Currency:    text.Truncate(item.Currency, 40),
		RetriesText: strconv.Itoa(item.Retries),
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRemittanceAgreementViews(items []*PendingRemittanceAgreement) []*PendingRemittanceAgreementView {
	views := []*PendingRemittanceAgreementView{}
	for _, item := range items {
		views = append(views, ToPendingRemittanceAgreementView(item))
	}
	return views
}

func SumPendingRemittanceAgreementView(view *PendingRemittanceAgreementView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedWeight + float64(parsedRetries), nil
}

// PendingRemittanceAgreementDesk moves pending remittance agreements through their life cycle and keeps a
// journal of what it did.
type PendingRemittanceAgreementDesk struct {
	Store     PendingRemittanceAgreementStore
	Validator *PendingRemittanceAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingRemittanceAgreementDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingRemittanceAgreementDesk) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending remittance agreement %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingRemittanceAgreementStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PendingRemittanceAgreementDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending remittance agreement %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingRemittanceAgreementStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PendingRemittanceAgreementDesk) Scan(cutoff int) int {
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

func NewPendingRemittanceAgreementDesk(store PendingRemittanceAgreementStore, clockValue clock.Clock) *PendingRemittanceAgreementDesk {
	return &PendingRemittanceAgreementDesk{
		Store:     store,
		Validator: DefaultPendingRemittanceAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergePendingRemittanceAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePendingRemittanceAgreement runs the default retry policy against a probe that succeeds late.
func ProbePendingRemittanceAgreement() int {
	policy := retry.DefaultPolicy("pending-remittance-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPendingRemittanceAgreement names the band a pending remittance agreement score falls in.
func ClassifyPendingRemittanceAgreement(score float64) string {
	if score < 3.0 {
		return "ok"
	}
	if score < 8.4 {
		return "minimal"
	}
	if score < 81.5 {
		return "high"
	}
	return "low"
}
