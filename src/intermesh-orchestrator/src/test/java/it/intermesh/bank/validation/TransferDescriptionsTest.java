package it.intermesh.bank.validation;

import static org.junit.jupiter.api.Assertions.*;
import com.fasterxml.jackson.databind.ObjectMapper;
import it.intermesh.bank.dto.request.TransferRequestDTO;
import java.nio.file.Files;
import java.nio.file.Path;
import org.junit.jupiter.api.Test;

class TransferDescriptionsTest {
    @Test
    void sharedContract() throws Exception {
        var mapper = new ObjectMapper();
        var cases = mapper.readTree(Files.readString(Path.of("../intermesh-ledger/internal/dto/testdata/descriptions.json")));
        assertEquals("", mapper.readValue("{}", TransferRequestDTO.class).getDescription());
        for (var tc : cases.path("valid")) {
            var request = mapper.readValue("{\"description\":" + tc.get("input") + "}", TransferRequestDTO.class);
            assertEquals(tc.path("normalized").textValue(), request.getDescription());
            assertEquals(request.getDescription(), TransferDescriptions.normalize(request.getDescription()));
        }
        for (var input : cases.path("invalid")) {
            assertThrows(Exception.class, () -> mapper.readValue("{\"description\":" + input + "}", TransferRequestDTO.class));
        }
    }
}
