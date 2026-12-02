package handler

import (
	"context"
	"intermesh-ledger/internal/dto"
	"mime"
	"net/http"
	"strings"
)

type beneficiaryRepository interface {
	VerifyBeneficiary(context.Context, dto.VerifiedTransferIdentity, dto.TransferIntent) (dto.BeneficiaryVerification, error)
}

func registerBeneficiary(mux *http.ServeMux, repo beneficiaryRepository) {
	mux.HandleFunc("POST /v1/ledger/beneficiaries/verify", func(w http.ResponseWriter, r *http.Request) {
		identity, ok := orchestratorIdentityContext(r)
		if !ok {
			transferError(w, 401, "INVALID_IDENTITY_CONTEXT", "Valid Orchestrator identity context is required")
			return
		}
		media, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || (parameters["charset"] != "" && !strings.EqualFold(parameters["charset"], "utf-8")) {
			transferError(w, 415, "UNSUPPORTED_MEDIA_TYPE", "A UTF-8 JSON request is required")
			return
		}
		intent, err := decodeIntent(w, r, true)
		if err != nil || !intent.ValidBeneficiary() {
			transferError(w, 400, "INVALID_TRANSFER_REQUEST", "Invalid verification request")
			return
		}
		result, err := repo.VerifyBeneficiary(r.Context(), identity, intent)
		if err != nil {
			writeTransferFailure(w, err)
			return
		}
		transferJSON(w, 200, result)
	})
}
