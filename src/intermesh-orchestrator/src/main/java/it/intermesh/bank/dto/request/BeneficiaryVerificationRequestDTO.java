package it.intermesh.bank.dto.request;

import com.fasterxml.jackson.databind.JsonNode;
import io.quarkus.runtime.annotations.RegisterForReflection;
import it.intermesh.bank.validation.BeneficiaryNames;

@RegisterForReflection
public class BeneficiaryVerificationRequestDTO {
    private String source_account, target_account, beneficiary_name;
    public String getSource_account() { return source_account; }
    public String getTarget_account() { return target_account; }
    public String getBeneficiary_name() { return beneficiary_name; }
    public void setSource_account(JsonNode value) { source_account=text(value); }
    public void setTarget_account(JsonNode value) { target_account=text(value); }
    public void setBeneficiary_name(JsonNode value) { beneficiary_name=BeneficiaryNames.normalize(text(value)); }
    private static String text(JsonNode value) {
        if (value == null || !value.isTextual()) throw new IllegalArgumentException("Expected text");
        return value.textValue();
    }
}
