package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	compliancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/compliance/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relaySellerEligibilityMessage reads acme.sellers.v1.SellerValidationService/CheckSellerEligibility and hands what it keeps to the sink of its kind.
func relaySellerEligibilityMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := sellersv1.NewSellerValidationServiceClient(conn)
	resp, err := upstream.CheckSellerEligibility(ctx, &sellersv1.CheckSellerEligibilityRequest{Reason: "nightly-relay-seller-eligibility-message"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerValidationService/CheckSellerEligibility: %w", err)
	}
	record := relaySellerEligibilityMessageRecord{
		Message:       resp.GetOutcome().GetMessage(),
		ResultMessage: resp.GetResult().GetMessage(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	sinks := []relaySellerEligibilityMessageSink{
		relaySellerEligibilityMessagePreferenceReporting{client: customersv1.NewPreferenceReportingServiceClient(conn)},
		relaySellerEligibilityMessageComplianceCaseCalculation{client: compliancev1.NewComplianceCaseCalculationServiceClient(conn)},
		relaySellerEligibilityMessagePaymentInstrumentApproval{client: paymentsv1.NewPaymentInstrumentApprovalServiceClient(conn)},
		relaySellerEligibilityMessageCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)},
	}
	return sinks[3].Push(ctx, record)
}

// relaySellerEligibilityMessageSink is where relaySellerEligibilityMessage hands each record.
type relaySellerEligibilityMessageSink interface {
	Push(ctx context.Context, rec relaySellerEligibilityMessageRecord) error
}

// relaySellerEligibilityMessageRecord is what relaySellerEligibilityMessage keeps of each CheckSellerEligibility response.
type relaySellerEligibilityMessageRecord struct {
	Message       string
	ResultMessage string
	CorrelationID string
}

// relaySellerEligibilityMessagePreferenceReporting sends records to acme.customers.v1.PreferenceReportingService.
type relaySellerEligibilityMessagePreferenceReporting struct {
	client customersv1.PreferenceReportingServiceClient
}

func (s relaySellerEligibilityMessagePreferenceReporting) Push(ctx context.Context, rec relaySellerEligibilityMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.FetchPreferenceReport, &customersv1.FetchPreferenceReportRequest{PreferenceId: rec.Message})
	return err
}

// relaySellerEligibilityMessageComplianceCaseCalculation sends records to acme.compliance.v1.ComplianceCaseCalculationService.
type relaySellerEligibilityMessageComplianceCaseCalculation struct {
	client compliancev1.ComplianceCaseCalculationServiceClient
}

func (s relaySellerEligibilityMessageComplianceCaseCalculation) Push(ctx context.Context, rec relaySellerEligibilityMessageRecord) error {
	_, err := s.client.QuoteComplianceCase(ctx, &compliancev1.QuoteComplianceCaseRequest{ComplianceCase: &compliancev1.ComplianceCase{ComplianceCaseId: rec.ResultMessage, Subject: rec.CorrelationID}})
	return err
}

// relaySellerEligibilityMessagePaymentInstrumentApproval writes records to acme.payments.v1.PaymentInstrumentApprovalService.
type relaySellerEligibilityMessagePaymentInstrumentApproval struct {
	client paymentsv1.PaymentInstrumentApprovalServiceClient
}

func (s relaySellerEligibilityMessagePaymentInstrumentApproval) Push(ctx context.Context, rec relaySellerEligibilityMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentPaymentInstrumentApproval, &paymentsv1.CommentPaymentInstrumentApprovalRequest{Details: &paymentsv1.CommentPaymentInstrumentApprovalRequest_Details{Comment: rec.CorrelationID}, Reason: rec.ResultMessage, PaymentInstrumentId: rec.Message})
	return err
}

// relaySellerEligibilityMessageCryptoKey writes records to acme.keymanagement.v1.CryptoKeyService.
type relaySellerEligibilityMessageCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s relaySellerEligibilityMessageCryptoKey) Push(ctx context.Context, rec relaySellerEligibilityMessageRecord) error {
	_, err := s.client.SearchCryptoKeys(ctx, &keymanagementv1.SearchCryptoKeysRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}})
	return err
}
