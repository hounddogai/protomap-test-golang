package slot

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferExceptionStatus where a transfer exception is in its life cycle.
type TransferExceptionStatus string

const (
	TransferExceptionStatusProposed  TransferExceptionStatus = "proposed"
	TransferExceptionStatusApproved  TransferExceptionStatus = "approved"
	TransferExceptionStatusRejected  TransferExceptionStatus = "rejected"
	TransferExceptionStatusWithdrawn TransferExceptionStatus = "withdrawn"
)

// TransferException is a transfer exception as the transfer team keeps it.
type TransferException struct {
	Code      string
	Name      string
	Region    string
	ExpiresAt int
	Country   string
	Aisle     string
	Revision  int
	Retries   int
	Cost      float64
	Status    TransferExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (te *TransferException) IsTerminal() bool {
	switch te.Status {
	case TransferExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (te *TransferException) CanMoveTo(next TransferExceptionStatus) bool {
	switch te.Status {
	case TransferExceptionStatusProposed:
		return next == TransferExceptionStatusApproved || next == TransferExceptionStatusRejected
	case TransferExceptionStatusApproved:
		switch next {
		case TransferExceptionStatusRejected, TransferExceptionStatusWithdrawn:
			return true
		}
		return false
	case TransferExceptionStatusRejected:
		return next == TransferExceptionStatusWithdrawn
	}
	return false
}

func (te *TransferException) MoveTo(next TransferExceptionStatus) error {
	if !te.CanMoveTo(next) {
		return fmt.Errorf("transfer exception %v cannot move from %v to %v", te.Code, te.Status, next)
	}
	te.Status = next
	te.ExpiresAt = int(time.Now().Unix())
	te.Revision += 1
	return nil
}

func (te *TransferException) Label() string {
	return fmt.Sprintf("%v: %v", te.Code, te.Name)
}

func (te *TransferException) WeightedVolume() float64 {
	return math.Round((float64(te.Revision)-te.Cost)*100) / 100
}

func (te *TransferException) Copy() *TransferException {
	return &TransferException{
		Code:      te.Code,
		Name:      te.Name,
		Region:    te.Region,
		ExpiresAt: te.ExpiresAt,
		Country:   te.Country,
		Aisle:     te.Aisle,
		Revision:  te.Revision,
		Retries:   te.Retries,
		Cost:      te.Cost,
		Status:    te.Status,
	}
}

func (te *TransferException) GroupKey() string {
	return text.Normalize(te.Region)
}

// NewTransferException starts a transfer exception in status proposed.
func NewTransferException(code string, name string) *TransferException {
	return &TransferException{
		Code:      code,
		Name:      name,
		Region:    "",
		ExpiresAt: 0,
		Country:   "",
		Aisle:     "",
		Revision:  0,
		Retries:   0,
		Cost:      0.0,
		Status:    TransferExceptionStatusProposed,
	}
}

// TransferExceptionRule is a rule a transfer exception must pass. Check returns its problems, or none.
type TransferExceptionRule interface {
	Check(item *TransferException) []string
}

type TransferExceptionRequiredNameRule struct {
	Message string
}

var _ TransferExceptionRule = (*TransferExceptionRequiredNameRule)(nil)

func (ternr *TransferExceptionRequiredNameRule) Check(item *TransferException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{ternr.Message}
	}
	return []string{}
}

type TransferExceptionAllowedNameRule struct {
	Allowed []string
}

var _ TransferExceptionRule = (*TransferExceptionAllowedNameRule)(nil)

func (teanr *TransferExceptionAllowedNameRule) Check(item *TransferException) []string {
	if len(teanr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(teanr.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is above maximum", item.Name)}
	}
	return []string{}
}

type TransferExceptionCodePrefixRule struct {
	Prefix string
}

var _ TransferExceptionRule = (*TransferExceptionCodePrefixRule)(nil)

func (tecpr *TransferExceptionCodePrefixRule) Check(item *TransferException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tecpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tecpr.Prefix)}
	}
	return []string{}
}

type TransferExceptionRequiredCountryRule struct {
	Message string
}

var _ TransferExceptionRule = (*TransferExceptionRequiredCountryRule)(nil)

func (tercr *TransferExceptionRequiredCountryRule) Check(item *TransferException) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{tercr.Message}
	}
	return []string{}
}

type TransferExceptionExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ TransferExceptionRule = (*TransferExceptionExpiresAtRangeRule)(nil)

func (teearr *TransferExceptionExpiresAtRangeRule) Check(item *TransferException) []string {
	value := item.ExpiresAt
	if value < teearr.Min || value > teearr.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, teearr.Min, teearr.Max)}
	}
	return []string{}
}

// TransferExceptionValidator runs every rule of a transfer exception.
type TransferExceptionValidator struct {
	Rules []TransferExceptionRule
}

func (tev *TransferExceptionValidator) Validate(item *TransferException) []string {
	problems := []string{}
	for _, rule := range tev.Rules {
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

func (tev *TransferExceptionValidator) RequireValid(item *TransferException) error {
	problems := tev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tev *TransferExceptionValidator) ValidateAll(items []*TransferException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferExceptionValidator() *TransferExceptionValidator {
	return &TransferExceptionValidator{
		Rules: []TransferExceptionRule{
			&TransferExceptionRequiredNameRule{Message: "transfer exception needs a value"},
			&TransferExceptionAllowedNameRule{Allowed: []string{}},
			&TransferExceptionCodePrefixRule{Prefix: "REF"},
			&TransferExceptionRequiredCountryRule{Message: "transfer exception needs this field"},
			&TransferExceptionExpiresAtRangeRule{Min: 32, Max: 64},
		},
	}
}

// TransferExceptionStore keeps transfer exceptions by code.
type TransferExceptionStore interface {
	Find(code string) (*TransferException, bool)
	Save(item *TransferException)
	Remove(code string) bool
	List() []*TransferException
}

// MemoryTransferExceptionStore keeps records in memory, in the order they were first saved.
type MemoryTransferExceptionStore struct {
	Items map[string]*TransferException
	Order []string
}

var _ TransferExceptionStore = (*MemoryTransferExceptionStore)(nil)

func (m *MemoryTransferExceptionStore) Find(code string) (*TransferException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferExceptionStore) Save(item *TransferException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferExceptionStore) Remove(code string) bool {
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

func (m *MemoryTransferExceptionStore) List() []*TransferException {
	out := []*TransferException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferExceptionStore() TransferExceptionStore {
	return &MemoryTransferExceptionStore{Items: map[string]*TransferException{}, Order: []string{}}
}

// CachedTransferExceptionStore serves reads from a short-lived cache in front of another store.
type CachedTransferExceptionStore struct {
	Inner  TransferExceptionStore
	Cache  *cache.TTLCache[*TransferException]
	Hits   int
	Misses int
}

var _ TransferExceptionStore = (*CachedTransferExceptionStore)(nil)

func (c *CachedTransferExceptionStore) Find(code string) (*TransferException, bool) {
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

func (c *CachedTransferExceptionStore) Save(item *TransferException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferExceptionStore) List() []*TransferException {
	return c.Inner.List()
}

func NewCachedTransferExceptionStore(inner TransferExceptionStore, ttl int, clockValue clock.Clock) TransferExceptionStore {
	return &CachedTransferExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferExceptionQuery selects transfer exceptions. Empty fields match all.
type TransferExceptionQuery struct {
	Region   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (teq *TransferExceptionQuery) Matches(item *TransferException) bool {
	if teq.Region != "" && text.Normalize(item.Region) != text.Normalize(teq.Region) {
		return false
	}
	if item.Cost < teq.MinCost {
		return false
	}
	if len(teq.Statuses) > 0 && !slices.Contains(teq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (teq *TransferExceptionQuery) Apply(items []*TransferException) []*TransferException {
	matched := collections.Filter(items, func(candidate *TransferException) bool { return teq.Matches(candidate) })
	if teq.Limit > 0 && len(matched) > teq.Limit {
		return collections.Take(matched, teq.Limit)
	}
	return matched
}

func FindTransferExceptions(store TransferExceptionStore, query *TransferExceptionQuery) []*TransferException {
	return query.Apply(store.List())
}

// TransferExceptionStep is one step of the transfer exception calculation.
type TransferExceptionStep interface {
	Describe() string
	Adjust(item *TransferException, value float64) float64
}

type PercentTransferExceptionAdjuster struct {
	Percent float64
}

var _ TransferExceptionStep = (*PercentTransferExceptionAdjuster)(nil)

func (p *PercentTransferExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferExceptionAdjuster) Adjust(item *TransferException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredTransferExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferExceptionStep = (*TieredTransferExceptionAdjuster)(nil)

func (ttea *TieredTransferExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttea.Bounds))
}

func (ttea *TieredTransferExceptionAdjuster) Adjust(item *TransferException, value float64) float64 {
	for index := range len(ttea.Bounds) {
		if value <= ttea.Bounds[index] && index < len(ttea.Rates) {
			return value * ttea.Rates[index]
		}
	}
	return value
}

type FlaggedTransferExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferExceptionStep = (*FlaggedTransferExceptionAdjuster)(nil)

func (f *FlaggedTransferExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferExceptionAdjuster) Adjust(item *TransferException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingTransferExceptionAdjuster struct {
	Step float64
}

var _ TransferExceptionStep = (*RoundingTransferExceptionAdjuster)(nil)

func (r *RoundingTransferExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferExceptionAdjuster) Adjust(item *TransferException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TransferExceptionEngine runs the transfer exception steps in order and keeps a trace of each.
type TransferExceptionEngine struct {
	Steps   []TransferExceptionStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tee *TransferExceptionEngine) Run(item *TransferException) float64 {
	current := item.WeightedVolume()
	tee.Trace = []string{}
	for _, step := range tee.Steps {
		next := step.Adjust(item, current)
		tee.Trace = append(tee.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tee.Floor, tee.Ceiling)
}

func (tee *TransferExceptionEngine) Explain() string {
	return strings.Join(tee.Trace, "\n")
}

func (tee *TransferExceptionEngine) EvaluateAll(items []*TransferException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tee.Run(item)
	}
	return results
}

func DefaultTransferExceptionEngine(flagsValue *flags.Registry) *TransferExceptionEngine {
	return &TransferExceptionEngine{
		Steps: []TransferExceptionStep{
			&PercentTransferExceptionAdjuster{Percent: 9.5},
			&TieredTransferExceptionAdjuster{
				Bounds: []float64{5748.0, 7134.0, 8298.0},
				Rates:  []float64{0.88, 1.13, 0.82},
			},
			&FlaggedTransferExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "transfer-exception-tiered",
				Percent: -1.2,
			},
			&RoundingTransferExceptionAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 23528.0,
	}
}

// ClassifyTransferException names the band a transfer exception score falls in.
func ClassifyTransferException(score float64) string {
	if score < 15.7 {
		return "low"
	}
	if score < 28.7 {
		return "watch"
	}
	if score < 96.8 {
		return "ok"
	}
	return "critical"
}

// NormalizeTransferExceptionCode puts a transfer exception code in its canonical TE- form.
func NormalizeTransferExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TE-") {
		return clean
	}
	return fmt.Sprintf("TE-%v", strings.ReplaceAll(clean, " ", "-"))
}
