package cmd

import (
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateServeSecurity(t *testing.T) {
	emptyCfg := config.Config{}
	authCfg := config.Config{
		UserAccounts: []config.UserAccount{{Username: "alice", Password: "sha256:abc"}},
	}

	// Loopback hosts are always allowed even without auth.
	assert.NoError(t, validateServeSecurity("127.0.0.1", false, emptyCfg))
	assert.NoError(t, validateServeSecurity("::1", false, emptyCfg))
	assert.NoError(t, validateServeSecurity("localhost", false, emptyCfg))

	// Non-loopback without auth or opt-in flag must fail.
	err := validateServeSecurity("0.0.0.0", false, emptyCfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--insecure-no-auth")

	// Non-loopback with user_accounts configured is allowed.
	assert.NoError(t, validateServeSecurity("0.0.0.0", false, authCfg))

	// Non-loopback with explicit --insecure-no-auth flag is allowed.
	assert.NoError(t, validateServeSecurity("0.0.0.0", true, emptyCfg))

	// Non-loopback with PAISA_INSECURE_NO_AUTH=true env is allowed.
	t.Setenv("PAISA_INSECURE_NO_AUTH", "true")
	assert.NoError(t, validateServeSecurity("0.0.0.0", false, emptyCfg))
}
