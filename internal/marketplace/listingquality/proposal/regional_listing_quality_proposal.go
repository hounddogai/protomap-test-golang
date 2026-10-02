// Package proposal holds the regional listing quality proposal records of marketplace's listing quality work,
// and the rules, stores, and calculations around them.
package proposal

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalListingQualityProposalStatus where a regional listing quality proposal is in its life cycle.
type RegionalListingQualityProposalStatus string

const (
	RegionalListingQualityProposalStatusRequested RegionalListingQualityProposalStatus = "requested"
	RegionalListingQualityProposalStatusGranted   RegionalListingQualityProposalStatus = "granted"
	RegionalListingQualityProposalStatusRevoked   RegionalListingQualityProposalStatus = "revoked"
	RegionalListingQualityProposalStatusExpired   RegionalListingQualityProposalStatus = "expired"
)

// RegionalListingQualityProposal is a regional listing quality proposal as the listing quality team keeps it.
type RegionalListingQualityProposal struct {
	Code       string
	Title      string
	Attributes map[string]string
	Unit       string
	SKU        string
	Region     string
	Version    int
	Amount     float64
	Revision   int
	UpdatedAt  int
	Status     RegionalListingQualityProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalListingQualityProposal) IsTerminal() bool {
	switch r.Status {
	case RegionalListingQualityProposalStatusExpired:
		return true
	}
	return false
}

func (r *RegionalListingQualityProposal) CanMoveTo(next RegionalListingQualityProposalStatus) bool {
	switch r.Status {
	case RegionalListingQualityProposalStatusRequested:
		switch next {
		case RegionalListingQualityProposalStatusRevoked:
			return true
		}
		return false
	case RegionalListingQualityProposalStatusGranted:
		return next == RegionalListingQualityProposalStatusRevoked
	case RegionalListingQualityProposalStatusRevoked:
		switch next {
		case RegionalListingQualityProposalStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalListingQualityProposal) MoveTo(next RegionalListingQualityProposalStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional listing quality proposal %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	r.Version += 1
	return nil
}

func (r *RegionalListingQualityProposal) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RegionalListingQualityProposal) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RegionalListingQualityProposal) NetExposure() float64 {
	return math.Round((float64(r.Version)+float64(r.Revision))*100) / 100
}

func (r *RegionalListingQualityProposal) Copy() *RegionalListingQualityProposal {
	return &RegionalListingQualityProposal{
		Code:       r.Code,
		Title:      r.Title,
		Attributes: r.Attributes,
		Unit:       r.Unit,
		SKU:        r.SKU,
		Region:     r.Region,
		Version:    r.Version,
		Amount:     r.Amount,
		Revision:   r.Revision,
		UpdatedAt:  r.UpdatedAt,
		Status:     r.Status,
	}
}

func (r *RegionalListingQualityProposal) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRegionalListingQualityProposal starts a regional listing quality proposal in status requested.
func NewRegionalListingQualityProposal(code string, title string) *RegionalListingQualityProposal {
	return &RegionalListingQualityProposal{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		Unit:       "",
		SKU:        "",
		Region:     "",
		Version:    0,
		Amount:     0.0,
		Revision:   0,
		UpdatedAt:  0,
		Status:     RegionalListingQualityProposalStatusRequested,
	}
}

// RegionalListingQualityProposalRule is a rule a regional listing quality proposal must pass. Check returns
// its problems, or none.
type RegionalListingQualityProposalRule interface {
	Check(item *RegionalListingQualityProposal) []string
}

type RegionalListingQualityProposalRequiredUnitRule struct {
	Message string
}

var _ RegionalListingQualityProposalRule = (*RegionalListingQualityProposalRequiredUnitRule)(nil)

func (r *RegionalListingQualityProposalRequiredUnitRule) Check(item *RegionalListingQualityProposal) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalListingQualityProposalUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RegionalListingQualityProposalRule = (*RegionalListingQualityProposalUpdatedAtRangeRule)(nil)

func (r *RegionalListingQualityProposalUpdatedAtRangeRule) Check(item *RegionalListingQualityProposal) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalListingQualityProposalCodeLengthRule struct {
	MaxLength int
}

var _ RegionalListingQualityProposalRule = (*RegionalListingQualityProposalCodeLengthRule)(nil)

func (r *RegionalListingQualityProposalCodeLengthRule) Check(item *RegionalListingQualityProposal) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalListingQualityProposalRevisionRangeRule struct {
	Min int
	Max int
}

var _ RegionalListingQualityProposalRule = (*RegionalListingQualityProposalRevisionRangeRule)(nil)

func (r *RegionalListingQualityProposalRevisionRangeRule) Check(item *RegionalListingQualityProposal) []string {
	value := item.Revision
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalListingQualityProposalTitleLengthRule struct {
	MaxLength int
}

var _ RegionalListingQualityProposalRule = (*RegionalListingQualityProposalTitleLengthRule)(nil)

func (r *RegionalListingQualityProposalTitleLengthRule) Check(item *RegionalListingQualityProposal) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalListingQualityProposalRequiredSKURule struct {
	Message string
}

var _ RegionalListingQualityProposalRule = (*RegionalListingQualityProposalRequiredSKURule)(nil)

func (r *RegionalListingQualityProposalRequiredSKURule) Check(item *RegionalListingQualityProposal) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalListingQualityProposalValidator runs every rule of a regional listing quality proposal.
type RegionalListingQualityProposalValidator struct {
	Rules []RegionalListingQualityProposalRule
}

func (r *RegionalListingQualityProposalValidator) Validate(item *RegionalListingQualityProposal) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalListingQualityProposalValidator) RequireValid(item *RegionalListingQualityProposal) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalListingQualityProposalValidator) ValidateAll(items []*RegionalListingQualityProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalListingQualityProposalValidator() *RegionalListingQualityProposalValidator {
	return &RegionalListingQualityProposalValidator{
		Rules: []RegionalListingQualityProposalRule{
			&RegionalListingQualityProposalRequiredUnitRule{
				Message: "regional listing quality proposal needs an entry",
			},
			&RegionalListingQualityProposalUpdatedAtRangeRule{Min: 3600, Max: 86400},
			&RegionalListingQualityProposalCodeLengthRule{MaxLength: 1000},
			&RegionalListingQualityProposalRevisionRangeRule{Min: 16, Max: 3600},
			&RegionalListingQualityProposalTitleLengthRule{MaxLength: 3600},
			&RegionalListingQualityProposalRequiredSKURule{
				Message: "regional listing quality proposal needs a value",
			},
		},
	}
}

// RegionalListingQualityProposalStep is one step of the regional listing quality proposal calculation.
type RegionalListingQualityProposalStep interface {
	Describe() string
	Adjust(item *RegionalListingQualityProposal, value float64) float64
}

type TieredRegionalListingQualityProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalListingQualityProposalStep = (*TieredRegionalListingQualityProposalAdjuster)(nil)

func (trlqpa *TieredRegionalListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trlqpa.Bounds))
}

func (trlqpa *TieredRegionalListingQualityProposalAdjuster) Adjust(item *RegionalListingQualityProposal, value float64) float64 {
	for index := range len(trlqpa.Bounds) {
		if value <= trlqpa.Bounds[index] && index < len(trlqpa.Rates) {
			return value * trlqpa.Rates[index]
		}
	}
	return value
}

type CapRegionalListingQualityProposalAdjuster struct {
	Cap float64
}

var _ RegionalListingQualityProposalStep = (*CapRegionalListingQualityProposalAdjuster)(nil)

func (c *CapRegionalListingQualityProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalListingQualityProposalAdjuster) Adjust(item *RegionalListingQualityProposal, value float64) float64 {
	return min(value, c.Cap)
}

type RegionalListingQualityProposalVersionOffsetAdjuster struct {
	Weight float64
}

var _ RegionalListingQualityProposalStep = (*RegionalListingQualityProposalVersionOffsetAdjuster)(nil)

func (r *RegionalListingQualityProposalVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", r.Weight)
}

func (r *RegionalListingQualityProposalVersionOffsetAdjuster) Adjust(item *RegionalListingQualityProposal, value float64) float64 {
	return value + float64(item.Version)*r.Weight
}

type UnitRegionalListingQualityProposalAdjuster struct {
	Factors map[string]float64
}

var _ RegionalListingQualityProposalStep = (*UnitRegionalListingQualityProposalAdjuster)(nil)

func (u *UnitRegionalListingQualityProposalAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitRegionalListingQualityProposalAdjuster) Adjust(item *RegionalListingQualityProposal, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RegionalListingQualityProposalEngine runs the regional listing quality proposal steps in order and keeps a
// trace of each.
type RegionalListingQualityProposalEngine struct {
	Steps   []RegionalListingQualityProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalListingQualityProposalEngine) Compute(item *RegionalListingQualityProposal) float64 {
	current := item.NetExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalListingQualityProposalEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalListingQualityProposalEngine) EvaluateAll(items []*RegionalListingQualityProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalListingQualityProposalEngine() *RegionalListingQualityProposalEngine {
	return &RegionalListingQualityProposalEngine{
		Steps: []RegionalListingQualityProposalStep{
			&TieredRegionalListingQualityProposalAdjuster{
				Bounds: []float64{1487.0, 4318.0, 7136.0},
				Rates:  []float64{1.11, 1.01, 1.08},
			},
			&CapRegionalListingQualityProposalAdjuster{Cap: 43267.0},
			&RegionalListingQualityProposalVersionOffsetAdjuster{Weight: 1.3},
			&UnitRegionalListingQualityProposalAdjuster{
				Factors: map[string]float64{"online": 1.31, "east": 0.94, "south": 1.02},
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 18758.4,
	}
}

func RegionalListingQualityProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRegionalListingQualityProposal names the band a regional listing quality proposal score falls in.
func ClassifyRegionalListingQualityProposal(score float64) string {
	if score < 2.3 {
		return "high"
	}
	if score < 9.8 {
		return "elevated"
	}
	if score < 52.4 {
		return "low"
	}
	if score < 97.7 {
		return "ok"
	}
	return "minimal"
}

func MergeRegionalListingQualityProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
