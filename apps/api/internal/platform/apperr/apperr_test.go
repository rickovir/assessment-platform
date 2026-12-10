package apperr_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/assessment-platform/api/internal/platform/apperr"
)

func TestFrom(t *testing.T) {
	t.Run("keeps app errors", func(t *testing.T) {
		err := fmt.Errorf("wrapped: %w", apperr.New(apperr.CodeNotFound, "module not found"))
		got := apperr.From(err)
		assert.Equal(t, apperr.CodeNotFound, got.Code)
		assert.Equal(t, http.StatusNotFound, got.Status())
	})
	t.Run("unknown errors become internal and hide the cause", func(t *testing.T) {
		got := apperr.From(errors.New("pq: secret detail"))
		assert.Equal(t, apperr.CodeInternal, got.Code)
		assert.Equal(t, "internal server error", got.ToBody().Error.Message)
		assert.ErrorContains(t, got, "secret detail") // still logged
	})
	t.Run("max bytes becomes 413", func(t *testing.T) {
		got := apperr.From(fmt.Errorf("bind: %w", &http.MaxBytesError{Limit: 10}))
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.Status())
	})
	t.Run("nil stays nil", func(t *testing.T) {
		assert.Nil(t, apperr.From(nil))
	})
}

func TestIs(t *testing.T) {
	assert.True(t, apperr.Is(apperr.New(apperr.CodeConflict, "x"), apperr.CodeConflict))
	assert.False(t, apperr.Is(errors.New("x"), apperr.CodeConflict))
}
