package business

import (
	"os"
	"strings"
)

const (
	legacySecretPrefix = "LUMALOOP_SECRET_"
	secretPrefix       = "LUMAFLOW_SECRET_"
	legacyScriptToken  = "LUMALOOP_CONNECTOR_TOKEN"
	scriptToken        = "LUMAFLOW_CONNECTOR_TOKEN"
)

func SecretReference(name string) string {
	if suffix, old := strings.CutPrefix(name, legacySecretPrefix); old {
		return secretPrefix + suffix
	}
	return name
}

// ConnectorEnvironment supplies the token under the name in the frozen script.
func ConnectorEnvironment(script, reference string) map[string]string {
	value := os.Getenv(SecretReference(reference))
	if value == "" {
		return nil
	}
	key := scriptToken
	if strings.Contains(script, legacyScriptToken) {
		key = legacyScriptToken
	}
	return map[string]string{key: value}
}
