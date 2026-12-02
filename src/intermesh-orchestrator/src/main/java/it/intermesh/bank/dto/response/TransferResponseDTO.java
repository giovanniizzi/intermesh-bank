package it.intermesh.bank.dto.response;

import io.quarkus.runtime.annotations.RegisterForReflection;

@RegisterForReflection
public class TransferResponseDTO {
    private LedgerTransferResponseDTO ledgerTransferResponseDTO;
    private final String description;
    public String getDescription() { return description; }

    public TransferResponseDTO(LedgerTransferResponseDTO ledgerTransferResponseDTO, String description) {
        this.description = description;
        this.ledgerTransferResponseDTO = ledgerTransferResponseDTO;
    }

    public LedgerTransferResponseDTO getLedgerTransferResponseDTO() {
        return ledgerTransferResponseDTO;
    }
    public void setLedgerTransferResponseDTO(LedgerTransferResponseDTO ledgerTransferResponseDTO) {
        this.ledgerTransferResponseDTO = ledgerTransferResponseDTO;
    }
}
