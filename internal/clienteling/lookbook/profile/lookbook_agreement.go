package profile

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookAgreementStatus where a lookbook agreement is in its life cycle.
type LookbookAgreementStatus string

const (
	LookbookAgreementStatusRequested LookbookAgreementStatus = "requested"
	LookbookAgreementStatusGranted   LookbookAgreementStatus = "granted"
	LookbookAgreementStatusRevoked   LookbookAgreementStatus = "revoked"
	LookbookAgreementStatusExpired   LookbookAgreementStatus = "expired"
)

// LookbookAgreement is a lookbook agreement as the lookbook team keeps it.
type LookbookAgreement struct {
	Code       string
	Label      string
	Budget     float64
	OwnerID    string
	PackSize   int
	Checksum   string
	VendorID   string
	Timezone   string
	Attributes map[string]string
	Revision   int
	Status     LookbookAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookAgreement) IsTerminal() bool {
	switch l.Status {
	case LookbookAgreementStatusExpired:
		return true
	}
	return false
}

func (l *LookbookAgreement) CanMoveTo(next LookbookAgreementStatus) bool {
	switch l.Status {
	case LookbookAgreementStatusRequested:
		switch next {
		case LookbookAgreementStatusGranted, LookbookAgreementStatusRevoked:
			return true
		}
		return false
	case LookbookAgreementStatusGranted:
		return next == LookbookAgreementStatusRevoked || next == LookbookAgreementStatusExpired
	case LookbookAgreementStatusRevoked:
		switch next {
		case LookbookAgreementStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookAgreement) MoveTo(next LookbookAgreementStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook agreement %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LookbookAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "lookbook agreement", l.Code)
}

func (l *LookbookAgreement) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LookbookAgreement) NetVolume() float64 {
	return math.Round(float64(l.Revision)*float64(l.PackSize)*100) / 100
}

func (l *LookbookAgreement) Copy() *LookbookAgreement {
	return &LookbookAgreement{
		Code:       l.Code,
		Label:      l.Label,
		Budget:     l.Budget,
		OwnerID:    l.OwnerID,
		PackSize:   l.PackSize,
		Checksum:   l.Checksum,
		VendorID:   l.VendorID,
		Timezone:   l.Timezone,
		Attributes: l.Attributes,
		Revision:   l.Revision,
		Status:     l.Status,
	}
}

func (l *LookbookAgreement) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLookbookAgreement starts a lookbook agreement in status requested.
func NewLookbookAgreement(code string, label string) *LookbookAgreement {
	return &LookbookAgreement{
		Code:       code,
		Label:      label,
		Budget:     0.0,
		OwnerID:    "",
		PackSize:   0,
		Checksum:   "",
		VendorID:   "",
		Timezone:   "",
		Attributes: map[string]string{},
		Revision:   0,
		Status:     LookbookAgreementStatusRequested,
	}
}

// LookbookAgreementRule is a rule a lookbook agreement must pass. Check returns its problems, or none.
type LookbookAgreementRule interface {
	Check(item *LookbookAgreement) []string
}

type LookbookAgreementRequiredCodeRule struct {
	Message string
}

var _ LookbookAgreementRule = (*LookbookAgreementRequiredCodeRule)(nil)

func (l *LookbookAgreementRequiredCodeRule) Check(item *LookbookAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookAgreementRequiredChecksumRule struct {
	Message string
}

var _ LookbookAgreementRule = (*LookbookAgreementRequiredChecksumRule)(nil)

func (l *LookbookAgreementRequiredChecksumRule) Check(item *LookbookAgreement) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookAgreementOwnerIDLengthRule struct {
	MaxLength int
}

var _ LookbookAgreementRule = (*LookbookAgreementOwnerIDLengthRule)(nil)

func (l *LookbookAgreementOwnerIDLengthRule) Check(item *LookbookAgreement) []string {
	size := len(item.OwnerID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookAgreementBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookAgreementRule = (*LookbookAgreementBudgetRangeRule)(nil)

func (l *LookbookAgreementBudgetRangeRule) Check(item *LookbookAgreement) []string {
	value := item.Budget
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookAgreementCodeLengthRule struct {
	MaxLength int
}

var _ LookbookAgreementRule = (*LookbookAgreementCodeLengthRule)(nil)

func (l *LookbookAgreementCodeLengthRule) Check(item *LookbookAgreement) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookAgreementCodePrefixRule struct {
	Prefix string
}

var _ LookbookAgreementRule = (*LookbookAgreementCodePrefixRule)(nil)

func (l *LookbookAgreementCodePrefixRule) Check(item *LookbookAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LookbookAgreementValidator runs every rule of a lookbook agreement.
type LookbookAgreementValidator struct {
	Rules []LookbookAgreementRule
}

func (l *LookbookAgreementValidator) Validate(item *LookbookAgreement) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookAgreementValidator) RequireValid(item *LookbookAgreement) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookAgreementValidator) ValidateAll(items []*LookbookAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookAgreementValidator() *LookbookAgreementValidator {
	return &LookbookAgreementValidator{
		Rules: []LookbookAgreementRule{
			&LookbookAgreementRequiredCodeRule{Message: "lookbook agreement needs an entry"},
			&LookbookAgreementRequiredChecksumRule{Message: "lookbook agreement needs an entry"},
			&LookbookAgreementOwnerIDLengthRule{MaxLength: 86400},
			&LookbookAgreementBudgetRangeRule{Min: 0.3, Max: 4676.6},
			&LookbookAgreementCodeLengthRule{MaxLength: 1000},
			&LookbookAgreementCodePrefixRule{Prefix: "X"},
		},
	}
}

// LookbookAgreementView how screens and exports show a lookbook agreement.
type LookbookAgreementView struct {
	CodeText     string
	Label        string
	Budget       string
	OwnerIDText  string
	PackSize     string
	ChecksumText string
	VendorIDText string
	Timezone     string
	Revision     string
	StatusLabel  string
}

func ToLookbookAgreementView(item *LookbookAgreement) *LookbookAgreementView {
	return &LookbookAgreementView{
		CodeText:     text.Truncate(item.Code, 80),
		Label:        item.Label,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		OwnerIDText:  text.Truncate(item.OwnerID, 40),
		PackSize:     strconv.Itoa(item.PackSize),
		ChecksumText: item.Checksum,
		VendorIDText: item.VendorID,
		Timezone:     text.Truncate(item.Timezone, 80),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookAgreementViews(items []*LookbookAgreement) []*LookbookAgreementView {
	views := []*LookbookAgreementView{}
	for _, item := range items {
		views = append(views, ToLookbookAgreementView(item))
	}
	return views
}

func SumLookbookAgreementView(view *LookbookAgreementView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedBudget + float64(parsedPackSize) + float64(parsedRevision), nil
}

func LookbookAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.26
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LookbookAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeLookbookAgreement runs the default retry policy against a probe that succeeds late.
func ProbeLookbookAgreement() int {
	policy := retry.DefaultPolicy("lookbook-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
