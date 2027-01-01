package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"tembus/integration-gateway/internal/domain"
)

type dokuTransferResponse struct {
	ResponseCode       string `json:"responseCode"`
	ResponseMessage    string `json:"responseMessage"`
	ReferenceNo        string `json:"referenceNo"`
	ReferenceNumber    string `json:"referenceNumber"`
	PartnerReferenceNo string `json:"partnerReferenceNo"`
}

func dokuTransferStatus(httpStatus int, out dokuTransferResponse) (string, error) {
	switch out.ResponseCode {
	case dokuCodeTransferPaid:
		return domain.DisbursementStatusCompleted, nil
	case dokuCodeTransferPending, dokuCodeDuplicateRef, dokuCodeTransferTimeout:
		return domain.DisbursementStatusPending, nil
	}
	if httpStatus >= 500 || httpStatus == 202 {
		return domain.DisbursementStatusPending, nil
	}
	if httpStatus >= 200 && httpStatus < 300 {
		// A 2xx without an explicit PAID code is not proof the transfer failed
		// and not proof it succeeded: keep it pending for reconciliation.
		return domain.DisbursementStatusPending, nil
	}
	return "", fmt.Errorf("doku transfer rejected (http %d, code %s): %s",
		httpStatus, out.ResponseCode, strings.TrimSpace(out.ResponseMessage))
}

type dokuStatusResponse struct {
	ResponseCode            string `json:"responseCode"`
	ResponseMessage         string `json:"responseMessage"`
	LatestTransactionStatus string `json:"latestTransactionStatus"`
	OriginalReferenceNo     string `json:"originalReferenceNo"`
}

func dokuStatusMapping(latest string) (string, error) {
	switch latest {
	case "00":
		return domain.DisbursementStatusCompleted, nil
	case "03":
		return domain.DisbursementStatusPending, nil
	case "04":
		return domain.DisbursementStatusRefunded, nil
	case "06":
		return domain.DisbursementStatusFailed, nil
	default:
		return "", fmt.Errorf("doku status query returned unsupported transaction status %q", latest)
	}
}

func (d *DokuProvider) QueryDisbursement(ctx context.Context, query domain.DisbursementQuery) (*domain.DisbursementResponse, error) {
	if err := d.configured(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(query.ReferenceID) == "" {
		return nil, errors.New("DOKU disbursement query requires reference_id")
	}
	if strings.TrimSpace(query.BeneficiaryAccount) == "" {
		return nil, errors.New("DOKU disbursement query requires beneficiary_account_number")
	}
	bank, err := resolveDokuBank(query.BeneficiaryBank)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"originalPartnerReferenceNo": strings.TrimSpace(query.ReferenceID),
		"serviceCode":                dokuServiceCodeTransfer,
		"beneficiaryAccountNumber":   strings.TrimSpace(query.BeneficiaryAccount),
		"beneficiaryBankCode":        bank.Code,
	}
	status, raw, _, err := d.dokuSnapPost(ctx, dokuStatusPath, payload)
	if err != nil {
		return nil, err
	}
	var out dokuStatusResponse
	_ = json.Unmarshal(raw, &out)
	if status < 200 || status >= 300 || strings.HasPrefix(out.ResponseCode, "4") || strings.HasPrefix(out.ResponseCode, "5") {
		return nil, fmt.Errorf("doku status query rejected (http %d, code %s): %s",
			status, out.ResponseCode, strings.TrimSpace(out.ResponseMessage))
	}
	mapped, err := dokuStatusMapping(out.LatestTransactionStatus)
	if err != nil {
		return nil, err
	}
	ref := dokuFirstNonEmpty(out.OriginalReferenceNo, query.ReferenceID)
	return &domain.DisbursementResponse{Status: mapped, ReferenceID: ref}, nil
}
