package dto

import (
	"intermesh-ledger/internal/iban"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type TransferRequestID string

var transferRequestUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (id TransferRequestID) Valid() bool {
	return transferRequestUUID.MatchString(string(id))
}

// VerifiedTransferIdentity must be constructed by a trusted authentication boundary,
// never by decoding identity fields supplied by a browser.
type VerifiedTransferIdentity struct {
	Issuer   string
	Subject  string
	OwnerKey string
}

func (i VerifiedTransferIdentity) Valid() bool {
	return validAdmissionText(i.Issuer, 2048) && validAdmissionText(i.Subject, 255) &&
		validAdmissionText(i.OwnerKey, 50)
}

type TransferIntent struct {
	RequestID                     TransferRequestID
	SourceAccountID               string
	Destination                   string
	BeneficiaryName               string
	Description                   string
	Amount                        Amount
	AllowDuplicatePendingTransfer bool
}

func (i TransferIntent) Valid() bool {
	return i.RequestID.Valid() && i.ValidBeneficiary() && i.Amount.Valid(false) && ValidDescription(i.Description)
}

func (i TransferIntent) ValidBeneficiary() bool {
	return validReferenceID(i.SourceAccountID) && iban.Valid(i.Destination) &&
		iban.Normalize(i.Destination) == i.Destination && validBeneficiary(i.BeneficiaryName)
}

func validBeneficiary(value string) bool {
	normalized, err := NormalizeBeneficiary(value)
	return err == nil && normalized == value
}

func validAdmissionText(value string, maximum int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" &&
		utf8.RuneCountInString(value) <= maximum && !strings.ContainsFunc(value, unicode.IsControl)
}

type AdmissionDecision string

const (
	AdmissionAdmitted AdmissionDecision = "ADMITTED"
	AdmissionRejected AdmissionDecision = "REJECTED"
)

type TransferRejectionCode string

const (
	DuplicateApprovalRequired    TransferRejectionCode = "DUPLICATE_APPROVAL_REQUIRED"
	DuplicateApprovalNotEligible TransferRejectionCode = "DUPLICATE_APPROVAL_NOT_ELIGIBLE"
	DuplicateExceptionUsed       TransferRejectionCode = "DUPLICATE_EXCEPTION_USED"
	ActiveCycleBlocked           TransferRejectionCode = "ACTIVE_CYCLE_BLOCKED"
	ActiveCycleConflict          TransferRejectionCode = "ACTIVE_CYCLE_CONFLICT"
	InsufficientFunds            TransferRejectionCode = "INSUFFICIENT_FUNDS"
	DestinationUnavailable       TransferRejectionCode = "DESTINATION_UNAVAILABLE"
	BeneficiaryNoMatch           TransferRejectionCode = "BENEFICIARY_NO_MATCH"
	SelfTransferNotAllowed       TransferRejectionCode = "SELF_TRANSFER_NOT_ALLOWED"
)

func (c TransferRejectionCode) Valid() bool {
	switch c {
	case DuplicateApprovalRequired, DuplicateApprovalNotEligible, DuplicateExceptionUsed,
		ActiveCycleBlocked, ActiveCycleConflict, InsufficientFunds, DestinationUnavailable, BeneficiaryNoMatch, SelfTransferNotAllowed:
		return true
	}
	return false
}

type TransferAdmissionResult struct {
	RequestID                TransferRequestID
	BeneficiaryName          string
	Description              string
	Decision                 AdmissionDecision
	RejectionCode            TransferRejectionCode
	TransactionID            string
	TransactionState         string
	NewTransactionCreated    bool
	DuplicatePendingApproved bool
	MatchingPendingCount     int
}
