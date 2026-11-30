package business

import "testing"

func TestConnectorEnvironmentUsesCurrentSecretForFrozenScripts(t *testing.T) {
	const testValue = "synthetic"
	const connectorName = "REVIEW"
	t.Setenv(secretPrefix+connectorName, testValue)
	legacy := ConnectorEnvironment(legacyScriptToken, legacySecretPrefix+connectorName)
	if len(legacy) != 1 || legacy[legacyScriptToken] != testValue {
		t.Fatal("frozen script did not receive its expected connector environment")
	}
	current := ConnectorEnvironment(scriptToken, secretPrefix+connectorName)
	if len(current) != 1 || current[scriptToken] != testValue {
		t.Fatal("new script did not receive the canonical connector environment")
	}
}
