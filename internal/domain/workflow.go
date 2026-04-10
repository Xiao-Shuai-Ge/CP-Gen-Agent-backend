package domain

// WorkflowPhase 与 README 中六类 Agent 阶段对应的粗粒度状态（持久化字段可后续落库）。
type WorkflowPhase string

const (
	PhaseDraft       WorkflowPhase = "draft"
	PhaseGenerating  WorkflowPhase = "generating"
	PhaseReviewing   WorkflowPhase = "reviewing"
	PhaseSolving     WorkflowPhase = "solving"
	PhaseValidating  WorkflowPhase = "validating"
	PhaseDataGen     WorkflowPhase = "data_generation"
	PhaseEvaluating  WorkflowPhase = "evaluating"
	PhaseCompleted   WorkflowPhase = "completed"
	PhaseInterrupted WorkflowPhase = "interrupted"
)
