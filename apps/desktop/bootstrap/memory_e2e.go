//go:build arion_e2e

package bootstrap

import (
	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorymcp"
)

// MemoryCallerForTest routes native socket reads through the production
// dispatcher without changing the running profile or its credentials.
func MemoryCallerForTest(gateways map[domain.MemoryOutboundTarget]ports.MemoryGateway, targets []application.MemoryDestination) memorymcp.Caller {
	return memoryMCP{&App{portal: &memoryPortal{mcpOn: true, mcpGateway: memoryGateways(gateways), mcpTargets: targets}}}
}
