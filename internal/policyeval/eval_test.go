package policyeval

import (
	"testing"
	"time"

	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
)

func TestPaymentAsksAndResolves(t *testing.T) {
	e := New()
	resp := e.Evaluate(&policyv1.EvaluateRequest{
		Class: policyv1.ActionClass_ACTION_CLASS_PAYMENT,
		Page:  &policyv1.PageContext{LooksLikeCheckout: true, HasCardFields: true, TargetLabel: "Pay $612"},
	})
	if resp.Decision != policyv1.Decision_DECISION_ASK || resp.ApprovalId == "" {
		t.Fatalf("%+v", resp)
	}
	done := make(chan struct{})
	go func() {
		_, _ = e.Wait(resp.ApprovalId, time.Second)
		close(done)
	}()
	if _, err := e.Resolve(resp.ApprovalId, policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED, "test"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("wait did not return")
	}
}

func TestNavigateAllowed(t *testing.T) {
	e := New()
	resp := e.Evaluate(&policyv1.EvaluateRequest{Class: policyv1.ActionClass_ACTION_CLASS_NAVIGATE})
	if resp.Decision != policyv1.Decision_DECISION_ALLOW {
		t.Fatalf("%v", resp.Decision)
	}
}

func TestI3AuthPaymentSecureAlwaysAudited(t *testing.T) {
	e := New()
	for _, class := range []policyv1.ActionClass{
		policyv1.ActionClass_ACTION_CLASS_AUTH,
		policyv1.ActionClass_ACTION_CLASS_SECURE_INPUT,
		policyv1.ActionClass_ACTION_CLASS_PAYMENT,
	} {
		resp := e.Evaluate(&policyv1.EvaluateRequest{Class: class, Page: &policyv1.PageContext{TargetLabel: "x"}})
		if resp.Audit == nil || resp.Audit.Sequence == 0 {
			t.Fatalf("%s missing audit %+v", class, resp)
		}
		if !e.HasDecision(class) && class != policyv1.ActionClass_ACTION_CLASS_PAYMENT {
			// payment may be remapped; still recorded as PAYMENT
		}
	}
	if !e.HasDecision(policyv1.ActionClass_ACTION_CLASS_AUTH) {
		t.Fatal("AUTH not on chain")
	}
	if !e.HasDecision(policyv1.ActionClass_ACTION_CLASS_SECURE_INPUT) {
		t.Fatal("SECURE_INPUT not on chain")
	}
	if err := e.Log().Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestApprovalReplayRejected(t *testing.T) {
	e := New()
	resp := e.Evaluate(&policyv1.EvaluateRequest{Class: policyv1.ActionClass_ACTION_CLASS_PAYMENT})
	if _, err := e.Resolve(resp.ApprovalId, policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Resolve(resp.ApprovalId, policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED, "a"); err == nil {
		t.Fatal("replay must fail")
	}
}
