package mapping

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

// StylistDigestStatus where a stylist digest is in its life cycle.
type StylistDigestStatus string

const (
	StylistDigestStatusRequested StylistDigestStatus = "requested"
	StylistDigestStatusGranted   StylistDigestStatus = "granted"
	StylistDigestStatusRevoked   StylistDigestStatus = "revoked"
	StylistDigestStatusExpired   StylistDigestStatus = "expired"
)

// StylistDigest is one stylist digest, with what the planners need to act on it.
type StylistDigest struct {
	Code         string
	Label        string
	ContactEmail string
	Attributes   map[string]string
	SKU          string
	Unit         string
	PackSize     int
	Category     string
	Retries      int
	Brand        string
	Status       StylistDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistDigest) IsTerminal() bool {
	switch s.Status {
	case StylistDigestStatusExpired:
		return true
	}
	return false
}

func (s *StylistDigest) CanMoveTo(next StylistDigestStatus) bool {
	switch s.Status {
	case StylistDigestStatusRequested:
		return next == StylistDigestStatusRevoked || next == StylistDigestStatusExpired
	case StylistDigestStatusGranted:
		switch next {
		case StylistDigestStatusExpired:
			return true
		}
		return false
	case StylistDigestStatusRevoked:
		switch next {
		case StylistDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *StylistDigest) MoveTo(next StylistDigestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist digest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StylistDigest) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *StylistDigest) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StylistDigest) WeightedVolume() float64 {
	return math.Round((float64(s.Retries)-float64(s.PackSize))*100) / 100
}

func (s *StylistDigest) Copy() *StylistDigest {
	return &StylistDigest{
		Code:         s.Code,
		Label:        s.Label,
		ContactEmail: s.ContactEmail,
		Attributes:   s.Attributes,
		SKU:          s.SKU,
		Unit:         s.Unit,
		PackSize:     s.PackSize,
		Category:     s.Category,
		Retries:      s.Retries,
		Brand:        s.Brand,
		Status:       s.Status,
	}
}

func (s *StylistDigest) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewStylistDigest starts a stylist digest in status requested.
func NewStylistDigest(code string, label string) *StylistDigest {
	return &StylistDigest{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Attributes:   map[string]string{},
		SKU:          "",
		Unit:         "",
		PackSize:     0,
		Category:     "",
		Retries:      0,
		Brand:        "",
		Status:       StylistDigestStatusRequested,
	}
}

// StylistDigestRule is a rule a stylist digest must pass. Check returns its problems, or none.
type StylistDigestRule interface {
	Check(item *StylistDigest) []string
}

type StylistDigestContactEmailLengthRule struct {
	MaxLength int
}

var _ StylistDigestRule = (*StylistDigestContactEmailLengthRule)(nil)

func (s *StylistDigestContactEmailLengthRule) Check(item *StylistDigest) []string {
	size := len(item.ContactEmail)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StylistDigestRequiredCodeRule struct {
	Message string
}

var _ StylistDigestRule = (*StylistDigestRequiredCodeRule)(nil)

func (s *StylistDigestRequiredCodeRule) Check(item *StylistDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistDigestCodePrefixRule struct {
	Prefix string
}

var _ StylistDigestRule = (*StylistDigestCodePrefixRule)(nil)

func (s *StylistDigestCodePrefixRule) Check(item *StylistDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StylistDigestAllowedBrandRule struct {
	Allowed []string
}

var _ StylistDigestRule = (*StylistDigestAllowedBrandRule)(nil)

func (s *StylistDigestAllowedBrandRule) Check(item *StylistDigest) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is missing", item.Brand)}
	}
	return []string{}
}

type StylistDigestRequiredContactEmailRule struct {
	Message string
}

var _ StylistDigestRule = (*StylistDigestRequiredContactEmailRule)(nil)

func (s *StylistDigestRequiredContactEmailRule) Check(item *StylistDigest) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StylistDigestValidator runs every rule of a stylist digest.
type StylistDigestValidator struct {
	Rules []StylistDigestRule
}

func (s *StylistDigestValidator) Validate(item *StylistDigest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StylistDigestValidator) RequireValid(item *StylistDigest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistDigestValidator) ValidateAll(items []*StylistDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistDigestValidator() *StylistDigestValidator {
	return &StylistDigestValidator{
		Rules: []StylistDigestRule{
			&StylistDigestContactEmailLengthRule{MaxLength: 32},
			&StylistDigestRequiredCodeRule{Message: "stylist digest needs a value"},
			&StylistDigestCodePrefixRule{Prefix: "OPS"},
			&StylistDigestAllowedBrandRule{Allowed: []string{}},
			&StylistDigestRequiredContactEmailRule{Message: "stylist digest needs an entry"},
		},
	}
}

// StylistDigestStore keeps stylist digests by code.
type StylistDigestStore interface {
	Find(code string) (*StylistDigest, bool)
	Save(item *StylistDigest)
	Remove(code string) bool
	List() []*StylistDigest
}

// MemoryStylistDigestStore keeps records in memory, in the order they were first saved.
type MemoryStylistDigestStore struct {
	Items map[string]*StylistDigest
	Order []string
}

var _ StylistDigestStore = (*MemoryStylistDigestStore)(nil)

func (m *MemoryStylistDigestStore) Find(code string) (*StylistDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistDigestStore) Save(item *StylistDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistDigestStore) Remove(code string) bool {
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

func (m *MemoryStylistDigestStore) List() []*StylistDigest {
	out := []*StylistDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistDigestStore() StylistDigestStore {
	return &MemoryStylistDigestStore{Items: map[string]*StylistDigest{}, Order: []string{}}
}

// CachedStylistDigestStore serves reads from a short-lived cache in front of another store.
type CachedStylistDigestStore struct {
	Inner  StylistDigestStore
	Cache  *cache.TTLCache[*StylistDigest]
	Hits   int
	Misses int
}

var _ StylistDigestStore = (*CachedStylistDigestStore)(nil)

func (c *CachedStylistDigestStore) Find(code string) (*StylistDigest, bool) {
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

func (c *CachedStylistDigestStore) Save(item *StylistDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistDigestStore) List() []*StylistDigest {
	return c.Inner.List()
}

func NewCachedStylistDigestStore(inner StylistDigestStore, ttl int, clockValue clock.Clock) StylistDigestStore {
	return &CachedStylistDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistDigestQuery selects stylist digests. Empty fields match all.
type StylistDigestQuery struct {
	Unit        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *StylistDigestQuery) Matches(item *StylistDigest) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StylistDigestQuery) Apply(items []*StylistDigest) []*StylistDigest {
	matched := collections.Filter(items, func(candidate *StylistDigest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistDigests(store StylistDigestStore, query *StylistDigestQuery) []*StylistDigest {
	return query.Apply(store.List())
}

// StylistDigestView how screens and exports show a stylist digest.
type StylistDigestView struct {
	CodeText     string
	Label        string
	ContactEmail string
	SKU          string
	UnitText     string
	PackSizeText string
	Category     string
	Retries      string
	BrandText    string
	StatusLabel  string
}

func ToStylistDigestView(item *StylistDigest) *StylistDigestView {
	return &StylistDigestView{
		CodeText:     item.Code,
		Label:        item.Label,
		ContactEmail: item.ContactEmail,
		SKU:          item.SKU,
		UnitText:     item.Unit,
		PackSizeText: strconv.Itoa(item.PackSize),
		Category:     text.Truncate(item.Category, 64),
		Retries:      strconv.Itoa(item.Retries),
		BrandText:    item.Brand,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistDigestViews(items []*StylistDigest) []*StylistDigestView {
	views := []*StylistDigestView{}
	for _, item := range items {
		views = append(views, ToStylistDigestView(item))
	}
	return views
}

func SumStylistDigestView(view *StylistDigestView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedRetries), nil
}

// StylistDigestDesk moves stylist digests through their life cycle and keeps a journal of what it did.
type StylistDigestDesk struct {
	Store     StylistDigestStore
	Validator *StylistDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StylistDigestDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistDigestDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist digest %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistDigestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *StylistDigestDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist digest %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistDigestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *StylistDigestDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewStylistDigestDesk(store StylistDigestStore, clockValue clock.Clock) *StylistDigestDesk {
	return &StylistDigestDesk{
		Store:     store,
		Validator: DefaultStylistDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StylistDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeStylistDigestCode puts a stylist digest code in its canonical SD- form.
func NormalizeStylistDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SD-") {
		return clean
	}
	return fmt.Sprintf("SD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StylistDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
