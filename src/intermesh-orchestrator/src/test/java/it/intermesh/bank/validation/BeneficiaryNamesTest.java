package it.intermesh.bank.validation;
import org.junit.jupiter.api.Test;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.file.Files;
import java.nio.file.Path;
import static org.junit.jupiter.api.Assertions.*;
class BeneficiaryNamesTest {
 @Test void sharedLexicalContract() throws Exception {
  var vectors=new ObjectMapper().readTree(Files.readString(Path.of("../intermesh-ledger/internal/dto/testdata/beneficiaries.json")));
  for(var v:vectors.path("valid")) assertEquals(v.path("normalized").textValue(),BeneficiaryNames.normalize(v.path("input").textValue()));
  for(var v:vectors.path("invalid")) assertThrows(IllegalArgumentException.class,()->BeneficiaryNames.normalize(v.isTextual()?v.textValue():null));
 }
}
