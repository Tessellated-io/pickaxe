package tx

import (
	"context"
	"fmt"
	"math"

	cosmosmath "cosmossdk.io/math"
	"github.com/cosmos/cosmos-sdk/client"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdktypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"

	cosmoscrypto "github.com/tessellated-io/pickaxe/cosmos/crypto"
	"github.com/tessellated-io/pickaxe/cosmos/gas"
	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/safeconv"
	"github.com/tessellated-io/pickaxe/syncx"
	"github.com/tessellated-io/pickaxe/traceid"
)

type builder struct {
	authClient        rpc.AuthClient
	gasManager        gas.Manager
	nodeClient        rpc.NodeClient
	signer            crypto.Signer
	simulationManager SimulationManager
	txConfig          client.TxConfig

	// Lazily fetched and cached values
	signerPublicKeyBytes syncx.LazyValue[[]byte]
	signerKeyAlgorithm   syncx.LazyValue[crypto.KeyAlgorithm]
	signerPublicKey      syncx.LazyValue[cryptotypes.PubKey]
	signerAddress        syncx.LazyValue[string]

	logger *log.Logger
}

var _ Builder = (*builder)(nil)

func NewBuilder(
	authClient rpc.AuthClient,
	gasManager gas.Manager,
	nodeClient rpc.NodeClient,
	signer crypto.Signer,
	simulationManager SimulationManager,
	txConfig client.TxConfig,
	logger *log.Logger,
) Builder {
	b := &builder{
		authClient:        authClient,
		gasManager:        gasManager,
		nodeClient:        nodeClient,
		signer:            signer,
		simulationManager: simulationManager,
		txConfig:          txConfig,

		logger: logger.With("module", "cosmos_tx_builder"),
	}

	// Setup lazy fetchers
	b.signerPublicKeyBytes = syncx.NewLazyValue(b.signer.PublicKey)
	b.signerKeyAlgorithm = syncx.NewLazyValue(b.signer.KeyAlgorithm)
	b.signerPublicKey = syncx.NewLazyValue(b.getSignerPublicKey)
	b.signerAddress = syncx.NewLazyValue(b.getSignerAddress)

	return b
}

// Builder

func (b *builder) BuildSignedTransaction(
	ctx context.Context,
	msgs []sdktypes.Msg,
	memo string,
	timeoutBlockHeight uint64,
	traceId traceid.TraceId,
) ([]byte, error) {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("building transactions from messages")

	// Get the chain id
	chainId, err := b.nodeClient.ChainId(ctx, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get chain id when building tx: %w", err)
	}

	// Get signer pubkey
	signerPublicKey, err := b.signerPublicKey.Get(ctx, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get signer public key when building tx: %w", err)
	}

	// Get signer address and signing information
	signerAddress, err := b.signerAddress.Get(ctx, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get signer address when building tx: %w", err)
	}
	logger = logger.With("address", signerAddress)
	logger.Debug("determined signer address")

	signerAccount, err := b.authClient.Account(ctx, signerAddress, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get signer account for %s when building tx: %w", signerAddress, err)
	}
	accountNumber := signerAccount.AccountNumber()
	sequence := signerAccount.Sequence()
	logger = logger.With("account", accountNumber, "sequence", sequence)
	logger.Debug("retrieved signing info for account")

	// Construct the transaction
	txBuilder := b.txConfig.NewTxBuilder()
	if err := txBuilder.SetMsgs(msgs...); err != nil {
		return nil, fmt.Errorf("unable to set transaction messages: %w", err)
	}
	txBuilder.SetMemo(memo)
	txBuilder.SetTimeoutHeight(timeoutBlockHeight)

	// Setup signing parameters
	signMode := signing.SignMode_SIGN_MODE_DIRECT
	sigData := &signing.SingleSignatureData{
		SignMode:  signMode,
		Signature: nil,
	}
	sig := signing.SignatureV2{
		PubKey:   signerPublicKey,
		Data:     sigData,
		Sequence: sequence,
	}
	if err := txBuilder.SetSignatures(sig); err != nil {
		return nil, fmt.Errorf("unable to set signer information: %w", err)
	}

	// Get gas parameters
	gasParameters, err := b.gasManager.GasParameters(ctx, chainId, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get gas parameters when building transaction: %w", err)
	}

	// Simulate and setup gas parameters
	unsignedTxBytes, err := b.txConfig.TxEncoder()(txBuilder.GetTx())
	if err != nil {
		return nil, fmt.Errorf("unable to encode unsigned transaction: %w", err)
	}
	gasLimit, err := b.simulationManager.GasRecommendationForTxBytes(
		ctx,
		unsignedTxBytes,
		gasParameters.GasFactor(),
		traceId,
	)
	if err != nil {
		return nil, fmt.Errorf("unable to estimate gas: %w", err)
	}
	txBuilder.SetGasLimit(gasLimit)

	// Set the fees for the transaction based on the gas limit
	gasPrice := gasParameters.GasPrice()
	if gasPrice < 0 || math.IsNaN(gasPrice) || math.IsInf(gasPrice, 0) {
		return nil, fmt.Errorf("invalid gas price: %f", gasPrice)
	}

	feeAmount, err := safeconv.Float64ToUint64(
		math.Ceil(float64(gasLimit) * gasPrice),
	)
	if err != nil {
		return nil, fmt.Errorf("unable to calculate fees for tx: %w", err)
	}

	feeDenom := gasParameters.Denom()
	if err := sdktypes.ValidateDenom(feeDenom); err != nil {
		return nil, fmt.Errorf("invalid fee denomination: %w", err)
	}
	fees := []sdktypes.Coin{
		{
			Denom:  feeDenom,
			Amount: cosmosmath.NewIntFromUint64(feeAmount),
		},
	}
	txBuilder.SetFeeAmount(fees)

	// Sign the transaction
	signerData := authsigning.SignerData{
		ChainID:       chainId.String(),
		AccountNumber: accountNumber,
		Sequence:      sequence,
		Address:       signerAddress,
		PubKey:        signerPublicKey,
	}

	signBytes, err := authsigning.GetSignBytesAdapter(
		ctx,
		b.txConfig.SignModeHandler(),
		signMode,
		signerData,
		txBuilder.GetTx(),
	)
	if err != nil {
		return nil, fmt.Errorf("unable to generate sign bytes: %w", err)
	}

	signature, err := b.signer.Sign(ctx, signBytes, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to sign transaction: %w", err)
	}

	sigData.Signature = signature

	if err := txBuilder.SetSignatures(sig); err != nil {
		return nil, fmt.Errorf("unable to set transaction signature: %w", err)
	}

	// Encode tx bytes
	txBytes, err := b.txConfig.TxEncoder()(txBuilder.GetTx())
	if err != nil {
		return nil, fmt.Errorf("unable to encode signed transaction: %w", err)
	}

	return txBytes, nil
}

// Helpers

func (b *builder) getSignerPublicKey(ctx context.Context, traceId traceid.TraceId) (cryptotypes.PubKey, error) {
	publicKeyBytes, err := b.signerPublicKeyBytes.Get(ctx, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get public key of signer: %w", err)
	}
	keyAlgorithm, err := b.signerKeyAlgorithm.Get(ctx, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get key algorithm of signer: %w", err)
	}

	return cosmoscrypto.PublicKeyFromPublicKeyBytes(ctx, publicKeyBytes, keyAlgorithm)
}

func (b *builder) getSignerAddress(ctx context.Context, traceId traceid.TraceId) (string, error) {
	publicKeyBytes, err := b.signerPublicKeyBytes.Get(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get public key of signer: %w", err)
	}
	keyAlgorithm, err := b.signerKeyAlgorithm.Get(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get key algorithm of signer: %w", err)
	}

	// Get the address prefix for the signer
	addressPrefix, err := b.authClient.Bech32Prefix(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get address prefix for signer: %w", err)
	}

	// Derive an address
	address, err := cosmoscrypto.AddressFromPublicKeyBytes(ctx, addressPrefix, publicKeyBytes, keyAlgorithm)
	if err != nil {
		return "", fmt.Errorf("unable to derive address for signer: %w", err)
	}

	return address, nil
}
