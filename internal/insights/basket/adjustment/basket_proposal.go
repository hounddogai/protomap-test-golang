package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketProposalStatus where a basket proposal is in its life cycle.
type BasketProposalStatus string

const (
	BasketProposalStatusPlanned    BasketProposalStatus = "planned"
	BasketProposalStatusScheduled  BasketProposalStatus = "scheduled"
	BasketProposalStatusInProgress BasketProposalStatus = "in_progress"
	BasketProposalStatusCompleted  BasketProposalStatus = "completed"
	BasketProposalStatusCancelled  BasketProposalStatus = "cancelled"
)

// BasketProposal is one basket proposal, with what the planners need to act on it.
type BasketProposal struct {
	Code            string
	Name            string
	Checksum        string
	Source          string
	Description     string
	Approved        bool
	SKU             string
	Discount        float64
	DurationMinutes int
	BasketSize      int
	Status          BasketProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketProposal) IsTerminal() bool {
	switch b.Status {
	case BasketProposalStatusCancelled:
		return true
	}
	return false
}

func (b *BasketProposal) CanMoveTo(next BasketProposalStatus) bool {
	switch b.Status {
	case BasketProposalStatusPlanned:
		return next == BasketProposalStatusInProgress || next == BasketProposalStatusCompleted
	case BasketProposalStatusScheduled:
		return next == BasketProposalStatusInProgress || next == BasketProposalStatusCompleted
	case BasketProposalStatusInProgress:
		switch next {
		case BasketProposalStatusCompleted, BasketProposalStatusCancelled:
			return true
		}
		return false
	case BasketProposalStatusCompleted:
		return next == BasketProposalStatusCancelled
	}
	return false
}

func (b *BasketProposal) MoveTo(next BasketProposalStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket proposal %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketProposal) Label() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Name)
}

func (b *BasketProposal) NetExposure() float64 {
	return math.Round(float64(b.DurationMinutes)*b.Discount*100) / 100
}

func (b *BasketProposal) Copy() *BasketProposal {
	return &BasketProposal{
		Code:            b.Code,
		Name:            b.Name,
		Checksum:        b.Checksum,
		Source:          b.Source,
		Description:     b.Description,
		Approved:        b.Approved,
		SKU:             b.SKU,
		Discount:        b.Discount,
		DurationMinutes: b.DurationMinutes,
		BasketSize:      b.BasketSize,
		Status:          b.Status,
	}
}

func (b *BasketProposal) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBasketProposal starts a basket proposal in status planned.
func NewBasketProposal(code string, name string) *BasketProposal {
	return &BasketProposal{
		Code:            code,
		Name:            name,
		Checksum:        "",
		Source:          "",
		Description:     "",
		Approved:        false,
		SKU:             "",
		Discount:        0.0,
		DurationMinutes: 0,
		BasketSize:      0,
		Status:          BasketProposalStatusPlanned,
	}
}

// BasketProposalRule is a rule a basket proposal must pass. Check returns its problems, or none.
type BasketProposalRule interface {
	Check(item *BasketProposal) []string
}

type BasketProposalCodeLengthRule struct {
	MaxLength int
}

var _ BasketProposalRule = (*BasketProposalCodeLengthRule)(nil)

func (b *BasketProposalCodeLengthRule) Check(item *BasketProposal) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketProposalDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ BasketProposalRule = (*BasketProposalDiscountRangeRule)(nil)

func (b *BasketProposalDiscountRangeRule) Check(item *BasketProposal) []string {
	value := item.Discount
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketProposalBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ BasketProposalRule = (*BasketProposalBasketSizeRangeRule)(nil)

func (b *BasketProposalBasketSizeRangeRule) Check(item *BasketProposal) []string {
	value := item.BasketSize
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketProposalNameLengthRule struct {
	MaxLength int
}

var _ BasketProposalRule = (*BasketProposalNameLengthRule)(nil)

func (b *BasketProposalNameLengthRule) Check(item *BasketProposal) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketProposalChecksumLengthRule struct {
	MaxLength int
}

var _ BasketProposalRule = (*BasketProposalChecksumLengthRule)(nil)

func (b *BasketProposalChecksumLengthRule) Check(item *BasketProposal) []string {
	size := len(item.Checksum)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BasketProposalValidator runs every rule of a basket proposal.
type BasketProposalValidator struct {
	Rules []BasketProposalRule
}

func (b *BasketProposalValidator) Validate(item *BasketProposal) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketProposalValidator) RequireValid(item *BasketProposal) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketProposalValidator) ValidateAll(items []*BasketProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketProposalValidator() *BasketProposalValidator {
	return &BasketProposalValidator{
		Rules: []BasketProposalRule{
			&BasketProposalCodeLengthRule{MaxLength: 32},
			&BasketProposalDiscountRangeRule{Min: 5.3, Max: 1130.7},
			&BasketProposalBasketSizeRangeRule{Min: 16, Max: 86400},
			&BasketProposalNameLengthRule{MaxLength: 80},
			&BasketProposalChecksumLengthRule{MaxLength: 120},
		},
	}
}

// BasketProposalAdjuster is one step of the basket proposal calculation.
type BasketProposalAdjuster interface {
	Describe() string
	Adjust(item *BasketProposal, value float64) float64
}

type SourceBasketProposalAdjuster struct {
	Factors map[string]float64
}

var _ BasketProposalAdjuster = (*SourceBasketProposalAdjuster)(nil)

func (s *SourceBasketProposalAdjuster) Describe() string {
	return "by source"
}

func (s *SourceBasketProposalAdjuster) Adjust(item *BasketProposal, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredBasketProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketProposalAdjuster = (*TieredBasketProposalAdjuster)(nil)

func (tbpa *TieredBasketProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbpa.Bounds))
}

func (tbpa *TieredBasketProposalAdjuster) Adjust(item *BasketProposal, value float64) float64 {
	for index := range len(tbpa.Bounds) {
		if value <= tbpa.Bounds[index] && index < len(tbpa.Rates) {
			return value * tbpa.Rates[index]
		}
	}
	return value
}

type RoundingBasketProposalAdjuster struct {
	Step float64
}

var _ BasketProposalAdjuster = (*RoundingBasketProposalAdjuster)(nil)

func (r *RoundingBasketProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketProposalAdjuster) Adjust(item *BasketProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapBasketProposalAdjuster struct {
	Cap float64
}

var _ BasketProposalAdjuster = (*CapBasketProposalAdjuster)(nil)

func (c *CapBasketProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketProposalAdjuster) Adjust(item *BasketProposal, value float64) float64 {
	return min(value, c.Cap)
}

// BasketProposalEngine runs the basket proposal steps in order and keeps a trace of each.
type BasketProposalEngine struct {
	Steps   []BasketProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketProposalEngine) Price(item *BasketProposal) float64 {
	current := item.NetExposure()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketProposalEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketProposalEngine) EvaluateAll(items []*BasketProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Price(item)
	}
	return results
}

func DefaultBasketProposalEngine() *BasketProposalEngine {
	return &BasketProposalEngine{
		Steps: []BasketProposalAdjuster{
			&SourceBasketProposalAdjuster{Factors: map[string]float64{"online": 1.08}},
			&TieredBasketProposalAdjuster{
				Bounds: []float64{5444.0, 8365.0, 8575.0, 8992.0},
				Rates:  []float64{0.96, 1.11, 1.15, 1.17},
			},
			&RoundingBasketProposalAdjuster{Step: 1.0},
			&CapBasketProposalAdjuster{Cap: 44569.0},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 49079.8,
	}
}

// BasketProposalView how screens and exports show a basket proposal.
type BasketProposalView struct {
	Code                string
	Name                string
	Checksum            string
	SourceText          string
	DescriptionText     string
	ApprovedText        string
	SKUText             string
	Discount            string
	DurationMinutesText string
	BasketSizeText      string
	StatusLabel         string
}

func ToBasketProposalView(item *BasketProposal) *BasketProposalView {
	return &BasketProposalView{
		Code:                item.Code,
		Name:                text.Truncate(item.Name, 120),
		Checksum:            item.Checksum,
		SourceText:          item.Source,
		DescriptionText:     item.Description,
		ApprovedText:        fmt.Sprintf("%v", item.Approved),
		SKUText:             text.Truncate(item.SKU, 64),
		Discount:            strconv.FormatFloat(item.Discount, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		BasketSizeText:      strconv.Itoa(item.BasketSize),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToBasketProposalViews(items []*BasketProposal) []*BasketProposalView {
	views := []*BasketProposalView{}
	for _, item := range items {
		views = append(views, ToBasketProposalView(item))
	}
	return views
}

func SumBasketProposalView(view *BasketProposalView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedDiscount + float64(parsedDurationMinutes) + float64(parsedBasketSize), nil
}

func MergeBasketProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBasketProposalCode puts a basket proposal code in its canonical BP- form.
func NormalizeBasketProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BP-") {
		return clean
	}
	return fmt.Sprintf("BP-%v", strings.ReplaceAll(clean, " ", "-"))
}
