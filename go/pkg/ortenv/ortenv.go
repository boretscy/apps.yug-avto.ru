package ortenv

import (
	"fmt"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

const defaultLibPath = "/usr/lib/x86_64-linux-gnu/libonnxruntime.so"

var (
	initOnce sync.Once
	initErr  error
)

// Init initializes the global ONNX Runtime environment exactly once per process.
func Init() error {
	initOnce.Do(func() {
		ort.SetSharedLibraryPath(defaultLibPath)
		if err := ort.InitializeEnvironment(); err != nil {
			initErr = fmt.Errorf("init onnx env: %w", err)
		}
	})
	return initErr
}

// NewSingleThreadOptions creates SessionOptions capped to 1 intra-op and 1 inter-op thread
// to protect the 2 vCPU host from thread contention across concurrent ORT sessions.
func NewSingleThreadOptions() (*ort.SessionOptions, error) {
	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, fmt.Errorf("new session options: %w", err)
	}
	if err := opts.SetIntraOpNumThreads(1); err != nil {
		opts.Destroy()
		return nil, fmt.Errorf("set intra-op threads: %w", err)
	}
	if err := opts.SetInterOpNumThreads(1); err != nil {
		opts.Destroy()
		return nil, fmt.Errorf("set inter-op threads: %w", err)
	}
	return opts, nil
}
