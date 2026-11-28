package policy

import (
	"context"
	"testing"

	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"github.com/az-said/clara-gateway/internal/policyeval"
)

func TestEvaluateAndVerifyChain(t *testing.T) {
	s := New(policyeval.New())
	resp, err := s.Evaluate(context.Background(), &policyv1.EvaluateRequest{
		Class: policyv1.ActionClass_ACTION_CLASS_AUTH,
	})
	if err != nil || resp.Audit == nil {
		t.Fatalf("%v %+v", err, resp)
	}
	v, err := s.VerifyChain(context.Background(), &policyv1.VerifyChainRequest{})
	if err != nil || !v.Intact || v.Length < 1 {
		t.Fatalf("%v %+v", err, v)
	}
}
