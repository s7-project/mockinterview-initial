package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenRoundTrip(t *testing.T) {
	tokens := NewTokens([]byte("test-secret"), time.Hour)

	token, err := tokens.New(42)
	require.NoError(t, err)

	id, err := tokens.Parse(token)
	require.NoError(t, err)
	assert.EqualValues(t, 42, id)
}

func TestTokenRejectsTamperingAndGarbage(t *testing.T) {
	tokens := NewTokens([]byte("test-secret"), time.Hour)
	token, err := tokens.New(42)
	require.NoError(t, err)

	// different key
	other := NewTokens([]byte("other-secret"), time.Hour)
	_, err = other.Parse(token)
	assert.ErrorIs(t, err, ErrInvalidToken)

	// garbage
	_, err = tokens.Parse("not-a-token")
	assert.ErrorIs(t, err, ErrInvalidToken)

	// expired
	expired := NewTokens([]byte("test-secret"), -time.Minute)
	token, err = expired.New(42)
	require.NoError(t, err)
	_, err = tokens.Parse(token)
	assert.ErrorIs(t, err, ErrInvalidToken)
}

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("secret123")
	require.NoError(t, err)
	assert.NotEqual(t, "secret123", hash)
	assert.True(t, VerifyPassword("secret123", hash))
	assert.False(t, VerifyPassword("wrongpass", hash))
}
