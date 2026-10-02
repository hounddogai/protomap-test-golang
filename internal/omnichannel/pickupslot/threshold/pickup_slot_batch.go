package threshold

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotBatchStatus where a pickup slot batch is in its life cycle.
type PickupSlotBatchStatus string

const (
	PickupSlotBatchStatusRequested PickupSlotBatchStatus = "requested"
	PickupSlotBatchStatusGranted   PickupSlotBatchStatus = "granted"
	PickupSlotBatchStatusRevoked   PickupSlotBatchStatus = "revoked"
	PickupSlotBatchStatusExpired   PickupSlotBatchStatus = "expired"
)

// PickupSlotBatch is a pickup slot batch as the pickup slot team keeps it.
type PickupSlotBatch struct {
	Code        string
	Name        string
	Checksum    string
	WindowDays  int
	PromoCode   string
	BatchSize   int
	StartsAt    int
	ExternalRef string
	Status      PickupSlotBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotBatch) IsTerminal() bool {
	switch p.Status {
	case PickupSlotBatchStatusExpired:
		return true
	}
	return false
}

func (p *PickupSlotBatch) CanMoveTo(next PickupSlotBatchStatus) bool {
	switch p.Status {
	case PickupSlotBatchStatusRequested:
		return next == PickupSlotBatchStatusGranted || next == PickupSlotBatchStatusExpired
	case PickupSlotBatchStatusGranted:
		return next == PickupSlotBatchStatusExpired
	case PickupSlotBatchStatusRevoked:
		return next == PickupSlotBatchStatusExpired
	}
	return false
}

func (p *PickupSlotBatch) MoveTo(next PickupSlotBatchStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot batch %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotBatch) Label() string {
	return fmt.Sprintf("%v %v", "pickup slot batch", p.Code)
}

func (p *PickupSlotBatch) AdjustedValue() float64 {
	return math.Round(float64(p.BatchSize)*float64(p.WindowDays)*100) / 100
}

func (p *PickupSlotBatch) Copy() *PickupSlotBatch {
	return &PickupSlotBatch{
		Code:        p.Code,
		Name:        p.Name,
		Checksum:    p.Checksum,
		WindowDays:  p.WindowDays,
		PromoCode:   p.PromoCode,
		BatchSize:   p.BatchSize,
		StartsAt:    p.StartsAt,
		ExternalRef: p.ExternalRef,
		Status:      p.Status,
	}
}

func (p *PickupSlotBatch) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotBatch starts a pickup slot batch in status requested.
func NewPickupSlotBatch(code string, name string) *PickupSlotBatch {
	return &PickupSlotBatch{
		Code:        code,
		Name:        name,
		Checksum:    "",
		WindowDays:  0,
		PromoCode:   "",
		BatchSize:   0,
		StartsAt:    0,
		ExternalRef: "",
		Status:      PickupSlotBatchStatusRequested,
	}
}

// PickupSlotBatchRule is a rule a pickup slot batch must pass. Check returns its problems, or none.
type PickupSlotBatchRule interface {
	Check(item *PickupSlotBatch) []string
}

type PickupSlotBatchCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotBatchRule = (*PickupSlotBatchCodeLengthRule)(nil)

func (p *PickupSlotBatchCodeLengthRule) Check(item *PickupSlotBatch) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotBatchChecksumLengthRule struct {
	MaxLength int
}

var _ PickupSlotBatchRule = (*PickupSlotBatchChecksumLengthRule)(nil)

func (p *PickupSlotBatchChecksumLengthRule) Check(item *PickupSlotBatch) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotBatchRequiredPromoCodeRule struct {
	Message string
}

var _ PickupSlotBatchRule = (*PickupSlotBatchRequiredPromoCodeRule)(nil)

func (p *PickupSlotBatchRequiredPromoCodeRule) Check(item *PickupSlotBatch) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotBatchRequiredNameRule struct {
	Message string
}

var _ PickupSlotBatchRule = (*PickupSlotBatchRequiredNameRule)(nil)

func (p *PickupSlotBatchRequiredNameRule) Check(item *PickupSlotBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotBatchValidator runs every rule of a pickup slot batch.
type PickupSlotBatchValidator struct {
	Rules []PickupSlotBatchRule
}

func (p *PickupSlotBatchValidator) Validate(item *PickupSlotBatch) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotBatchValidator) RequireValid(item *PickupSlotBatch) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotBatchValidator) ValidateAll(items []*PickupSlotBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotBatchValidator() *PickupSlotBatchValidator {
	return &PickupSlotBatchValidator{
		Rules: []PickupSlotBatchRule{
			&PickupSlotBatchCodeLengthRule{MaxLength: 255},
			&PickupSlotBatchChecksumLengthRule{MaxLength: 32},
			&PickupSlotBatchRequiredPromoCodeRule{Message: "pickup slot batch needs an entry"},
			&PickupSlotBatchRequiredNameRule{Message: "pickup slot batch needs an entry"},
		},
	}
}

// PickupSlotBatchView how screens and exports show a pickup slot batch.
type PickupSlotBatchView struct {
	Code            string
	NameText        string
	Checksum        string
	WindowDays      string
	PromoCode       string
	BatchSizeText   string
	StartsAt        string
	ExternalRefText string
	StatusLabel     string
}

func ToPickupSlotBatchView(item *PickupSlotBatch) *PickupSlotBatchView {
	return &PickupSlotBatchView{
		Code:            item.Code,
		NameText:        item.Name,
		Checksum:        item.Checksum,
		WindowDays:      strconv.Itoa(item.WindowDays),
		PromoCode:       text.Truncate(item.PromoCode, 40),
		BatchSizeText:   strconv.Itoa(item.BatchSize),
		StartsAt:        strconv.Itoa(item.StartsAt),
		ExternalRefText: item.ExternalRef,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotBatchViews(items []*PickupSlotBatch) []*PickupSlotBatchView {
	views := []*PickupSlotBatchView{}
	for _, item := range items {
		views = append(views, ToPickupSlotBatchView(item))
	}
	return views
}

func SumPickupSlotBatchView(view *PickupSlotBatchView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedBatchSize) + float64(parsedStartsAt), nil
}

func PickupSlotBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizePickupSlotBatchCode puts a pickup slot batch code in its canonical PSB- form.
func NormalizePickupSlotBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSB-") {
		return clean
	}
	return fmt.Sprintf("PSB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PickupSlotBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PickupSlotBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
