package engine

import (
	"time"

	"agentflow/internal/domain"
)

func (e *Engine) recordBusinessAgentReceipt(runID, nodeID string, generation, attempt int, connection, key, job string) {
	e.updateRun(runID, func(run *domain.Run) {
		node := run.Nodes[nodeID]
		if !shouldCommitNodeOutcome(*run, node, generation, attempt, false) {
			return
		}
		receipt := domain.BusinessAgentReceipt{Connection: connection, StartedAt: time.Now().Unix()}
		if node.BusinessReceipt != nil {
			receipt = *node.BusinessReceipt
		}
		if key != "" {
			receipt.RequestID = key
		}
		if job != "" {
			receipt.JobID = job
		}
		if node.BusinessReceipt != nil && *node.BusinessReceipt == receipt {
			return
		}
		node.BusinessReceipt = &receipt
		if job != "" {
			e.event(run, nodeID, "business.external_agent.receipt", "已记录外部 Agent 回执")
		}
	})
}
