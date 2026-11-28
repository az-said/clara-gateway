package gateway

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/gen/go/clara/router/v1/routerv1connect"
	"github.com/az-said/clara-gateway/internal/ratelimit"
	"github.com/az-said/clara-gateway/services/router"
	"google.golang.org/grpc/status"
)

// connectRouter exposes RouterService over Connect (ADR 0014) so the
// console's generated connect-es client is a real first consumer.
type connectRouter struct {
	inner routerv1.RouterServiceServer
	limit *ratelimit.Window
}

func (c *connectRouter) ListProviders(ctx context.Context, req *connect.Request[routerv1.ListProvidersRequest]) (*connect.Response[routerv1.ListProvidersResponse], error) {
	out, err := c.inner.ListProviders(ctx, req.Msg)
	if err != nil {
		return nil, asConnect(err)
	}
	return connect.NewResponse(out), nil
}

func (c *connectRouter) CreateTask(ctx context.Context, req *connect.Request[routerv1.CreateTaskRequest]) (*connect.Response[routerv1.CreateTaskResponse], error) {
	key := "intake:"
	if req.Msg != nil && req.Msg.Employee != nil && req.Msg.Employee.EmployeeId != "" {
		key += req.Msg.Employee.EmployeeId
	} else {
		key += "e-dev"
	}
	if c.limit != nil && !c.limit.Allow(key) {
		return nil, connect.NewError(connect.CodeResourceExhausted, errors.New("rate limited"))
	}
	out, err := c.inner.CreateTask(ctx, req.Msg)
	if err != nil {
		return nil, asConnect(err)
	}
	return connect.NewResponse(out), nil
}

func (c *connectRouter) GetTask(ctx context.Context, req *connect.Request[routerv1.GetTaskRequest]) (*connect.Response[routerv1.GetTaskResponse], error) {
	out, err := c.inner.GetTask(ctx, req.Msg)
	if err != nil {
		return nil, asConnect(err)
	}
	return connect.NewResponse(out), nil
}

func (c *connectRouter) SendMessage(ctx context.Context, req *connect.Request[routerv1.SendMessageRequest]) (*connect.Response[routerv1.SendMessageResponse], error) {
	out, err := c.inner.SendMessage(ctx, req.Msg)
	if err != nil {
		return nil, asConnect(err)
	}
	return connect.NewResponse(out), nil
}

func (c *connectRouter) CancelTask(ctx context.Context, req *connect.Request[routerv1.CancelTaskRequest]) (*connect.Response[routerv1.CancelTaskResponse], error) {
	out, err := c.inner.CancelTask(ctx, req.Msg)
	if err != nil {
		return nil, asConnect(err)
	}
	return connect.NewResponse(out), nil
}

func (c *connectRouter) WatchTask(ctx context.Context, req *connect.Request[routerv1.WatchTaskRequest], stream *connect.ServerStream[routerv1.WatchTaskResponse]) error {
	svc, ok := c.inner.(*router.Service)
	if !ok {
		return connect.NewError(connect.CodeInternal, errors.New("router missing"))
	}
	if err := svc.Watch(ctx, req.Msg, stream.Send); err != nil {
		return asConnect(err)
	}
	return nil
}

func asConnect(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	return connect.NewError(connect.Code(st.Code()), errors.New(st.Message()))
}

var _ routerv1connect.RouterServiceHandler = (*connectRouter)(nil)
