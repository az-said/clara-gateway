package router

import (
	"context"
	"fmt"

	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/internal/egresscap"
	"github.com/az-said/clara-gateway/services/router/drivers/generic"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Service) runGeneric(ctx context.Context, r *run, slug string) {
	dlp := func(b []byte) error {
		hits, err := s.Vault.ScanOutbound(r.task.Ref, b)
		if err != nil {
			return err
		}
		if len(hits) > 0 {
			s.Log.Append("dlp.block", "clara-router", r.task.Ref, map[string]string{"hits": fmt.Sprintf("%d", len(hits))})
			return status.Error(codes.FailedPrecondition, "DLP_BLOCK")
		}
		_ = egresscap.Write(r.task.Ref.TaskId, slug+"-prompt", b)
		return nil
	}
	var (
		final string
		err   error
	)
	switch slug {
	case "openai":
		if s.OpenAIURL == "" {
			s.fail(r, "openai endpoint not configured")
			return
		}
		cli := &generic.OpenAI{Base: s.OpenAIURL, Key: s.OpenAIKey, HTTP: s.HTTP, DLP: dlp}
		var id string
		id, err = cli.Start(ctx, r.maskedPrompt)
		if err == nil {
			ch, e2 := cli.Events(ctx, id)
			if e2 != nil {
				err = e2
				break
			}
			select {
			case final = <-ch:
			case <-ctx.Done():
				err = ctx.Err()
			}
		}
	case "agui":
		if s.AGUIURL == "" {
			s.fail(r, "agui endpoint not configured")
			return
		}
		final, err = (&generic.AGUI{Base: s.AGUIURL, HTTP: s.HTTP, DLP: dlp}).Run(ctx, r.maskedPrompt)
	case "a2a":
		if s.A2AURL == "" {
			s.fail(r, "a2a endpoint not configured")
			return
		}
		final, err = (&generic.A2A{Base: s.A2AURL, HTTP: s.HTTP, DLP: dlp}).Send(ctx, r.maskedPrompt)
	default:
		s.fail(r, "unknown generic adapter")
		return
	}
	if err != nil {
		s.fail(r, err.Error())
		return
	}
	if det, e := s.Vault.DetokenizeInbound(r.task.Ref, final); e == nil {
		final = det
	}
	s.teardown(r)
	s.setState(r, routerv1.TaskState_TASK_STATE_COMPLETED, "")
	s.emit(r, &routerv1.TaskEvent{
		Ref: r.task.Ref, At: timestamppb.Now(),
		Event: &routerv1.TaskEvent_Final{Final: &routerv1.FinalResult{Message: final}},
	})
	s.Log.Append("task.completed", "clara-router", r.task.Ref, map[string]string{"provider": slug})
}
