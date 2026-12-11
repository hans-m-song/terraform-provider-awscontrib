package conns

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const (
	directoryServiceDataSchedulingMiddlewareID = "awscontribDirectoryServiceDataScheduler"
	directoryServiceDataMaxInFlight            = 10
	directoryServiceDataAccountTPS             = 100
)

type directoryServiceDataRequestClass uint8

const (
	directoryServiceDataRead directoryServiceDataRequestClass = iota
	directoryServiceDataWrite
)

type directoryServiceDataDirectoryState struct {
	budgets [2]directoryServiceDataBudget
	slots   chan struct{}
}

type directoryServiceDataBudget struct {
	interval time.Duration
	next     time.Time
}

type directoryServiceDataScheduler struct {
	mu sync.Mutex

	directories map[string]*directoryServiceDataDirectoryState
	nextAccount time.Time
}

func newDirectoryServiceDataScheduler() *directoryServiceDataScheduler {
	return &directoryServiceDataScheduler{
		directories: make(map[string]*directoryServiceDataDirectoryState),
	}
}

func (s *directoryServiceDataScheduler) acquire(
	ctx context.Context,
	directoryID string,
	class directoryServiceDataRequestClass,
) (func(), error) {
	state := s.directoryState(directoryID)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		select {
		case state.slots <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			<-state.slots
			return nil, err
		}

		waitFor, err := s.reserve(ctx, state, class)
		if err != nil {
			<-state.slots
			return nil, err
		}
		if waitFor > 0 {
			<-state.slots
			if err := waitForDuration(ctx, waitFor); err != nil {
				return nil, err
			}
			continue
		}

		var releaseOnce sync.Once
		return func() {
			releaseOnce.Do(func() { <-state.slots })
		}, nil
	}
}

func (s *directoryServiceDataScheduler) reserve(
	ctx context.Context,
	state *directoryServiceDataDirectoryState,
	class directoryServiceDataRequestClass,
) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	now := time.Now()
	budget := &state.budgets[class]
	readyAt := s.nextAccount
	if budget.next.After(readyAt) {
		readyAt = budget.next
	}
	if readyAt.After(now) {
		return readyAt.Sub(now), nil
	}

	budget.next = now.Add(budget.interval)
	s.nextAccount = now.Add(time.Second / directoryServiceDataAccountTPS)
	return 0, nil
}

func (s *directoryServiceDataScheduler) directoryState(directoryID string) *directoryServiceDataDirectoryState {
	s.mu.Lock()
	defer s.mu.Unlock()

	if state, ok := s.directories[directoryID]; ok {
		return state
	}

	state := &directoryServiceDataDirectoryState{
		budgets: [2]directoryServiceDataBudget{
			directoryServiceDataRead:  {interval: time.Second / 8},
			directoryServiceDataWrite: {interval: time.Second / 4},
		},
		slots: make(chan struct{}, directoryServiceDataMaxInFlight),
	}
	s.directories[directoryID] = state
	return state
}

type directoryServiceDataSchedulingMiddleware struct {
	scheduler *directoryServiceDataScheduler
}

func (m *directoryServiceDataSchedulingMiddleware) ID() string {
	return directoryServiceDataSchedulingMiddlewareID
}

func (m *directoryServiceDataSchedulingMiddleware) HandleFinalize(
	ctx context.Context,
	in middleware.FinalizeInput,
	next middleware.FinalizeHandler,
) (middleware.FinalizeOutput, middleware.Metadata, error) {
	operation := middleware.GetOperationName(ctx)
	class, ok := directoryServiceDataClass(operation)
	if !ok {
		return middleware.FinalizeOutput{}, middleware.Metadata{}, fmt.Errorf("no Directory Service Data pacing class is configured for operation %q", operation)
	}
	directoryID, err := directoryServiceDataID(in.Request)
	if err != nil {
		return middleware.FinalizeOutput{}, middleware.Metadata{}, err
	}

	release, err := m.scheduler.acquire(ctx, directoryID, class)
	if err != nil {
		return middleware.FinalizeOutput{}, middleware.Metadata{}, err
	}
	defer release()

	return next.HandleFinalize(ctx, in)
}

func directoryServiceDataClass(operation string) (directoryServiceDataRequestClass, bool) {
	switch operation {
	case "DescribeGroup", "DescribeUser", "ListGroupMembers":
		return directoryServiceDataRead, true
	case "AddGroupMember", "RemoveGroupMember":
		return directoryServiceDataWrite, true
	default:
		return 0, false
	}
}

func directoryServiceDataID(request any) (string, error) {
	serialized, ok := request.(*smithyhttp.Request)
	if !ok || serialized.URL == nil {
		return "", fmt.Errorf("cannot pace Directory Service Data request with transport %T", request)
	}
	directoryID := serialized.URL.Query().Get("DirectoryId")
	if directoryID == "" {
		return "", fmt.Errorf("cannot pace Directory Service Data request without its DirectoryId query parameter")
	}
	return directoryID, nil
}

func directoryServiceDataSchedulingAPIOption(scheduler *directoryServiceDataScheduler) func(*middleware.Stack) error {
	return func(stack *middleware.Stack) error {
		return stack.Finalize.Insert(
			&directoryServiceDataSchedulingMiddleware{scheduler: scheduler},
			"Signing",
			middleware.Before,
		)
	}
}
