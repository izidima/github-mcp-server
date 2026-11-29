package oauth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPromptCapabilityHelpersTolerateNil(t *testing.T) {
	assert.False(t, canPromptURL(nil))
	assert.False(t, canPromptForm(nil))

	p := &fakePrompter{urlCapable: true, formCapable: false}
	assert.True(t, canPromptURL(p))
	assert.False(t, canPromptForm(p))

	p = &fakePrompter{urlCapable: false, formCapable: true}
	assert.False(t, canPromptURL(p))
	assert.True(t, canPromptForm(p))
}

func TestAwaitTokenRejectsEmptyFlowID(t *testing.T) {
	m := newManager(t, newFakeGitHub(t))

	_, err := m.AwaitToken(context.Background(), "")
	assert.ErrorIs(t, err, ErrStaleAuthorizationFlow)
}

func TestAwaitTokenHonoursContextCancellation(t *testing.T) {
	f := newFakeGitHub(t)
	m := newManager(t, f)
	m.openURL = func(string) error { return errors.New("no browser") }

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	out, err := m.Authenticate(ctx, nil)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.NotEmpty(t, out.FlowID)
	t.Cleanup(func() { m.Cancel(out.FlowID) })

	// The user never opens the URL, so waiting must end with the caller's context.
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer waitCancel()

	awaited, err := m.AwaitToken(waitCtx, out.FlowID)
	assert.Nil(t, awaited)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, m.AccessToken())
}
