package workflowactivities

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/miguellzzz72-source/tract/internal/providers"
	"github.com/miguellzzz72-source/tract/workflow"
)

func paymentActivityError(provider providers.Provider, operation string, err error) error {
	if err == nil {
		return nil
	}
	class := provider.Classify(err)
	wrapped := fmt.Errorf("%s: %w", operation, err)
	if class == providers.ErrorClassTerminal {
		return workflow.Permanent(wrapped)
	}
	return wrapped
}

func requireIdempotencyKey(key string) error {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(key) != key {
		return invalidPaymentInput("idempotency_key", "must be a nonempty string without surrounding whitespace")
	}
	return nil
}

func paymentOutput(idKey string, id providers.ExternalID, amount providers.Money, state providers.PaymentState) (map[string]any, error) {
	if strings.TrimSpace(string(id)) == "" || strings.TrimSpace(string(id)) != string(id) {
		return nil, fmt.Errorf("provider response omitted a valid external ID")
	}
	output, err := paymentDetailsOutput(amount, state)
	if err != nil {
		return nil, err
	}
	output[idKey] = string(id)
	return output, nil
}

func paymentDetailsOutput(amount providers.Money, state providers.PaymentState) (map[string]any, error) {
	if state == "" {
		return nil, fmt.Errorf("provider response omitted payment state")
	}
	if err := amount.Validate(); err != nil {
		return nil, fmt.Errorf("provider response contains invalid amount: %v", err)
	}
	if !currencyCode(amount.Currency) {
		return nil, fmt.Errorf("provider response contains invalid currency")
	}
	return map[string]any{
		"status":       string(state),
		"amount_minor": amount.MinorUnits.String(),
		"currency":     amount.Currency,
		"precision":    amount.Precision,
	}, nil
}

func paymentInitiate(registry *providers.Registry) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		provider, providerName, err := resolvePaymentProvider(registry, in)
		if err != nil {
			return nil, err
		}
		args, err := resolvePaymentInput(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.initiate input", err)
		}
		if err := requireIdempotencyKey(in.IdempotencyKey); err != nil {
			return nil, paymentActivityError(provider, "payment.initiate input", err)
		}
		if args.method.Type == "" {
			return nil, paymentActivityError(provider, "payment.initiate input", invalidPaymentInput("method", "is required"))
		}
		if err := providers.CheckSupport(provider, providers.OperationInitiate, args.method.Type, args.amount.Currency); err != nil {
			return nil, paymentActivityError(provider, "payment.initiate input", err)
		}
		result, err := provider.InitiatePayment(ctx, providers.InitiatePaymentRequest{
			Amount: args.amount, IdempotencyKey: in.IdempotencyKey, Method: args.method,
			Description: args.description, ExpiresIn: args.expiresIn,
		})
		if err != nil {
			return nil, paymentActivityError(provider, "payment.initiate", err)
		}
		output, err := paymentOutput("payment_id", result.PaymentID, result.Amount, result.State)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.initiate result", err)
		}
		if result.Action.RedirectURL != "" {
			output["redirect_url"] = result.Action.RedirectURL
		}
		if result.Action.PixCopyPaste != "" {
			output["pix_copy_paste"] = result.Action.PixCopyPaste
		}
		if result.Action.QRCodeBase64 != "" {
			output["qr_code_base64"] = result.Action.QRCodeBase64
		}
		if !result.Action.ExpiresAt.IsZero() {
			output["expires_at"] = result.Action.ExpiresAt.UTC().Format(time.RFC3339Nano)
		}
		output["provider"] = providerName
		return output, nil
	}
}

func paymentAuthorize(registry *providers.Registry) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		provider, providerName, err := resolvePaymentProvider(registry, in)
		if err != nil {
			return nil, err
		}
		args, err := resolvePaymentInput(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.authorize input", err)
		}
		if err := requireIdempotencyKey(in.IdempotencyKey); err != nil {
			return nil, paymentActivityError(provider, "payment.authorize input", err)
		}
		if args.method.Type == "" {
			return nil, paymentActivityError(provider, "payment.authorize input", invalidPaymentInput("method", "is required"))
		}
		if err := providers.CheckSupport(provider, providers.OperationAuthorize, args.method.Type, args.amount.Currency); err != nil {
			return nil, paymentActivityError(provider, "payment.authorize input", err)
		}
		result, err := provider.Authorize(ctx, providers.AuthorizeRequest{
			Amount: args.amount, IdempotencyKey: in.IdempotencyKey, Method: args.method,
			Description: args.description, ExpiresIn: args.expiresIn,
		})
		if err != nil {
			return nil, paymentActivityError(provider, "payment.authorize", err)
		}
		output, err := paymentOutput("authorization_id", result.AuthorizationID, result.Amount, result.State)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.authorize result", err)
		}
		output["provider"] = providerName
		return output, nil
	}
}

func paymentCapture(registry *providers.Registry) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		provider, providerName, err := resolvePaymentProvider(registry, in)
		if err != nil {
			return nil, err
		}
		args, err := resolvePaymentInput(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.capture input", err)
		}
		if err := providers.CheckSupport(provider, providers.OperationCapture, "", args.amount.Currency); err != nil {
			return nil, paymentActivityError(provider, "payment.capture input", err)
		}
		resolver, err := newPaymentInputResolver(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.capture input", err)
		}
		authorizationID, err := resolver.requiredID("authorization_id")
		if err != nil {
			return nil, paymentActivityError(provider, "payment.capture input", err)
		}
		result, err := provider.Capture(ctx, authorizationID, args.amount)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.capture", err)
		}
		output, err := paymentOutput("capture_id", result.CaptureID, result.Amount, result.State)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.capture result", err)
		}
		output["provider"] = providerName
		return output, nil
	}
}

func paymentRefund(registry *providers.Registry) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		provider, providerName, err := resolvePaymentProvider(registry, in)
		if err != nil {
			return nil, err
		}
		args, err := resolvePaymentInput(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.refund input", err)
		}
		if err := providers.CheckSupport(provider, providers.OperationRefund, "", args.amount.Currency); err != nil {
			return nil, paymentActivityError(provider, "payment.refund input", err)
		}
		resolver, err := newPaymentInputResolver(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.refund input", err)
		}
		paymentID, err := resolver.requiredID("payment_id")
		if err != nil {
			return nil, paymentActivityError(provider, "payment.refund input", err)
		}
		result, err := provider.Refund(ctx, paymentID, args.amount)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.refund", err)
		}
		var output map[string]any
		if result.RefundID == "" {
			if result.State != providers.PaymentStateRefunded {
				err = fmt.Errorf("provider response omitted refund ID")
			} else {
				output, err = paymentDetailsOutput(result.Amount, result.State)
			}
		} else {
			output, err = paymentOutput("refund_id", result.RefundID, result.Amount, result.State)
		}
		if err != nil {
			return nil, paymentActivityError(provider, "payment.refund result", err)
		}
		if result.PaymentID != paymentID {
			return nil, paymentActivityError(provider, "payment.refund result", fmt.Errorf("provider response original payment ID did not match request"))
		}
		output["payment_id"] = string(result.PaymentID)
		output["provider"] = providerName
		return output, nil
	}
}

func paymentPayout(registry *providers.Registry) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		provider, providerName, err := resolvePaymentProvider(registry, in)
		if err != nil {
			return nil, err
		}
		args, err := resolvePaymentInput(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.payout input", err)
		}
		if err := requireIdempotencyKey(in.IdempotencyKey); err != nil {
			return nil, paymentActivityError(provider, "payment.payout input", err)
		}
		if err := providers.CheckSupport(provider, providers.OperationPayout, "", args.amount.Currency); err != nil {
			return nil, paymentActivityError(provider, "payment.payout input", err)
		}
		args.destination, err = resolvePaymentDestination(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.payout input", err)
		}
		result, err := provider.Payout(ctx, providers.PayoutRequest{
			Amount: args.amount, IdempotencyKey: in.IdempotencyKey, Destination: args.destination, Description: args.description,
		})
		if err != nil {
			return nil, paymentActivityError(provider, "payment.payout", err)
		}
		output, err := paymentOutput("payout_id", result.PayoutID, result.Amount, result.State)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.payout result", err)
		}
		output["provider"] = providerName
		return output, nil
	}
}

func paymentTransfer(registry *providers.Registry) workflow.Activity {
	return func(ctx context.Context, in workflow.ActivityInput) (map[string]any, error) {
		provider, providerName, err := resolvePaymentProvider(registry, in)
		if err != nil {
			return nil, err
		}
		args, err := resolvePaymentInput(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.transfer input", err)
		}
		if err := requireIdempotencyKey(in.IdempotencyKey); err != nil {
			return nil, paymentActivityError(provider, "payment.transfer input", err)
		}
		if err := providers.CheckSupport(provider, providers.OperationTransfer, "", args.amount.Currency); err != nil {
			return nil, paymentActivityError(provider, "payment.transfer input", err)
		}
		args.destination, err = resolvePaymentDestination(in)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.transfer input", err)
		}
		result, err := provider.Transfer(ctx, providers.TransferRequest{
			Amount: args.amount, IdempotencyKey: in.IdempotencyKey, Destination: args.destination, Description: args.description,
		})
		if err != nil {
			return nil, paymentActivityError(provider, "payment.transfer", err)
		}
		output, err := paymentOutput("transfer_id", result.TransferID, result.Amount, result.State)
		if err != nil {
			return nil, paymentActivityError(provider, "payment.transfer result", err)
		}
		output["provider"] = providerName
		return output, nil
	}
}
