package broadcaster

import "github.com/tessellated-io/pickaxe/cosmos/rpc"

// The base broadcaster is just an rpc.TxClient
var _ Broadcaster = rpc.TxClient(nil)
