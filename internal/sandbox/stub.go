package sandbox

import "context"

// Stub 占位实现，显式返回 ErrNotImplemented。
type Stub struct{}

func (Stub) Run(_ context.Context, _ RunSpec) (RunResult, error) {
	return RunResult{}, ErrNotImplemented
}

func (Stub) RunProgram(_ context.Context, _ ProgramSpec) (ProgramResult, error) {
	return ProgramResult{}, ErrNotImplemented
}
