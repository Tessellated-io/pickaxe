package tx

import (
	"context"
	"fmt"

	"github.com/cosmos/cosmos-sdk/client"
	sdktypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	cosmoscrypto "github.com/tessellated-io/pickaxe/cosmos/crypto"
	"github.com/tessellated-io/pickaxe/cosmos/gas"
	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/syncx"
	"github.com/tessellated-io/pickaxe/traceid"
)

type builder struct {
	authClient        rpc.AuthClient
	gasManager        gas.Manager
	signer            crypto.Signer
	simulationManager SimulationManager
	txConfig          client.TxConfig

	// Lazily fetched and cached values
	signerAddress        syncx.LazyValue[string]
	signerKeyAlgorithm   syncx.LazyValue[crypto.KeyAlgorithm]
	signerPublicKeyBytes syncx.LazyValue[[]byte]

	logger *log.Logger
}

var _ Builder = (*builder)(nil)

func NewBuilder(
	authClient rpc.AuthClient,
	gasManager gas.Manager,
	signer crypto.Signer,
	simulationManager SimulationManager,
	txConfig client.TxConfig,
	logger *log.Logger,
) Builder {
	b := &builder{
		authClient:        authClient,
		gasManager:        gasManager,
		signer:            signer,
		simulationManager: simulationManager,
		txConfig:          txConfig,

		logger: logger.With("module", "cosmos_tx_builder"),
	}

	// Setup lazy fetchers
	b.signerAddress = syncx.NewLazyValue(b.getSignerAddress)
	b.signerKeyAlgorithm = syncx.NewLazyValue(signer.KeyAlgorithm)
	b.signerPublicKeyBytes = syncx.NewLazyValue(signer.PublicKey)

	return b
}

// Builder

func (b *builder) BuildSignedTransaction(ctx context.Context, msgs []sdktypes.Msg, memo string, traceId traceid.TraceId) error {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("building transactions from messages")

	// Get the signer's public key
	signerPublicKeyBytes, err := b.signerPublicKeyBytes.Get(ctx, traceId)
	if err != nil {
		return fmt.Errorf("unable to get signer public key when building tx: %w", err)
	}

	// Get signer address and signing information
	signerAddress, err := b.signerAddress.Get(ctx, traceId)
	if err != nil {
		return fmt.Errorf("unable to get signer address when building tx: %w", err)
	}
	logger = logger.With("address")
	logger.Debug("determined signer address")

	signerAccount, err := b.authClient.Account(ctx, signerAddress, traceId)
	if err != nil {
		return fmt.Errorf("unable to get signer account for %s when building tx: %w", signerAddress, err)
	}
	accountNumber := signerAccount.AccountNumber()
	sequence := signerAccount.Sequence()
	logger = logger.With("account", accountNumber, "sequence", sequence)
	logger.Debug("retrieved signing info for account")

	// Construct the transaction
	txBuilder := b.txConfig.NewTxBuilder()
	if err := txBuilder.SetMsgs(msgs...); err != nil {
		return fmt.Errorf("unable to set transaction messages: %w", err)
	}
	txBuilder.SetMemo(memo)

	// Setup signing parameters
	signMode := signing.SignMode_SIGN_MODE_DIRECT
	sigData := &signing.SingleSignatureData{
		SignMode:  signMode,
		Signature: nil,
	}
	sig := signing.SignatureV2{
		PubKey:   publicKey,
		Data:     sigData,
		Sequence: sequence,
	}
	if err := txBuilder.SetSignatures(sig); err != nil {
		return fmt.Errorf("unable to set signer information: %w", err)
	}

	// Simulate and setup gas parameters
	unsignedTxBytes, err := b.txConfig.TxEncoder()(txBuilder.GetTx())
	if err != nil {
		return fmt.Errorf("unable to encode unsigned transaction: %w", err)
	}
	gasLimit, err := b.simulationManager.GasRecommendationForTxBytes(
		ctx,
		unsignedTxBytes,
		traceId,
	)
	if err != nil {
		return fmt.Errorf("unable to estimate gas: %w", err)
	}
	txBuilder.SetGasLimit(gasLimit)
	txBuilder.SetFeeAmount(fees)

	// Sign the transaction
	signerData := authsigning.SignerData{
		ChainID:       b.chainID,
		AccountNumber: accountNumber,
		Sequence:      sequence,
		Address:       signerAddress,
		PubKey:        publicKey,
	}

	signBytes, err := authsigning.GetSignBytesAdapter(
		ctx,
		b.txConfig.SignModeHandler(),
		signMode,
		signerData,
		txBuilder.GetTx(),
	)
	if err != nil {
		return fmt.Errorf("unable to generate sign bytes: %w", err)
	}

	signature, err := b.signer.Sign(ctx, signBytes, traceId)
	if err != nil {
		return fmt.Errorf("unable to sign transaction: %w", err)
	}

	sigData.Signature = signature

	if err := txBuilder.SetSignatures(sig); err != nil {
		return fmt.Errorf("unable to set transaction signature: %w", err)
	}

	// Encode tx bytes
	txBytes, err := b.txConfig.TxEncoder()(txBuilder.GetTx())
	if err != nil {
		return fmt.Errorf("unable to encode signed transaction: %w", err)
	}

	return txBytes, nil
}

// Helpers

func (b *builder) getSignerPublicKeyBytes(ctx context.Context, traceId traceid.TraceId) ([]byte, error) {
	return b.signer.PublicKey(ctx, traceId)
}

func (b *builder) getSignerAddress(ctx context.Context, traceId traceid.TraceId) (string, error) {
	// Get signer pubkey bytes and key algorithm
	publicKeyBytes, err := b.signerPublicKeyBytes.Get(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get public key of signer: %w", err)
	}
	keyAlgorithm, err := b.signer.KeyAlgorithm(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get key algorithm of signer: %w", err)
	}

	// Get the address prefix for the signer
	addressPrefix, err := b.authClient.Bech32Prefix(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get address prefix for signer: %w")
	}

	// Derive an address
	address, err := cosmoscrypto.AddressFromPublicKeyBytes(ctx, addressPrefix, publicKeyBytes, keyAlgorithm)
	if err != nil {
		return "", fmt.Errorf("unable to derive address for signer: %w", err)
	}

	return address, nil
}
