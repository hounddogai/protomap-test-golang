package main

import (
	"context"
	"fmt"

	careplansv1 "github.com/hounddogai/protomap-test-golang/gen/acme/careplans/v1"
	contractsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/contracts/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateCarePlanID reads acme.careplans.v1.CarePlanService/UpdateCarePlan and hands what it keeps to the sink of its kind.
func propagateCarePlanID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := careplansv1.NewCarePlanServiceClient(conn)
	found, err := source.UpdateCarePlan(ctx, &careplansv1.UpdateCarePlanRequest{})
	if err != nil {
		return fmt.Errorf("acme.careplans.v1.CarePlanService/UpdateCarePlan: %w", err)
	}
	rec := propagateCarePlanIDRecord{
		CarePlanID: found.GetCarePlan().GetCarePlanId(),
		Notes:      found.GetCarePlan().GetNotes(),
		Message:    found.GetResult().GetMessage(),
	}
	return actOnPropagateCarePlanID(ctx, "contract", rec, conn)
}

// propagateCarePlanIDTarget is where propagateCarePlanID hands each record.
type propagateCarePlanIDTarget interface {
	Forward(ctx context.Context, rec propagateCarePlanIDRecord) error
}

// propagateCarePlanIDRecord is what propagateCarePlanID keeps of each UpdateCarePlan response.
type propagateCarePlanIDRecord struct {
	CarePlanID string
	Notes      string
	Message    string
}

// propagateCarePlanIDGiftCardTransactionApproval hands records to acme.giftcards.v1.GiftCardTransactionApprovalService.
type propagateCarePlanIDGiftCardTransactionApproval struct {
	client giftcardsv1.GiftCardTransactionApprovalServiceClient
}

func (s propagateCarePlanIDGiftCardTransactionApproval) Forward(ctx context.Context, rec propagateCarePlanIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetGiftCardTransactionApprovalStatus, &giftcardsv1.GetGiftCardTransactionApprovalStatusRequest{GiftCardTransactionId: rec.CarePlanID})
	return err
}

// propagateCarePlanIDCustomerSegmentImport passes records to acme.customers.v1.CustomerSegmentImportService.
type propagateCarePlanIDCustomerSegmentImport struct {
	client customersv1.CustomerSegmentImportServiceClient
}

func (s propagateCarePlanIDCustomerSegmentImport) Forward(ctx context.Context, rec propagateCarePlanIDRecord) error {
	_, err := s.client.GetCustomerSegmentImportStatus(ctx, &customersv1.GetCustomerSegmentImportStatusRequest{CustomerSegmentId: rec.CarePlanID})
	return err
}

// propagateCarePlanIDContract writes records to acme.contracts.v1.ContractService.
type propagateCarePlanIDContract struct {
	client contractsv1.ContractServiceClient
}

func (s propagateCarePlanIDContract) Forward(ctx context.Context, rec propagateCarePlanIDRecord) error {
	_, err := s.client.CreateContract(ctx, &contractsv1.CreateContractRequest{Contract: &contractsv1.Contract{Notes: rec.CarePlanID, Number: rec.Message}})
	return err
}

// propagateCarePlanIDStorefrontSessionNotification hands records to acme.storefront.v1.StorefrontSessionNotificationService.
type propagateCarePlanIDStorefrontSessionNotification struct {
	client storefrontv1.StorefrontSessionNotificationServiceClient
}

func (s propagateCarePlanIDStorefrontSessionNotification) Forward(ctx context.Context, rec propagateCarePlanIDRecord) error {
	_, err := s.client.NotifyStorefrontSessionWatchers(ctx, &storefrontv1.NotifyStorefrontSessionWatchersRequest{Details: &storefrontv1.NotifyStorefrontSessionWatchersRequest_Details{Channel: rec.Notes, TemplateId: rec.CarePlanID}})
	return err
}

// actOnPropagateCarePlanID runs the action registered for kind.
func actOnPropagateCarePlanID(ctx context.Context, kind string, rec propagateCarePlanIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"gift-card-transaction-approval": func(ctx context.Context) error {
			return propagateCarePlanIDGiftCardTransactionApproval{client: giftcardsv1.NewGiftCardTransactionApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"customer-segment-import": func(ctx context.Context) error {
			return propagateCarePlanIDCustomerSegmentImport{client: customersv1.NewCustomerSegmentImportServiceClient(conn)}.Forward(ctx, rec)
		},
		"contract": func(ctx context.Context) error {
			return propagateCarePlanIDContract{client: contractsv1.NewContractServiceClient(conn)}.Forward(ctx, rec)
		},
		"storefront-session-notification": func(ctx context.Context) error {
			return propagateCarePlanIDStorefrontSessionNotification{client: storefrontv1.NewStorefrontSessionNotificationServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
