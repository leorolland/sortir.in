package requests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChunkCount(t *testing.T) {
	require.Zero(t, chunkCount(0))
	require.Zero(t, chunkCount(-1))
	require.Equal(t, 1, chunkCount(1))
	require.Equal(t, 1, chunkCount(SitemapChunkSize-1))
	require.Equal(t, 1, chunkCount(SitemapChunkSize))
	require.Equal(t, 2, chunkCount(SitemapChunkSize+1))
	// Today's real data: ~47k live events → 2 chunks (ADR 0013).
	require.Equal(t, 2, chunkCount(47451))
	require.Equal(t, 3, chunkCount(3*SitemapChunkSize))
}
