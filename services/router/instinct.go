package router

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/internal/egresscap"
	"github.com/az-said/clara-gateway/services/router/drivers/instinct"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (s *Service) runInstinct(ctx context.Context, r *run) {
	prompt := instinct.Compose(instinct.Prompt{
		Task:          r.maskedPrompt,
		ProjectionURL: r.task.ProjectionUrl,
		MCPURL:        r.task.McpUrl,
	})
	hits, err := s.Vault.ScanOutbound(r.task.Ref, []byte(prompt))
	if err != nil {
		s.fail(r, err.Error())
		return
	}
	if len(hits) > 0 {
		s.Log.Append("dlp.block", "clara-router", r.task.Ref, map[string]string{"hits": fmt.Sprintf("%d", len(hits))})
		s.fail(r, "DLP_BLOCK")
		return
	}
	_ = egresscap.Write(r.task.Ref.TaskId, "instinct-prompt", []byte(prompt))
	if s.Instinct == nil {
		s.fail(r, "instinct bridge not configured")
		return
	}
	if err := s.provisionWorker(ctx, r.task.Ref.SessionId); err != nil {
		s.fail(r, err.Error())
		return
	}
	ch, err := s.Instinct.Events(ctx)
	if err != nil {
		s.fail(r, err.Error())
		return
	}
	if err := instinct.Deliver(ctx, s.Instinct, s.InstinctTo, prompt); err != nil {
		s.fail(r, err.Error())
		return
	}
	s.emit(r, &routerv1.TaskEvent{
		Ref: r.task.Ref, At: timestamppb.Now(),
		Event: &routerv1.TaskEvent_Progress{Progress: "instinct prompt sent"},
	})
	wait := s.InstinctWait
	if wait == 0 {
		wait = 45 * time.Second
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			s.fail(r, ctx.Err().Error())
			return
		case <-timer.C:
			s.fail(r, "instinct timeout")
			return
		case ev, ok := <-ch:
			if !ok {
				s.fail(r, "instinct events closed")
				return
			}
			kind := instinct.Classify(ev.Text)
			out := ev.Text
			if det, e := s.Vault.DetokenizeInbound(r.task.Ref, ev.Text); e == nil {
				out = det
			}
			switch kind {
			case instinct.KindQuestion:
				s.setState(r, routerv1.TaskState_TASK_STATE_AWAITING_USER, "")
				s.emit(r, &routerv1.TaskEvent{
					Ref: r.task.Ref, At: timestamppb.Now(),
					Event: &routerv1.TaskEvent_Question{Question: out},
				})
			case instinct.KindCancel:
				s.setState(r, routerv1.TaskState_TASK_STATE_CANCELLED, out)
				return
			case instinct.KindFinal:
				s.ingestCapture(r)
				s.teardown(r)
				s.setState(r, routerv1.TaskState_TASK_STATE_COMPLETED, "")
				s.emit(r, &routerv1.TaskEvent{
					Ref: r.task.Ref, At: timestamppb.Now(),
					Event: &routerv1.TaskEvent_Final{Final: &routerv1.FinalResult{Message: out}},
				})
				s.Log.Append("task.completed", "clara-router", r.task.Ref, map[string]string{"provider": "instinct"})
				return
			default:
				s.emit(r, &routerv1.TaskEvent{
					Ref: r.task.Ref, At: timestamppb.Now(),
					Event: &routerv1.TaskEvent_Progress{Progress: out},
				})
			}
		}
	}
}

func (s *Service) fail(r *run, msg string) {
	s.setState(r, routerv1.TaskState_TASK_STATE_FAILED, msg)
	s.emit(r, &routerv1.TaskEvent{Ref: r.task.Ref, At: timestamppb.Now(), Event: &routerv1.TaskEvent_Error{Error: msg}})
	s.Log.Append("task.failed", "clara-router", r.task.Ref, map[string]string{"err": "instinct"})
}

func (s *Service) provisionWorker(ctx context.Context, id string) error {
	if s.WorkerURL == "" || id == "" {
		return nil
	}
	start := s.FixtureURL
	if start == "" {
		start = "about:blank"
	} else {
		start = start + "/login"
	}
	body, _ := json.Marshal(map[string]string{"id": id, "url": start})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.WorkerURL+"/sessions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.WorkerTok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 201 && resp.StatusCode != 200 {
		return fmt.Errorf("provision worker %d", resp.StatusCode)
	}
	return nil
}
