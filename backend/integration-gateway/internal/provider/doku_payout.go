package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"tembus/integration-gateway/internal/domain"
	"unicode/utf8"
)

const (
	dokuInquiryPath  = "/snap/v1.1/emoney/bank-account-inquiry"
	dokuTransferPath = "/snap/v1.1/emoney/transfer-bank"
	dokuStatusPath   = "/snap/v1.1/qr/qr-mpm-status"

	dokuServiceCodeTransfer = "43"
	dokuCodeInquiryOK       = "2004200"
	dokuCodeTransferPaid    = "2004300"
	dokuCodeTransferPending = "2024300"
	dokuCodeDuplicateRef    = "4094301"
	dokuCodeTransferTimeout = "5044300"
)

type dokuPayoutDetails struct {
	referenceID      string
	amountValue      string
	currency         string
	account          string
	bankCode         string
	channelCode      string
	accountName      string
	firstName        string
	lastName         string
	phone            string
	customerNumber   string
	senderCountry    string
	senderFirstName  string
	senderLastName   string
	senderPersonalID string
	senderIDType     string
	remark           string
}

func dokuField(label, raw string, max int, required bool) (string, error) {
	value := strings.TrimSpace(raw)
	if required && value == "" {
		return "", fmt.Errorf("DOKU payout requires %s", label)
	}
	if max > 0 && utf8.RuneCountInString(value) > max {
		return "", fmt.Errorf("DOKU payout %s exceeds %d characters", label, max)
	}
	return value, nil
}

func dokuFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func dokuNormalizePhone(raw string) string {
	replacer := strings.NewReplacer(" ", "", "-", "", "+", "")
	return replacer.Replace(strings.TrimSpace(raw))
}

func dokuPayoutDetailsFrom(req domain.DisbursementRequest) (dokuPayoutDetails, error) {
	var p dokuPayoutDetails
	if strings.TrimSpace(req.ReferenceID) == "" {
		return p, errors.New("DOKU payout requires reference_id")
	}
	if req.Amount <= 0 {
		return p, errors.New("DOKU payout requires a positive amount")
	}
	if utf8.RuneCountInString(req.ReferenceID) > 64 {
		return p, errors.New("DOKU payout reference_id exceeds 64 characters")
	}
	bank, err := resolveDokuBank(req.BeneficiaryBank)
	if err != nil {
		return p, err
	}
	p.referenceID = strings.TrimSpace(req.ReferenceID)
	p.bankCode = bank.Code
	p.amountValue = strconv.FormatInt(req.Amount, 10) + ".00"
	currency := strings.ToUpper(dokuFirstNonEmpty(req.Currency, "IDR"))
	if len(currency) != 3 {
		return p, errors.New("DOKU payout currency must be a 3-letter code")
	}
	p.currency = currency
	if p.account, err = dokuField("beneficiary account number", req.BeneficiaryAccount, 32, true); err != nil {
		return p, err
	}
	p.channelCode = dokuFirstNonEmpty(req.ChannelCode, dokuEnvOr("DOKU_PAYOUT_CHANNEL_CODE", ""))
	if bank.IsEWallet {
		if p.channelCode == "" {
			p.channelCode = bank.Channel
		} else if p.channelCode != "07" {
			return p, errors.New("DOKU e-wallet payout requires channel code 07")
		}
	}
	if p.channelCode, err = dokuField("channel code", p.channelCode, 5, false); err != nil {
		return p, err
	}
	if p.accountName, err = dokuField("beneficiary account name", req.BeneficiaryName, 64, true); err != nil {
		return p, err
	}
	first := strings.TrimSpace(req.BeneficiaryFirstName)
	last := strings.TrimSpace(req.BeneficiaryLastName)
	if first == "" || last == "" {
		words := strings.Fields(p.accountName)
		if first == "" && len(words) > 0 {
			first = words[0]
		}
		if last == "" && len(words) > 1 {
			last = strings.Join(words[1:], " ")
		}
	}
	if first, err = dokuField("beneficiary first name", first, 64, true); err != nil {
		return p, err
	}
	if last, err = dokuField("beneficiary last name", last, 64, true); err != nil {
		return p, err
	}
	phone := dokuNormalizePhone(dokuFirstNonEmpty(req.BeneficiaryPhone, req.CustomerNumber, os.Getenv("DOKU_PAYOUT_CUSTOMER_NUMBER")))
	customer := dokuNormalizePhone(dokuFirstNonEmpty(req.CustomerNumber, req.BeneficiaryPhone, phone))
	if phone == "" {
		return p, errors.New("DOKU payout requires beneficiary phone number (beneficiary_phone or DOKU_PAYOUT_CUSTOMER_NUMBER)")
	}
	if customer == "" {
		return p, errors.New("DOKU payout requires customer number (customer_number or DOKU_PAYOUT_CUSTOMER_NUMBER)")
	}
	if len(phone) > 20 {
		return p, errors.New("DOKU payout beneficiary phone exceeds 20 characters")
	}
	if len(customer) > 32 {
		return p, errors.New("DOKU payout customer number exceeds 32 characters")
	}
	p.phone = phone
	p.customerNumber = customer
	p.firstName = first
	p.lastName = last
	p.senderCountry = strings.ToUpper(dokuFirstNonEmpty(req.SenderCountryCode, os.Getenv("DOKU_SENDER_COUNTRY_CODE"), "ID"))
	if p.senderCountry, err = dokuField("sender country code", p.senderCountry, 3, true); err != nil {
		return p, err
	}
	if len(p.senderCountry) != 2 {
		return p, errors.New("DOKU payout sender country code must be a two-letter ISO code")
	}
	if p.senderFirstName, err = dokuField("sender first name (sender_first_name or DOKU_SENDER_FIRST_NAME)",
		dokuFirstNonEmpty(req.SenderFirstName, os.Getenv("DOKU_SENDER_FIRST_NAME")), 64, true); err != nil {
		return p, err
	}
	if p.senderLastName, err = dokuField("sender last name (sender_last_name or DOKU_SENDER_LAST_NAME)",
		dokuFirstNonEmpty(req.SenderLastName, os.Getenv("DOKU_SENDER_LAST_NAME")), 64, true); err != nil {
		return p, err
	}
	if p.senderPersonalID, err = dokuField("sender personal id (sender_personal_id or DOKU_SENDER_PERSONAL_ID)",
		dokuFirstNonEmpty(req.SenderPersonalID, os.Getenv("DOKU_SENDER_PERSONAL_ID")), 32, true); err != nil {
		return p, err
	}
	idType := strings.ToUpper(dokuFirstNonEmpty(req.SenderPersonalIDType, os.Getenv("DOKU_SENDER_PERSONAL_ID_TYPE"), "KTP"))
	if idType != "KTP" && idType != "PASSPORT" {
		return p, fmt.Errorf("DOKU payout sender personal id type %q must be KTP or PASSPORT", idType)
	}
	p.senderIDType = idType
	p.remark, err = dokuField("remark", req.Notes, 255, false)
	if err != nil {
		return p, err
	}
	return p, nil
}

func (p dokuPayoutDetails) amount() map[string]string {
	return map[string]string{"value": p.amountValue, "currency": p.currency}
}

type dokuInquiryResponse struct {
	ResponseCode    string `json:"responseCode"`
	ResponseMessage string `json:"responseMessage"`
	SessionID       string `json:"sessionId"`
}

func (d *DokuProvider) dokuInquiry(ctx context.Context, p dokuPayoutDetails) (string, error) {
	additional := map[string]any{
		"beneficiaryBankCode":    p.bankCode,
		"beneficiaryAccountName": p.accountName,
		"senderCountryCode":      p.senderCountry,
	}
	if p.channelCode != "" {
		additional["channelCode"] = p.channelCode
	}
	inquiryRef := p.referenceID + "-INQ"
	if utf8.RuneCountInString(inquiryRef) > 64 {
		inquiryRef = p.referenceID
	}
	payload := map[string]any{
		"partnerReferenceNo":       inquiryRef,
		"customerNumber":           p.customerNumber,
		"beneficiaryAccountNumber": p.account,
		"beneficiaryBankCode":      p.bankCode,
		"amount":                   p.amount(),
		"additionalInfo":           additional,
	}
	status, raw, _, err := d.dokuSnapPost(ctx, dokuInquiryPath, payload)
	if err != nil {
		return "", err
	}
	var out dokuInquiryResponse
	_ = json.Unmarshal(raw, &out)
	if status < 200 || status >= 300 || out.ResponseCode != dokuCodeInquiryOK || strings.TrimSpace(out.SessionID) == "" {
		return "", fmt.Errorf("doku account inquiry rejected (http %d, code %s): %s",
			status, out.ResponseCode, strings.TrimSpace(out.ResponseMessage))
	}
	return out.SessionID, nil
}

func (d *DokuProvider) CreateDisbursement(ctx context.Context, req domain.DisbursementRequest) (*domain.DisbursementResponse, error) {
	if err := d.configured(); err != nil {
		return nil, err
	}
	p, err := dokuPayoutDetailsFrom(req)
	if err != nil {
		return nil, err
	}
	sessionID, err := d.dokuInquiry(ctx, p)
	if err != nil {
		return nil, err
	}
	additional := map[string]any{
		"beneficiaryFirstName":   p.firstName,
		"beneficiaryLastName":    p.lastName,
		"beneficiaryPhoneNumber": p.phone,
		"beneficiaryAccountName": p.accountName,
		"senderCountryCode":      p.senderCountry,
		"senderFirstName":        p.senderFirstName,
		"senderLastName":         p.senderLastName,
		"senderPersonalId":       p.senderPersonalID,
		"senderPersonalIdType":   p.senderIDType,
	}
	if p.channelCode != "" {
		additional["channelCode"] = p.channelCode
	}
	if p.remark != "" {
		additional["remark"] = p.remark
	}
	payload := map[string]any{
		"partnerReferenceNo":       p.referenceID,
		"customerNumber":           p.customerNumber,
		"beneficiaryAccountNumber": p.account,
		"beneficiaryBankCode":      p.bankCode,
		"amount":                   p.amount(),
		"sessionId":                sessionID,
		"additionalInfo":           additional,
	}
	status, raw, sent, err := d.dokuSnapPost(ctx, dokuTransferPath, payload)
	if err != nil {
		if sent {
			// The transfer may have reached DOKU; never report a definite
			// failure that could trigger a reversal or second transfer.
			return &domain.DisbursementResponse{Status: domain.DisbursementStatusPending, ReferenceID: p.referenceID}, nil
		}
		return nil, err
	}
	var out dokuTransferResponse
	_ = json.Unmarshal(raw, &out)
	mapped, err := dokuTransferStatus(status, out)
	if err != nil {
		return nil, err
	}
	providerRef := dokuFirstNonEmpty(out.ReferenceNo, out.ReferenceNumber, out.PartnerReferenceNo, p.referenceID)
	return &domain.DisbursementResponse{Status: mapped, ReferenceID: providerRef}, nil
}
