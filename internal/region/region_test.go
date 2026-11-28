package region

import (
	"testing"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
)

func TestUSAllowedEURejected(t *testing.T) {
	t.Setenv("CLARA_REGION", "us")
	if err := Check(commonv1.Region_REGION_US); err != nil {
		t.Fatal(err)
	}
	if err := Check(commonv1.Region_REGION_UNSPECIFIED); err != nil {
		t.Fatal(err)
	}
	if err := Check(commonv1.Region_REGION_EU); err == nil {
		t.Fatal("expected EU rejected in US deploy")
	}
	emp := &commonv1.EmployeeRef{Tenant: &commonv1.TenantRef{TenantId: "t", Region: commonv1.Region_REGION_EU}}
	if err := CheckEmployee(emp); err == nil {
		t.Fatal("expected employee EU rejected")
	}
}

func TestEUDeployAcceptsEU(t *testing.T) {
	t.Setenv("CLARA_REGION", "eu")
	if err := Check(commonv1.Region_REGION_EU); err != nil {
		t.Fatal(err)
	}
	if err := Check(commonv1.Region_REGION_US); err == nil {
		t.Fatal("expected US rejected in EU deploy")
	}
}
