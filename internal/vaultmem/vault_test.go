package vaultmem

import (
	"bytes"
	"testing"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/swap"
)

func TestShredMakesMappingsUnreadable(t *testing.T) {
	v := New()
	task := &commonv1.TaskRef{Tenant: &commonv1.TenantRef{TenantId: "t"}, TaskId: "task-1", SessionId: "s1"}
	emp := &commonv1.EmployeeRef{Tenant: task.Tenant, EmployeeId: "e1"}
	if _, _, err := v.CreateTaskKeys(task, emp, nil); err != nil {
		t.Fatal(err)
	}
	e := swap.Entry("n", commonv1.PiiType_PII_TYPE_PERSON_NAME, commonv1.SurrogateScope_SURROGATE_SCOPE_PERSONA, "A", "B", nil, nil)
	if err := v.AppendPersonaMappings(task, []*commonv1.MappingEntry{e}); err != nil {
		t.Fatal(err)
	}
	if _, err := v.GetTaskMappings(task); err != nil {
		t.Fatal(err)
	}
	if err := v.ShredTask(task); err != nil {
		t.Fatal(err)
	}
	if _, err := v.GetTaskMappings(task); err == nil {
		t.Fatal("expected shredded read to fail")
	}
}

func TestPersonaStableAcrossTasksTaskScopedDiffers(t *testing.T) {
	v := New()
	ten := &commonv1.TenantRef{TenantId: "t", Region: commonv1.Region_REGION_US}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e1"}
	persona := swap.Entry("n", commonv1.PiiType_PII_TYPE_PERSON_NAME, commonv1.SurrogateScope_SURROGATE_SCOPE_PERSONA, "Real Name", "Dana Cohen", nil, nil)
	t1 := &commonv1.TaskRef{Tenant: ten, TaskId: "a", SessionId: "sa"}
	t2 := &commonv1.TaskRef{Tenant: ten, TaskId: "b", SessionId: "sb"}
	_, _, _ = v.CreateTaskKeys(t1, emp, nil)
	_, _, _ = v.CreateTaskKeys(t2, emp, nil)
	_ = v.AppendPersonaMappings(t1, []*commonv1.MappingEntry{persona})
	_ = v.AppendPersonaMappings(t2, []*commonv1.MappingEntry{persona})
	p1 := swap.Entry("p1", commonv1.PiiType_PII_TYPE_BOOKING_REFERENCE, commonv1.SurrogateScope_SURROGATE_SCOPE_TASK, "AAA111", "XXX999", nil, nil)
	p2 := swap.Entry("p2", commonv1.PiiType_PII_TYPE_BOOKING_REFERENCE, commonv1.SurrogateScope_SURROGATE_SCOPE_TASK, "BBB222", "YYY888", nil, nil)
	_ = v.AppendTaskMappings(t1, []*commonv1.MappingEntry{p1})
	_ = v.AppendTaskMappings(t2, []*commonv1.MappingEntry{p2})
	m1, _ := v.GetTaskMappings(t1)
	m2, _ := v.GetTaskMappings(t2)
	if m1.PersonaEntries[0].SurrogateCanonical != m2.PersonaEntries[0].SurrogateCanonical {
		t.Fatal("persona must be stable")
	}
	if m1.TaskEntries[0].SurrogateCanonical == m2.TaskEntries[0].SurrogateCanonical {
		t.Fatal("task-scoped surrogates must differ")
	}
}

func TestOptionBPersonaPerProvider(t *testing.T) {
	v := New()
	ten := &commonv1.TenantRef{TenantId: "t", Region: commonv1.Region_REGION_US}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e1"}
	muse := &commonv1.ProviderRef{ProviderId: "openmuse"}
	instinct := &commonv1.ProviderRef{ProviderId: "instinct"}
	a, created, err := v.GetOrCreatePersona(emp, muse)
	if err != nil || !created {
		t.Fatalf("muse create: %v created=%v", err, created)
	}
	b, created, err := v.GetOrCreatePersona(emp, instinct)
	if err != nil || !created {
		t.Fatalf("instinct create: %v created=%v", err, created)
	}
	if a.Persona.DecoyEmail == b.Persona.DecoyEmail {
		t.Fatal("providers must not share a decoy inbox")
	}
	if a.Persona.RelayPhoneE164 == b.Persona.RelayPhoneE164 {
		t.Fatal("providers must not share a relay number")
	}
	again, created, err := v.GetOrCreatePersona(emp, muse)
	if err != nil || created {
		t.Fatalf("muse stable: %v created=%v", err, created)
	}
	if again.Persona.DecoyEmail != a.Persona.DecoyEmail {
		t.Fatal("persona must be stable for the same provider")
	}

	t1 := &commonv1.TaskRef{Tenant: ten, TaskId: "a", SessionId: "sa"}
	t2 := &commonv1.TaskRef{Tenant: ten, TaskId: "b", SessionId: "sb"}
	t3 := &commonv1.TaskRef{Tenant: ten, TaskId: "c", SessionId: "sc"}
	k1, _, err := v.CreateTaskKeys(t1, emp, muse)
	if err != nil {
		t.Fatal(err)
	}
	k2, _, err := v.CreateTaskKeys(t2, emp, muse)
	if err != nil {
		t.Fatal(err)
	}
	k3, _, err := v.CreateTaskKeys(t3, emp, instinct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(k1.PersonaKey, k2.PersonaKey) {
		t.Fatal("persona key must be stable across tasks for the same provider")
	}
	if bytes.Equal(k1.TaskKey, k2.TaskKey) {
		t.Fatal("task keys must differ")
	}
	if bytes.Equal(k1.PersonaKey, k3.PersonaKey) {
		t.Fatal("persona keys must differ across providers")
	}

	v.AppendDecoy(&vaultv1.DecoyMessage{Employee: emp, Provider: muse, Channel: "email", Subject: "m"})
	v.AppendDecoy(&vaultv1.DecoyMessage{Employee: emp, Provider: instinct, Channel: "email", Subject: "i"})
	if n := len(v.ListDecoy(emp, muse)); n != 1 {
		t.Fatalf("muse inbox %d", n)
	}
	if n := len(v.ListDecoy(emp, nil)); n != 2 {
		t.Fatalf("all inboxes %d", n)
	}
	if err := v.ShredEmployee(emp); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.GetOrCreatePersona(emp, muse); err == nil {
		t.Fatal("expected shredded employee")
	}
}

func TestEnvelopeRestoresAfterHotCacheDrop(t *testing.T) {
	v := New()
	ten := &commonv1.TenantRef{TenantId: "t", Region: commonv1.Region_REGION_US}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e1"}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "wrap-1", SessionId: "s"}
	keys, _, err := v.CreateTaskKeys(task, emp, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := v.tasks[taskKey(task)]
	if rec == nil || len(rec.sealedPK) == 0 || bytes.Equal(rec.sealedPK, keys.PersonaKey) {
		t.Fatal("persona key must be stored wrapped")
	}
	rec.keys = nil
	got, err := v.GetTaskMappings(task)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Keys.PersonaKey, keys.PersonaKey) || !bytes.Equal(got.Keys.TaskKey, keys.TaskKey) {
		t.Fatal("unwrap must restore the hot-cache keys")
	}
}

func TestRegionMismatchRejected(t *testing.T) {
	t.Setenv("CLARA_REGION", "us")
	v := New()
	emp := &commonv1.EmployeeRef{
		Tenant:     &commonv1.TenantRef{TenantId: "t", Region: commonv1.Region_REGION_EU},
		EmployeeId: "e1",
	}
	task := &commonv1.TaskRef{Tenant: emp.Tenant, TaskId: "eu-1", SessionId: "s"}
	if _, _, err := v.CreateTaskKeys(task, emp, nil); err == nil {
		t.Fatal("expected EU rejected in US deploy")
	}
	if _, _, err := v.GetOrCreatePersona(emp, nil); err == nil {
		t.Fatal("expected persona EU rejected")
	}
}
