package unroll

import (
	"context"
	"errors"
	"fmt"
	"testing"

	clientlib "github.com/arkade-os/arkd/pkg/client-lib"
	"github.com/stretchr/testify/require"
)

// blockTimeStubExplorer fails every block time read with err.
type blockTimeStubExplorer struct {
	clientlib.Explorer
	err error
}

func (e blockTimeStubExplorer) GetTxBlockTime(
	context.Context, string,
) (bool, int64, error) {
	return false, 0, e.err
}

// virtualTxsStubIndexer records that the branch picked a tx to broadcast.
type virtualTxsStubIndexer struct {
	clientlib.Indexer
	requested []string
}

func (i *virtualTxsStubIndexer) GetVtxoChain(
	context.Context, clientlib.Outpoint, ...clientlib.PageOption,
) (*clientlib.VtxoChainResponse, error) {
	return &clientlib.VtxoChainResponse{Chain: []clientlib.ChainWithExpiry{{
		Txid: testTxid,
		Type: clientlib.IndexerChainedTxTypeTree,
	}}}, nil
}

func (i *virtualTxsStubIndexer) GetVirtualTxs(
	_ context.Context, txids []string, _ ...clientlib.PageOption,
) (*clientlib.VirtualTxsResponse, error) {
	i.requested = append(i.requested, txids...)
	return &clientlib.VirtualTxsResponse{}, nil
}

// TestNextRedeemTxReadError pins that only an answer from the explorer marks a tx as offchain. A
// read that ran out of time may hide a tx that is already in the mempool.
func TestNextRedeemTxReadError(t *testing.T) {
	newBranch := func(err error) (*RedeemBranch, *virtualTxsStubIndexer) {
		indexer := &virtualTxsStubIndexer{}
		return &RedeemBranch{
			branch: []clientlib.ChainWithExpiry{{
				Txid: testTxid,
				Type: clientlib.IndexerChainedTxTypeTree,
			}},
			explorer: blockTimeStubExplorer{err: err},
			indexer:  indexer,
		}, indexer
	}

	for _, readErr := range []error{context.DeadlineExceeded, context.Canceled} {
		t.Run(readErr.Error(), func(t *testing.T) {
			branch, indexer := newBranch(fmt.Errorf("read: %w", readErr))

			_, err := branch.NextRedeemTx(t.Context())
			require.ErrorIs(t, err, readErr)
			require.Empty(t, indexer.requested)

			_, err = branch.ExpiresAt(t.Context())
			require.ErrorIs(t, err, readErr)
		})
	}

	t.Run("not found", func(t *testing.T) {
		branch, indexer := newBranch(errors.New("failed to get block time: not found"))

		_, err := branch.NextRedeemTx(t.Context())
		require.Error(t, err)
		require.Equal(t, []string{testTxid}, indexer.requested)
	})
}

// TestBumpUnrollReadError pins that a bump whose reads were cut short fails. Without an error the
// caller takes the empty result as "nothing is stuck" and stops retrying.
func TestBumpUnrollReadError(t *testing.T) {
	args, _ := newTestBumpAnchorArgs(t, 10_000, 1)
	args.Explorer = blockTimeStubExplorer{err: context.DeadlineExceeded}
	args.Indexer = &virtualTxsStubIndexer{}
	args.Vtxos = []clientlib.Vtxo{{Outpoint: clientlib.Outpoint{Txid: testTxid}}}

	_, err := BumpUnroll(t.Context(), args)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
