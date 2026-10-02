package main

import (
	"context"
	"fmt"

	billingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/billing/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"google.golang.org/grpc"
)

// relayPickListApprovalID reads acme.warehousing.v1.PickListApprovalService/DelegatePickListApproval and hands what it keeps to acme.billing.v1.BillingAccountService.
func relayPickListApprovalID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := warehousingv1.NewPickListApprovalServiceClient(conn)
	got, err := upstream.DelegatePickListApproval(ctx, &warehousingv1.DelegatePickListApprovalRequest{Reason: "live-relay-pick-list-approval-id"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.PickListApprovalService/DelegatePickListApproval: %w", err)
	}
	rec := relayPickListApprovalIDRecord{
		CorrelationID: got.GetResult().GetCorrelationId(),
		Notes:         got.GetPickList().GetNotes(),
		PickListID:    got.GetPickList().GetPickListId(),
		Message:       got.GetResult().GetMessage(),
	}
	return relayPickListApprovalIDBillingAccount{client: billingv1.NewBillingAccountServiceClient(conn)}.Send(ctx, rec)
}

// relayPickListApprovalIDRecord is what relayPickListApprovalID keeps of each DelegatePickListApproval response.
type relayPickListApprovalIDRecord struct {
	CorrelationID string
	Notes         string
	PickListID    string
	Message       string
}

// relayPickListApprovalIDBillingAccount sends records to acme.billing.v1.BillingAccountService.
type relayPickListApprovalIDBillingAccount struct {
	client billingv1.BillingAccountServiceClient
}

func (s relayPickListApprovalIDBillingAccount) Send(ctx context.Context, rec relayPickListApprovalIDRecord) error {
	_, err := s.client.CloneBillingAccount(ctx, &billingv1.CloneBillingAccountRequest{BillingAccount: &billingv1.BillingAccount{CurrencyCode: rec.CorrelationID, BillingAccountId: rec.Notes}})
	return err
}
