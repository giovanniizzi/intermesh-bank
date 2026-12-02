package it.intermesh.bank.dto.response;

import io.quarkus.runtime.annotations.RegisterForReflection;

@RegisterForReflection
public class TransactionHistoryDTO {
    private String transaction_id;
    private String counterparty_iban;
    private String direction;
    public String getDirection() { return direction; }
    public void setDirection(String direction) { this.direction=direction; }
    private String description;
    public String getDescription() { return description; }
    public void setDescription(String description) { this.description = description; }
    private double amount;
    private String status;
    private String timestamp;
    private String settled_at;
    public String getSettled_at() { return settled_at; }
    public void setSettled_at(String settled_at) { this.settled_at=settled_at; }

    // Preserve underscored property names in getters and setters to match the Go JSON.
    public String getTransaction_id() { return transaction_id; }
    public void setTransaction_id(String transaction_id) { this.transaction_id = transaction_id; }
    
    public String getCounterparty_iban() { return counterparty_iban; }
    public void setCounterparty_iban(String counterparty_iban) { this.counterparty_iban = counterparty_iban; }

    public double getAmount() { return amount; }
    public void setAmount(double amount) { this.amount = amount; }

    public String getStatus() { return status; }
    public void setStatus(String status) { this.status = status; }

    public String getTimestamp() { return timestamp; }
    public void setTimestamp(String timestamp) { this.timestamp = timestamp; }
}