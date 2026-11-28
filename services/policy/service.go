// Package policy is clara-policy: gRPC over policyeval (Phase 5).
package policy

import (
	"context"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Service wraps policyeval.Engine as PolicyService.
type Service struct {
	policyv1.UnimplementedPolicyServiceServer
	Engine *policyeval.Engine
}

func New(eng *policyeval.Engine) *Service {
	if eng == nil {
		eng = policyeval.New()
	}
	return &Service{Engine: eng}
}

func (s *Service) Evaluate(_ context.Context, req *policyv1.EvaluateRequest) (*policyv1.EvaluateResponse, error) {
	return s.Engine.Evaluate(req), nil
}

func (s *Service) WatchApprovals(req *policyv1.WatchApprovalsRequest, stream policyv1.PolicyService_WatchApprovalsServer) error {
	ch := s.Engine.Subscribe()
	for _, p := range s.Engine.Pending() {
		if err := stream.Send(&policyv1.WatchApprovalsResponse{Approval: p}); err != nil {
			return err
		}
	}
	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case a, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(&policyv1.WatchApprovalsResponse{Approval: a}); err != nil {
				return err
			}
		}
	}
}

func (s *Service) ResolveApproval(_ context.Context, req *policyv1.ResolveApprovalRequest) (*policyv1.ResolveApprovalResponse, error) {
	ref, err := s.Engine.Resolve(req.ApprovalId, req.Outcome, req.ResolvedByChannelIdentity)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &policyv1.ResolveApprovalResponse{Audit: ref}, nil
}

func (s *Service) WaitApproval(_ context.Context, req *policyv1.WaitApprovalRequest) (*policyv1.WaitApprovalResponse, error) {
	out, err := s.Engine.Wait(req.ApprovalId, 60*time.Second)
	if err != nil {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	return &policyv1.WaitApprovalResponse{ApprovalId: req.ApprovalId, Outcome: out}, nil
}

func (s *Service) GetEgressAllowlist(_ context.Context, req *policyv1.GetEgressAllowlistRequest) (*policyv1.GetEgressAllowlistResponse, error) {
	id := ""
	if req.Task != nil {
		id = req.Task.TaskId
	}
	return &policyv1.GetEgressAllowlistResponse{AllowedHosts: s.Engine.Allowlist(id)}, nil
}

func (s *Service) ProposeEgressExpansion(_ context.Context, req *policyv1.ProposeEgressExpansionRequest) (*policyv1.ProposeEgressExpansionResponse, error) {
	return s.Engine.ProposeExpansion(req.Task, req.Host, req.Reason), nil
}

func (s *Service) AppendAudit(_ context.Context, req *policyv1.AppendAuditRequest) (*policyv1.AppendAuditResponse, error) {
	if req.Entry == nil {
		return nil, status.Error(codes.InvalidArgument, "entry required")
	}
	task := &commonv1.TaskRef{TaskId: req.Entry.TaskId, Tenant: req.Entry.Tenant}
	payload := map[string]string{}
	if req.Entry.Payload != nil {
		for k, v := range req.Entry.Payload.Fields {
			payload[k] = v.GetStringValue()
		}
	}
	ref := s.Engine.Log().Append(req.Entry.Kind, req.Entry.Actor, task, payload)
	return &policyv1.AppendAuditResponse{Ref: ref}, nil
}

func (s *Service) ReadAudit(req *policyv1.ReadAuditRequest, stream policyv1.PolicyService_ReadAuditServer) error {
	for _, e := range s.Engine.Log().Items(req.TaskId) {
		if e.Sequence < req.FromSequence {
			continue
		}
		if err := stream.Send(&policyv1.ReadAuditResponse{Entry: e}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) VerifyChain(_ context.Context, _ *policyv1.VerifyChainRequest) (*policyv1.VerifyChainResponse, error) {
	items := s.Engine.Log().Items("")
	err := audit.Verify(items)
	resp := &policyv1.VerifyChainResponse{Intact: err == nil, Length: uint64(len(items))}
	if err != nil {
		resp.FirstBadSequence = 0
	}
	return resp, nil
}
