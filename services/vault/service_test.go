package vault

import (
	"context"
	"strings"
	"testing"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

func TestVaultTokenizeDLPDecoy(t *testing.T) {
	mem := vaultmem.New()
	svc := New(mem, audit.New())
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "t1", SessionId: "t1"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := seed.Task(mem, task, emp, nil, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ds, err := svc.GetVariantDigests(ctx, &vaultv1.GetVariantDigestsRequest{Task: task})
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Digests.Digests) == 0 {
		t.Fatal("expected digests")
	}
	masked, err := mem.TokenizeOutbound(task, seed.PersonaName+" is not the employee")
	if err != nil {
		t.Fatal(err)
	}
	if masked != seed.PersonaName+" is not the employee" {
		// tokenizing persona (already surrogate) should be a no-op
		t.Log(masked)
	}
	hits, err := mem.ScanOutbound(task, []byte(masked))
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("dlp hits on masked: %v", hits)
	}
	m, err := mem.GetTaskMappings(task)
	if err != nil {
		t.Fatal(err)
	}
	real := m.PersonaEntries[0].RealCanonical
	hits, err = mem.ScanOutbound(task, []byte("hello "+real))
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("expected dlp hit on real")
	}
	out, err := mem.TokenizeOutbound(task, "book for "+real)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, real) {
		t.Fatal(out)
	}
	mem.AppendDecoy(&vaultv1.DecoyMessage{Employee: emp, Channel: "email", Subject: "lure", Body: seed.PersonaName})
	list, err := svc.ListDecoyMessages(ctx, &vaultv1.ListDecoyMessagesRequest{Employee: emp})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Messages) != 1 {
		t.Fatalf("%d", len(list.Messages))
	}
}
